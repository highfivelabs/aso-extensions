// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package web

import "testing"

// isApp takes a site's or a slot's ARM ID and nothing that could change the
// request URL it is put into.
func TestIsApp(t *testing.T) {
	sub := "/subscriptions/00000000-0000-0000-0000-000000000001/resourceGroups/rg-1.(a)/providers/Microsoft.Web/sites/app-1"
	for id, want := range map[string]bool{
		sub:                    true,
		sub + "/slots/staging": true,
		sub + "/":              false,
		sub + "/config/x":      false,
		sub + "?api-version=1": false,
		sub + "#x":             false,
		sub + "%2Fslots%2Fx":   false,
		sub + "/slots/..":      false,
		"/subscriptions/s/resourceGroups/rg/providers/Microsoft.Storage/storageAccounts/st": false,
	} {
		if got := isApp(id); got != want {
			t.Errorf("isApp(%q) = %v, want %v", id, got, want)
		}
	}
}

// staticSiteSection takes a static web app's ARM ID and a build's name, and
// nothing that could change the request URL they are put into.
func TestStaticSiteSection(t *testing.T) {
	site := "/subscriptions/00000000-0000-0000-0000-000000000001/resourceGroups/rg-1.(a)/providers/Microsoft.Web/staticSites/app-1"
	build := func(s string) *string { return &s }
	for _, c := range []struct {
		site  string
		build *string
		want  string
	}{
		{site, nil, site + "/config/appsettings"},
		{site, build("12"), site + "/builds/12/config/appsettings"},
		{site, build("../x"), ""},
		{site, build("a/b"), ""},
		{site, build("a?b"), ""},
		{site, build(""), ""},
		{site + "?x=1", nil, ""},
		{site + "/builds/12", nil, ""},
		{"/subscriptions/00000000-0000-0000-0000-000000000001/resourceGroups/rg/providers/Microsoft.Web/sites/app", nil, ""},
	} {
		got, err := staticSiteSection(c.site, c.build, "appsettings")
		if got != c.want || (err != nil) != (c.want == "") {
			t.Errorf("staticSiteSection(%q, %v) = %q, %v; want %q", c.site, c.build, got, err, c.want)
		}
	}
}
