// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"sort"
	"strings"
)

// Distinct counting (HFL-918). attributes.csv has one row per path, so a
// definition used in several places (a subnet is a virtual network's
// properties.subnets[] and the body of the subnet's own PUT) is in it once
// per place. The headline figures count each field once per service
// instead: by its identity (AttrRow.Ident), the definition that declares it
// and the field. The rule is the same in config-connector-extensions and
// ack-extensions.
//
//   - The identity is the innermost definition entered by a $ref on the path
//     (its allOf parents are part of it, so a resource's tags stay its own),
//     named without the API version, and the rest of the path:
//     network/Microsoft.Network/virtualNetwork.json:SubnetPropertiesFormat.addressPrefix.
//   - A small definition, one with at most valueLeaves leaves wherever it is
//     used (SubResource {id}, a key and a value), is a value, not a record:
//     its fields count at each place it is used, under the definition that
//     uses it, so two references stay two attributes.
//   - A definition its parent definition uses for more than one field does
//     not anchor either (siblings: a disk's several encryption-key fields of
//     one definition): those fields are different settings, so they count
//     under the parent, Parent.field.x. Reuse under different parents still
//     counts once.
//   - An identity is covered when any of its paths in the service is: official
//     when an official kind covers one of them, else ours beyond official
//     when one of ours does, else uncovered.
//   - It is counted under one resource, its owner: the resource where it sits
//     at the fewest path segments, then the first by resource name.
//   - A path inside an embedded child collection, an array or map whose items
//     are the body of another resource of the service (a virtual network's
//     properties.subnets[] is a Subnet, the body of
//     virtualNetworks/subnets), never owns an identity: the field counts
//     under the child resource, not also the parent.
//
// The per-path counts are kept beside the distinct ones.

// valueLeaves: a definition with at most this many leaves is a value (above).
const valueLeaves = 3

// identOf is the identity of the leaf at path: the innermost anchor entered
// strictly above it, and the rest of the path; "" when there is none.
func identOf(anchors []identAnchor, path string) string {
	for i := len(anchors) - 1; i >= 0; i-- {
		a := anchors[i]
		if len(path) <= len(a.base) || !strings.HasPrefix(path, a.base) {
			continue
		}
		rel := path[len(a.base):]
		if strings.HasPrefix(rel, ".") {
			return a.ref + rel
		}
		if a.base == "" {
			return a.ref + "." + rel
		}
		return a.ref + rel // the definition is itself an array or a map
	}
	return ""
}

func segments(p string) int { return strings.Count(p, ".") + 1 }

type distinctOwner struct {
	ar       *AttrRow
	row      *ResRow
	segs     int
	embedded bool
	off, our bool // covered by an official kind, by ours, at any path
}

// better says whether a should own an identity instead of b: not inside an
// embedded child collection, then fewer segments (rows arrive by resource,
// then path, so the first seen wins a tie).
func better(a, b *distinctOwner) bool {
	if a.embedded != b.embedded {
		return !a.embedded
	}
	return a.segs < b.segs
}

// countDistinct sets Ident and Counted on every attribute row of the
// denominator, the distinct counts of every resource, and an
// embedded-child note on a resource with paths inside one.
func countDistinct(rows []*ResRow) {
	bySvc := map[string][]*ResRow{}
	var svcs []string
	for _, r := range rows {
		if r.Outside {
			continue
		}
		if bySvc[r.Service] == nil {
			svcs = append(svcs, r.Service)
		}
		bySvc[r.Service] = append(bySvc[r.Service], r)
	}
	sort.Strings(svcs)
	for _, svc := range svcs {
		rs := append([]*ResRow(nil), bySvc[svc]...)
		sort.SliceStable(rs, func(i, j int) bool { return strings.ToLower(rs[i].Resource) < strings.ToLower(rs[j].Resource) })
		// The leaves of each definition, at most over the places it is used.
		type occ struct{ ref, base string }
		type use struct{ parent, ref string }
		leaves := map[string]int{}
		fields := map[use]map[string]bool{}
		bodies := map[string][]string{}
		for _, r := range rs {
			if r.body != "" {
				bodies[r.body] = append(bodies[r.body], r.Resource)
			}
			n := map[occ]int{}
			for _, ar := range r.Attrs {
				as := ar.attr.Anchors
				for j, an := range as {
					if len(ar.attr.Path) > len(an.base) {
						n[occ{an.ref, an.base}]++
					}
					if j > 0 && len(an.base) >= len(as[j-1].base) {
						u := use{as[j-1].ref, an.ref}
						if fields[u] == nil {
							fields[u] = map[string]bool{}
						}
						fields[u][strings.TrimPrefix(an.base[len(as[j-1].base):], ".")] = true
					}
				}
			}
			for o, c := range n {
				if c > leaves[o.ref] {
					leaves[o.ref] = c
				}
			}
		}
		owners := map[string]*distinctOwner{}
		var order []string
		for _, r := range rs {
			embedded := map[string]int{}
			for _, ar := range r.Attrs {
				a := ar.attr
				var keep []identAnchor
				for j, an := range a.Anchors {
					if j == 0 || leaves[an.ref] > valueLeaves && len(fields[use{a.Anchors[j-1].ref, an.ref}]) < 2 {
						keep = append(keep, an)
					}
				}
				ar.Ident = identOf(keep, a.Path)
				if ar.Ident == "" {
					ar.Ident = r.Resource + "#" + a.Path
				}
				child := ""
			items:
				for _, it := range a.Items {
					for _, id := range bodies[it] {
						if id != r.Resource {
							child = id
							break items
						}
					}
				}
				if child != "" {
					embedded[child]++
				}
				o := ar.By == Official || ar.By == Both
				u := ar.By == Ours || ar.By == Both
				cand := &distinctOwner{ar: ar, row: r, segs: segments(a.Path), embedded: child != "", off: o, our: u}
				cur := owners[ar.Ident]
				if cur == nil {
					owners[ar.Ident] = cand
					order = append(order, ar.Ident)
					continue
				}
				cur.off = cur.off || o
				cur.our = cur.our || u
				if better(cand, cur) {
					cur.ar, cur.row, cur.segs, cur.embedded = cand.ar, cand.row, cand.segs, cand.embedded
				}
			}
			for _, ch := range sortedKeys(embedded) {
				r.Notes = append(r.Notes, fmt.Sprintf("embedded-child=%s:%d", ch, embedded[ch]))
			}
		}
		for _, id := range order {
			ow := owners[id]
			ow.ar.Counted = true
			ow.row.DTotal++
			switch {
			case ow.off:
				ow.row.DOfficial++
			case ow.our:
				ow.row.DOursBeyond++
			default:
				ow.row.DUnc++
			}
		}
	}
}
