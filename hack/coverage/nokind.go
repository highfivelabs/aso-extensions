// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"
)

// noKind is why a resource that neither ASO nor we serve has no kind
// (docs/coverage/no-kind.yaml), by resource type. It changes no figure: a
// resource with a reason still counts as uncovered.
type noKind struct {
	never map[string]string // it cannot be a kind of its own
	open  map[string]string // it could be one; what it waits on
	whole map[string]bool   // services one reason explains, lower case
}

// readNoKind reads the file and refuses an entry that explains nothing: an
// unknown type, a type with a kind, or one listed twice. A reason so never
// outlives the gap it explains. "Service/*" is every resource of a service.
func readNoKind(root string, rows []*ResRow) (*noKind, error) {
	b, err := os.ReadFile(filepath.Join(root, coverageDir, "no-kind.yaml"))
	if err != nil {
		return nil, err
	}
	return parseNoKind(b, rows)
}

func parseNoKind(b []byte, rows []*ResRow) (*noKind, error) {
	var f struct {
		NoKind []struct {
			Why   string   `yaml:"why"`
			Types []string `yaml:"types"`
		} `yaml:"noKind"`
		Open map[string]string `yaml:"open"`
	}
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	if err := dec.Decode(&f); err != nil {
		return nil, fmt.Errorf("no-kind.yaml: %w", err)
	}
	byType := map[string]*ResRow{}
	for _, r := range rows {
		if !r.Outside {
			byType[strings.ToLower(r.Resource)] = r
		}
	}
	n := &noKind{never: map[string]string{}, open: map[string]string{}, whole: map[string]bool{}}
	var bad []string
	add := func(to map[string]string, typ, why string) {
		k := strings.ToLower(typ)
		r := byType[k]
		switch {
		case strings.TrimSpace(why) == "":
			bad = append(bad, typ+" has no reason")
		case r == nil:
			bad = append(bad, typ+" is not a resource of the pinned specs: remove it")
		case len(r.OfficialKinds)+len(r.OursKinds) > 0:
			bad = append(bad, typ+" has a kind: remove it")
		case n.never[k] != "" || n.open[k] != "":
			bad = append(bad, typ+" is listed twice")
		default:
			to[k] = strings.TrimSpace(why)
		}
	}
	for _, g := range f.NoKind {
		if len(g.Types) == 0 {
			bad = append(bad, fmt.Sprintf("the reason %q names no types", g.Why))
		}
		for _, t := range g.Types {
			svc, all := strings.CutSuffix(t, "/*")
			if !all {
				add(n.never, t, g.Why)
				continue
			}
			found := false
			for _, r := range rows {
				if !r.Outside && strings.EqualFold(r.Service, svc) {
					found = true
					add(n.never, r.Resource, g.Why)
				}
			}
			if !found {
				bad = append(bad, t+" names no service of the pinned specs: remove it")
			}
			n.whole[strings.ToLower(svc)] = true
		}
	}
	for _, t := range sortedKeys(f.Open) {
		add(n.open, t, f.Open[t])
	}
	if len(bad) > 0 {
		return nil, fmt.Errorf("docs/coverage/no-kind.yaml: %s", strings.Join(bad, "; "))
	}
	return n, nil
}

// note puts the reason in the resource's notes. Notes are joined by "; ", so
// a reason's own semicolons become commas.
func (n *noKind) note(rows []*ResRow) {
	for _, r := range rows {
		k := strings.ToLower(r.Resource)
		if why := n.never[k]; why != "" {
			r.Notes = append(r.Notes, "no kind: "+strings.ReplaceAll(why, ";", ","))
		} else if why := n.open[k]; why != "" {
			r.Notes = append(r.Notes, "open: "+strings.ReplaceAll(why, ";", ","))
		}
	}
}

// block lists every resource nothing covers: by reason, then the open ones.
func (n *noKind) block(rows []*ResRow) string {
	var b strings.Builder
	byWhy := map[string][]string{}
	never := 0
	var open []string
	inService := map[string]int{}
	for _, r := range rows {
		if !r.Outside {
			inService[r.Service]++
		}
	}
	for _, r := range rows {
		if r.Outside || len(r.OfficialKinds)+len(r.OursKinds) > 0 {
			continue
		}
		k := strings.ToLower(r.Resource)
		if why := n.never[k]; why != "" {
			never++
			if c := inService[r.Service]; !n.whole[strings.ToLower(r.Service)] {
				byWhy[why] = append(byWhy[why], "`"+r.Resource+"`")
			} else if c > 0 {
				byWhy[why] = append(byWhy[why], fmt.Sprintf("`%s` (all %d)", r.Service, c))
				inService[r.Service] = 0 // named once
			}
			continue
		}
		o := "`" + r.Resource + "`"
		if why := n.open[k]; why != "" {
			o += " (" + why + ")"
		}
		open = append(open, o)
	}
	fmt.Fprintf(&b, "%d of the resources no kind covers cannot be a kind of their own, and %d could be one.\n\n", never, len(open))
	whys := sortedKeys(byWhy)
	sort.SliceStable(whys, func(i, j int) bool { return len(byWhy[whys[i]]) > len(byWhy[whys[j]]) })
	b.WriteString("| Why there is no kind | Resources |\n| --- | --- |\n")
	for _, why := range whys {
		fmt.Fprintf(&b, "| %s | %s |\n", why, strings.Join(byWhy[why], ", "))
	}
	b.WriteString("\n**Open.** ")
	if len(open) == 0 {
		b.WriteString("None.\n")
	} else {
		b.WriteString(strings.Join(open, ", ") + ".\n")
	}
	return b.String()
}
