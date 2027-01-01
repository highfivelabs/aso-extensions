// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

// Package drift compares the body a generated kind would PUT with the
// resource as Azure's GET returns it. ASO's generic ARM reconciler (patch
// 0064) calls Compare before a PUT, and sends none when nothing differs; a
// krm.hfl.dev/reconcile-policy: observe object reports what differs
// (pkg/policy).
//
// Only what the body sets is compared: a property Azure adds (read-only
// properties, defaults, systemData, etags) is no difference. A property
// the body sets that Azure does not return (a password, a write-only
// field) is one: no read can show it is what the spec says.
//
// Some PUTs take the resource's properties as the body itself, and the GET
// returns them under "properties" (the access reviews, the subscription
// tenant policy). Such a body is compared with live's properties.
package drift

import (
	"fmt"
	"sort"
	"strings"
)

// Compare returns the paths (properties.a.b, properties.l[0].c) of the
// values in body that live holds differently, sorted. Empty when a PUT of
// body would change nothing Azure shows.
func Compare(body, live map[string]any) []string {
	var out []string
	if properties, ok := flatProperties(body, live); ok {
		for key, want := range body {
			if key != "name" {
				compareValue(join("properties", key), key, want, properties[key], &out)
			}
		}
	} else {
		compareObject("", body, live, &out)
	}
	sort.Strings(out)
	return out
}

// flatProperties is live's properties when body is the properties themselves:
// it has no "properties" of its own, none of the keys Azure keeps beside them
// (location, sku, tags), and live holds none of its keys (the name apart)
// beside them. Any other body is an ordinary one, so a value it sets that live
// does not hold there differs.
func flatProperties(body, live map[string]any) (map[string]any, bool) {
	properties, ok := live["properties"].(map[string]any)
	if !ok {
		return nil, false
	}
	for _, envelope := range []string{"properties", "location", "sku", "tags"} {
		if _, ok := body[envelope]; ok {
			return nil, false
		}
	}
	for key := range body {
		if _, ok := live[key]; ok && key != "name" {
			return nil, false
		}
	}
	return properties, true
}

// Summary is paths as a message: the first limit, and how many more.
func Summary(paths []string, limit int) string {
	if len(paths) <= limit {
		return strings.Join(paths, ", ")
	}
	return fmt.Sprintf("%s and %d more", strings.Join(paths[:limit], ", "), len(paths)-limit)
}

func join(path, key string) string {
	if path == "" {
		return key
	}
	return path + "." + key
}

func compareObject(path string, body, live map[string]any, out *[]string) {
	for key, want := range body {
		// The top-level name is the last segment of the URL the resource
		// is read from; Azure returns some children's as parent/child.
		if path == "" && key == "name" {
			continue
		}
		compareValue(join(path, key), key, want, live[key], out)
	}
}

func compareValue(path, key string, want, got any, out *[]string) {
	switch w := want.(type) {
	case nil:
		// Not set: omitted from the PUT in effect.
	case map[string]any:
		g, _ := got.(map[string]any)
		if got != nil && g == nil {
			*out = append(*out, path)
			return
		}
		compareObject(path, w, g, out)
	case []any:
		g, ok := got.([]any)
		if got != nil && !ok {
			*out = append(*out, path)
			return
		}
		if len(w) != len(g) {
			*out = append(*out, path)
			return
		}
		for i := range w {
			compareValue(fmt.Sprintf("%s[%d]", path, i), "", w[i], g[i], out)
		}
	case string:
		g, ok := got.(string)
		if !ok || !sameString(path, key, w, g) {
			*out = append(*out, path)
		}
	default:
		// Numbers (float64 from JSON) and booleans.
		if want != got {
			*out = append(*out, path)
		}
	}
}

// sameString compares a string as Azure keeps it: a location by its
// normalized name (West US 2 is westus2), an ARM ID without case (Azure
// returns resourcegroups for resourceGroups), anything else exactly.
func sameString(path, key, want, got string) bool {
	if want == got {
		return true
	}
	if path == "location" || key == "location" {
		return normalizeLocation(want) == normalizeLocation(got)
	}
	if isARMID(want) && isARMID(got) {
		return strings.EqualFold(want, got)
	}
	return false
}

func normalizeLocation(s string) string {
	return strings.ToLower(strings.ReplaceAll(s, " ", ""))
}

func isARMID(s string) bool {
	l := strings.ToLower(s)
	return strings.HasPrefix(l, "/subscriptions/") || strings.HasPrefix(l, "/providers/")
}
