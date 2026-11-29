// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package insights

import "testing"

// The recorded ID round-trips: the component, the scope path, and the
// item's ID once Azure has assigned it.
func TestItemID(t *testing.T) {
	component := "/subscriptions/s/resourceGroups/rg/providers/Microsoft.Insights/components/app"
	for _, tc := range []struct{ scope, id, want string }{
		{"shared", "", component + "/analyticsItems"},
		{"shared", "3466c160-4a10-4df8-afdf-0007f3f6dee5", component + "/analyticsItems/3466c160-4a10-4df8-afdf-0007f3f6dee5"},
		{"user", "", component + "/myanalyticsItems"},
		{"user", "abc", component + "/myanalyticsItems/abc"},
	} {
		got := ItemID(component, tc.scope, tc.id)
		if got != tc.want {
			t.Errorf("ItemID(%q, %q) = %q, want %q", tc.scope, tc.id, got, tc.want)
		}
		c, id, err := parseItemID(got)
		if err != nil || c != component || id != tc.id {
			t.Errorf("parseItemID(%q) = %q, %q, %v", got, c, id, err)
		}
	}
	// A resource group or component whose name starts like a scope path is
	// no scope segment.
	odd := "/subscriptions/s/resourceGroups/myAnalyticsItems-rg/providers/Microsoft.Insights/components/analyticsItemsApp"
	if c, id, err := parseItemID(odd + "/analyticsItems"); err != nil || c != odd || id != "" {
		t.Errorf("parseItemID of a shared item under %s = %q, %q, %v", odd, c, id, err)
	}
	if c, id, err := parseItemID(odd + "/myanalyticsItems/x"); err != nil || c != odd || id != "x" {
		t.Errorf("parseItemID of a user item under %s = %q, %q, %v", odd, c, id, err)
	}
	if _, _, err := parseItemID(component); err == nil {
		t.Error("a component's ID parsed as an item's")
	}
}
