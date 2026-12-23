// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package arm

import (
	"net/http"
	"testing"
)

// The keys Azure makes for a private cloud's ExpressRoute authorization and
// HCX site are kept across PUTs, and a DNS service is in the workload network
// the private cloud comes with, and in no other.
func TestVMwareSolution(t *testing.T) {
	a := New(func(string) bool { return true })
	rg := "/subscriptions/s/resourceGroups/rg"
	a.AddResource(rg)
	cloud := rg + "/providers/Microsoft.AVS/privateClouds/cloud"
	put := func(what, id, body string, want int) {
		t.Helper()
		code, resp := do(t, a, http.MethodPut, id, body)
		expect(t, what, code, resp, want)
	}
	key := func(id, name string) string {
		r, _ := a.Resource(id)
		props, _ := r["properties"].(map[string]any)
		k, _ := props[name].(string)
		return k
	}
	put("a DNS service before its private cloud", cloud+"/workloadNetworks/default/dnsServices/dns", `{"properties":{}}`, http.StatusNotFound)
	put("a private cloud", cloud, `{"location":"westus","sku":{"name":"av36"},"properties":{}}`, http.StatusCreated)
	put("a DNS service", cloud+"/workloadNetworks/default/dnsServices/dns", `{"properties":{}}`, http.StatusCreated)
	put("a DNS service in another network", cloud+"/workloadNetworks/other/dnsServices/dns", `{"properties":{}}`, http.StatusNotFound)
	for id, name := range map[string]string{cloud + "/authorizations/on-prem": "expressRouteAuthorizationKey", cloud + "/hcxEnterpriseSites/site": "activationKey"} {
		put(id, id, `{}`, http.StatusCreated)
		made := key(id, name)
		if made == "" {
			t.Fatalf("%s has no %s", id, name)
		}
		put(id+" again", id, `{"properties":{}}`, http.StatusOK)
		if got := key(id, name); got != made {
			t.Fatalf("%s: %s changed from %q to %q", id, name, made, got)
		}
	}
}
