// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package arm

import (
	"net/http"
	"testing"
)

// A plan's terms are there before anyone accepts them, and an acceptance has
// to take back the current ones.
func TestMarketplaceTerms(t *testing.T) {
	a := New(nil)
	id := "/subscriptions/s/providers/Microsoft.MarketplaceOrdering/offerTypes/virtualmachine/publishers/contoso/offers/firewall/plans/byol/agreements/current"
	a.addMarketplaceTerms(id)
	r, ok := a.Resource(id)
	if !ok {
		t.Fatal("no terms")
	}
	terms := r["properties"].(map[string]any)
	if terms["accepted"] != false || terms["plan"] != "byol" {
		t.Fatalf("terms are %v", terms)
	}
	for name, c := range map[string]struct {
		change map[string]any
		status int
	}{
		"the terms":         {nil, 0},
		"another signature": {map[string]any{"signature": "old"}, http.StatusBadRequest},
		"another plan":      {map[string]any{"plan": "hourly"}, http.StatusBadRequest},
	} {
		body := map[string]any{"accepted": true}
		for k, v := range terms {
			if k != "accepted" {
				body[k] = v
			}
		}
		for k, v := range c.change {
			body[k] = v
		}
		if status, _, msg := checkMarketplaceTerms(id, map[string]any{"properties": body}); status != c.status {
			t.Errorf("%s: %d %s, want %d", name, status, msg, c.status)
		}
	}
	if status, _, _ := checkMarketplaceTerms("/subscriptions/s/resourceGroups/rg", nil); status != 0 {
		t.Error("another resource is refused")
	}
}
