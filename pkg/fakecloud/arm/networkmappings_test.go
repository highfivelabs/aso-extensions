// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package arm

import (
	"net/http"
	"testing"
)

// A Site Recovery network mapping: under an Azure fabric's one network,
// to another fabric of the vault, each network in its fabric's region, made
// once and never PUT again, long-running, and its fabric kept until it goes.
func TestNetworkMappings(t *testing.T) {
	a := New(func(string) bool { return true })
	rg := "/subscriptions/" + sub1 + "/resourceGroups/dr"
	a.AddResource(rg)
	vault := rg + "/providers/Microsoft.RecoveryServices/vaults/v1"
	a.AddResource(vault)
	fabric := func(name, location string) string {
		id := vault + "/replicationFabrics/" + name
		code, resp := do(t, a, http.MethodPut, id, `{"properties":{"customDetails":{"instanceType":"Azure","location":"`+location+`"}}}`)
		if code >= 300 {
			t.Fatalf("fabric %s: %d %s", name, code, resp)
		}
		return id
	}
	primary := fabric("east", "eastus")
	recovery := fabric("west", "westus")
	vnet := func(name, location string) string {
		id := rg + "/providers/Microsoft.Network/virtualNetworks/" + name
		code, resp := do(t, a, http.MethodPut, id, `{"location":"`+location+`","properties":{"addressSpace":{"addressPrefixes":["10.0.0.0/16"]}}}`)
		if code >= 300 {
			t.Fatalf("vnet %s: %d %s", name, code, resp)
		}
		return id
	}
	eastNet, westNet := vnet("east-net", "eastus"), vnet("west-net", "westus")
	mapping := primary + "/replicationNetworks/azureNetwork/replicationNetworkMappings/east-to-west"
	body := func(fabricName, primaryNet, recoveryNet string) string {
		return `{"properties":{"recoveryFabricName":"` + fabricName + `","recoveryNetworkId":"` + recoveryNet + `","fabricSpecificDetails":{"instanceType":"AzureToAzure","primaryNetworkId":"` + primaryNet + `"}}}`
	}

	code, resp := do(t, a, http.MethodPut, vault+"/replicationFabrics/none/replicationNetworks/azureNetwork/replicationNetworkMappings/m", body("west", eastNet, westNet))
	expect(t, "a missing fabric", code, resp, http.StatusNotFound)
	code, resp = do(t, a, http.MethodPut, primary+"/replicationNetworks/other/replicationNetworkMappings/m", body("west", eastNet, westNet))
	expect(t, "another network of an Azure fabric", code, resp, http.StatusNotFound)
	code, resp = do(t, a, http.MethodPut, mapping, body("north", eastNet, westNet))
	expect(t, "a missing recovery fabric", code, resp, http.StatusNotFound)
	code, resp = do(t, a, http.MethodPut, mapping, body("east", eastNet, westNet))
	expect(t, "its own fabric as recovery", code, resp, http.StatusBadRequest)
	code, resp = do(t, a, http.MethodPut, mapping, body("west", eastNet, rg+"/providers/Microsoft.Network/virtualNetworks/none"))
	expect(t, "a missing recovery network", code, resp, http.StatusNotFound)
	code, resp = do(t, a, http.MethodPut, mapping, body("west", westNet, westNet))
	expect(t, "a primary network in another region", code, resp, http.StatusBadRequest)
	code, resp = do(t, a, http.MethodPut, mapping, `{"properties":{"recoveryFabricName":"west","recoveryNetworkId":"`+westNet+`","fabricSpecificDetails":{"instanceType":"AzureToAzure"}}}`)
	expect(t, "an AzureToAzure mapping with no primary network", code, resp, http.StatusBadRequest)

	code, resp = do(t, a, http.MethodPut, mapping, body("west", eastNet, westNet))
	expect(t, "map", code, resp, http.StatusAccepted)
	m, ok := a.Resource(mapping)
	if p, _ := m["properties"].(map[string]any); !ok || p["state"] != "Paired" || p["recoveryFabricArmId"] != recovery {
		t.Errorf("mapping: %v", m)
	}
	code, resp = do(t, a, http.MethodPut, mapping, body("west", eastNet, westNet))
	expect(t, "a second PUT", code, resp, http.StatusConflict)
	code, resp = do(t, a, http.MethodPut, primary+"/replicationNetworks/azureNetwork/replicationNetworkMappings/again", body("west", eastNet, westNet))
	expect(t, "the network mapped twice", code, resp, http.StatusConflict)
	code, resp = do(t, a, http.MethodDelete, primary, ``)
	expect(t, "a fabric with mappings", code, resp, http.StatusBadRequest)
	code, resp = do(t, a, http.MethodDelete, mapping, ``)
	expect(t, "delete", code, resp, http.StatusAccepted)
	if a.HasResource(mapping) {
		t.Error("the mapping is still there")
	}
	code, resp = do(t, a, http.MethodDelete, primary, ``)
	if code >= 300 {
		t.Errorf("fabric delete: %d %s", code, resp)
	}
}
