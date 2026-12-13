// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package arm

import (
	"net/http"
	"regexp"
	"sort"
	"strings"
)

var groupResources = regexp.MustCompile(`(?i)^(/subscriptions/[^/]+/resourcegroups/[^/]+)/resources$`)

// serveGroupResources answers a resource group's list of its top-level
// resources (Resources - List By Resource Group): as Azure, not the children
// of a resource. It reports whether the request was one.
func (a *ARM) serveGroupResources(w http.ResponseWriter, r *http.Request, path string) bool {
	m := groupResources.FindStringSubmatch(path)
	if m == nil || r.Method != http.MethodGet {
		return false
	}
	if !a.exists(m[1]) {
		writeError(w, http.StatusNotFound, "ResourceGroupNotFound", "The resource group "+m[1]+" was not found.")
		return true
	}
	var keys []string
	prefix := strings.ToLower(m[1]) + "/providers/"
	for key := range a.resources {
		// <namespace>/<type>/<name>: a child has two segments more.
		if rest, ok := strings.CutPrefix(key, prefix); ok && strings.Count(rest, "/") == 2 {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	value := []resource{}
	for _, key := range keys {
		value = append(value, *a.resources[key])
	}
	writeJSON(w, http.StatusOK, map[string]any{"value": value})
	return true
}
