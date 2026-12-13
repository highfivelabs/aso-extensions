// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package arm

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestGroupResources(t *testing.T) {
	const rg = "/subscriptions/s/resourceGroups/g"
	a := New(func(string) bool { return true })
	a.AddResource(rg)
	a.AddResource(rg + "/providers/Microsoft.Network/virtualNetworks/v")
	a.AddResource(rg + "/providers/Microsoft.Network/virtualNetworks/v/subnets/s")
	a.AddResource("/subscriptions/s/resourceGroups/other/providers/Microsoft.Network/virtualNetworks/w")

	get := func(path string) (int, []string) {
		req := httptest.NewRequest(http.MethodGet, path+"?api-version=2021-04-01", nil)
		req.Header.Set("Authorization", "Bearer t")
		rec := httptest.NewRecorder()
		a.ServeHTTP(rec, req)
		var body struct{ Value []struct{ Name string } }
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		var names []string
		for _, v := range body.Value {
			names = append(names, v.Name)
		}
		return rec.Code, names
	}
	if code, names := get(rg + "/resources"); code != http.StatusOK || len(names) != 1 || names[0] != "v" {
		t.Fatalf("list: %d %v, want 200 [v]: top-level resources of this group only", code, names)
	}
	if code, _ := get("/subscriptions/s/resourceGroups/none/resources"); code != http.StatusNotFound {
		t.Fatalf("list of a missing group: %d, want 404", code)
	}
}
