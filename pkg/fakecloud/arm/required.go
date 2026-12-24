// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package arm

import (
	"net/http"
	"regexp"
	"slices"
	"strconv"
)

// requiredParameter is a query parameter or a header, besides api-version,
// without which Azure's specification has no operation of a type.
type requiredParameter struct {
	path    *regexp.Regexp // of one resource
	methods []string
	header  bool
	name    string
	value   *regexp.Regexp // nil for any value
}

func onResource(typ string) *regexp.Regexp {
	return regexp.MustCompile(`(?i)/providers/` + typ + `/[^/]+$`)
}

var requiredParameters = []requiredParameter{
	{
		path:    onResource(`Microsoft\.CustomerInsights/hubs/[^/]+/views`),
		methods: []string{http.MethodGet, http.MethodDelete}, name: "userId",
	},
	{
		path:    onResource(`Microsoft\.Sql/servers/[^/]+/databases/[^/]+/maintenanceWindows`),
		methods: []string{http.MethodGet, http.MethodPut}, name: "maintenanceWindowName",
	},
	{
		path:    onResource(`Microsoft\.Synapse/workspaces/[^/]+/sqlPools/[^/]+/maintenancewindows`),
		methods: []string{http.MethodGet, http.MethodPut}, name: "maintenanceWindowName",
	},
	{
		path:    onResource(`Microsoft\.Sql/servers/[^/]+/sqlVulnerabilityAssessments/[^/]+/baselines(?:/[^/]+/rules)?`),
		methods: []string{http.MethodGet, http.MethodPut, http.MethodDelete}, name: "systemDatabaseName", value: regexp.MustCompile(`^master$`),
	},
	{
		path:    onResource(`NewRelic\.Observability/monitors`),
		methods: []string{http.MethodDelete}, name: "userEmail",
	},
	{
		path:    onResource(`Microsoft\.ApiManagement/service/[^/]+/(?:tenant|portalconfigs)`),
		methods: []string{http.MethodPut}, header: true, name: "If-Match",
	},
	{
		path:    onResource(`Microsoft\.VMwareCloudSimple/dedicatedCloudNodes`),
		methods: []string{http.MethodPut}, header: true, name: "Referer",
	},
	{
		path:    onResource(`Microsoft\.VMwareCloudSimple/virtualMachines`),
		methods: []string{http.MethodPut, http.MethodDelete}, header: true, name: "Referer",
	},
}

// serveRequired refuses an operation that lacks a parameter it needs, so the
// conformance test of a kind whose controller does not send it fails.
func (a *ARM) serveRequired(w http.ResponseWriter, r *http.Request, path string) bool {
	for _, p := range requiredParameters {
		if !p.path.MatchString(path) || !slices.Contains(p.methods, r.Method) {
			continue
		}
		in, got := "query parameter", r.URL.Query().Get(p.name)
		if p.header {
			in, got = "header", r.Header.Get(p.name)
		}
		if got == "" || (p.value != nil && !p.value.MatchString(got)) {
			writeError(w, http.StatusBadRequest, "MissingParameter", "The "+in+" "+p.name+" is required, and is "+strconv.Quote(got)+".")
			return true
		}
	}
	return false
}
