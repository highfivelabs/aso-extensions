// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package arm

import (
	"net/http"
	"testing"
)

// A resource under a fixed pair that is no resource of its own (Sentinel's
// threatIntelligence/main, Defender's locations/{l}) needs only the scope
// above the pair.
func TestFixedParents(t *testing.T) {
	a := New(func(string) bool { return true })
	rg := "/subscriptions/" + sub1 + "/resourceGroups/sec"
	put := func(what, path, body string, want int) {
		t.Helper()
		code, resp := do(t, a, http.MethodPut, path, body)
		expect(t, what, code, resp, want)
	}
	jit := rg + "/providers/Microsoft.Security/locations/westeurope/jitNetworkAccessPolicies/default"
	indicator := rg + "/providers/Microsoft.OperationalInsights/workspaces/law/providers/Microsoft.SecurityInsights/threatIntelligence/main/indicators/i1"
	put("a JIT policy in a missing resource group", jit, `{"properties":{"virtualMachines":[]}}`, http.StatusNotFound)
	a.AddResource(rg)
	put("a JIT policy", jit, `{"properties":{"virtualMachines":[]}}`, http.StatusCreated)
	put("an indicator in a missing workspace", indicator, `{"kind":"indicator","properties":{}}`, http.StatusNotFound)
	a.AddResource(rg + "/providers/Microsoft.OperationalInsights/workspaces/law")
	put("an indicator", indicator, `{"kind":"indicator","properties":{}}`, http.StatusCreated)
	ontology := rg + "/providers/Microsoft.ResourceGraph/offerings/o1/ontologies/t1"
	activation := ontology + "/locations/westeurope/activation/default"
	put("an activation of a missing ontology", activation, `{"properties":{}}`, http.StatusNotFound)
	a.AddResource(ontology)
	put("an activation", activation, `{"properties":{}}`, http.StatusCreated)
	put("a bulk launch", rg+"/providers/Microsoft.ComputeBulkActions/locations/westeurope/launchBulkInstancesOperations/b1", `{"properties":{}}`, http.StatusCreated)
}
