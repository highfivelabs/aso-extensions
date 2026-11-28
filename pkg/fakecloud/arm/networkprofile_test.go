// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package arm

import (
	"net/http"
	"testing"
)

// A network profile's configurations name an existing subnet.
func TestNetworkProfiles(t *testing.T) {
	a := New(func(string) bool { return true })
	rg := "/subscriptions/" + sub1 + "/resourceGroups/net"
	a.AddResource(rg)
	subnet := rg + "/providers/Microsoft.Network/virtualNetworks/vnet/subnets/aci"
	a.AddResource(subnet)
	put := func(what, body string, want int) {
		t.Helper()
		code, resp := do(t, a, http.MethodPut, rg+"/providers/Microsoft.Network/networkProfiles/p", body)
		expect(t, what, code, resp, want)
	}
	profile := func(config, ipConfigs string) string {
		return `{"location":"westus","properties":{"containerNetworkInterfaceConfigurations":[{"name":"` + config + `","properties":{"ipConfigurations":[` + ipConfigs + `]}}]}}`
	}
	ip := func(name, subnetID string) string {
		return `{"name":"` + name + `","properties":{"subnet":{"id":"` + subnetID + `"}}}`
	}
	put("a configuration without a name", profile("", ip("ip", subnet)), http.StatusBadRequest)
	put("a configuration without IP configurations", profile("eth0", ""), http.StatusBadRequest)
	put("two IP configurations of one name", profile("eth0", ip("ip", subnet)+","+ip("IP", subnet)), http.StatusBadRequest)
	put("an IP configuration without a subnet", profile("eth0", `{"name":"ip","properties":{}}`), http.StatusBadRequest)
	put("a missing subnet", profile("eth0", ip("ip", rg+"/providers/Microsoft.Network/virtualNetworks/vnet/subnets/gone")), http.StatusNotFound)
	put("a profile", profile("eth0", ip("ip", subnet)), http.StatusCreated)
	put("a profile with no configuration", `{"location":"westus","properties":{}}`, http.StatusOK)
}
