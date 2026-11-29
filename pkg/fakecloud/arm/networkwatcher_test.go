// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package arm

import (
	"net/http"
	"testing"
)

// Connection monitors' test groups and endpoints; address prefix sets' CIDRs.
func TestConnectionMonitorsAndAddressPrefixSets(t *testing.T) {
	a := New(func(string) bool { return true })
	rg := "/subscriptions/" + sub1 + "/resourceGroups/net"
	a.AddResource(rg)
	watcher := rg + "/providers/Microsoft.Network/networkWatchers/nw"
	a.AddResource(watcher)
	vm := rg + "/providers/Microsoft.Compute/virtualMachines/vm"
	a.AddResource(vm)
	put := func(what, path, body string, want int) {
		t.Helper()
		code, resp := do(t, a, http.MethodPut, path, body)
		expect(t, what, code, resp, want)
	}
	monitor := watcher + "/connectionMonitors/"
	monitorBody := func(sourceResource, groupSource string) string {
		return `{"location":"westus","properties":{"endpoints":[{"name":"vm","resourceId":"` + sourceResource + `"},{"name":"web","address":"www.example.com"}],` +
			`"testConfigurations":[{"name":"https","protocol":"Http"}],` +
			`"testGroups":[{"name":"g","sources":["` + groupSource + `"],"destinations":["web"],"testConfigurations":["https"]}]}}`
	}
	put("no test groups", monitor+"m", `{"location":"westus","properties":{}}`, http.StatusBadRequest)
	put("an endpoint the monitor lacks", monitor+"m", monitorBody(vm, "other"), http.StatusBadRequest)
	put("an endpoint's resource missing", monitor+"m", monitorBody(rg+"/providers/Microsoft.Compute/virtualMachines/gone", "vm"), http.StatusNotFound)
	put("a monitor", monitor+"m", monitorBody(vm, "vm"), http.StatusCreated)
	put("a v1 monitor", monitor+"v1", `{"location":"westus","properties":{"source":{"resourceId":"`+vm+`"},"destination":{"address":"10.0.0.4","port":443}}}`, http.StatusCreated)

	asg := rg + "/providers/Microsoft.Network/applicationSecurityGroups/web"
	a.AddResource(asg)
	sets := asg + "/addressPrefixSets/"
	put("no prefixes", sets+"s", `{"properties":{"addressPrefixes":[]}}`, http.StatusBadRequest)
	put("not CIDR", sets+"s", `{"properties":{"addressPrefixes":["10.0.0.1"]}}`, http.StatusBadRequest)
	put("prefixes", sets+"s", `{"properties":{"addressPrefixes":["10.0.0.0/16","2001:db8::/32"]}}`, http.StatusCreated)
}

// A packet capture targets a VM or a scale set that exists, by its
// targetType, keeps a scope for a scale set, and has a storage location
// (packetcapture.go, f98).
func TestPacketCaptures(t *testing.T) {
	a := New(func(string) bool { return true })
	rg := "/subscriptions/" + sub1 + "/resourceGroups/nw"
	watcher := rg + "/providers/Microsoft.Network/networkWatchers/nw"
	vm := rg + "/providers/Microsoft.Compute/virtualMachines/vm"
	vmss := rg + "/providers/Microsoft.Compute/virtualMachineScaleSets/vmss"
	account := rg + "/providers/Microsoft.Storage/storageAccounts/captures"
	for _, id := range []string{rg, watcher, vm, vmss, account} {
		a.AddResource(id)
	}
	put := func(what, name, props string, want int) {
		t.Helper()
		code, resp := do(t, a, http.MethodPut, watcher+"/packetCaptures/"+name, `{"properties":{`+props+`}}`)
		expect(t, what, code, resp, want)
	}
	storage := `"storageLocation":{"storageId":"` + account + `"}`
	put("no target", "a", storage, http.StatusBadRequest)
	put("a missing VM", "a", `"target":"`+rg+`/providers/Microsoft.Compute/virtualMachines/none",`+storage, http.StatusNotFound)
	put("a scale set as AzureVM", "a", `"target":"`+vmss+`",`+storage, http.StatusBadRequest)
	put("a VM as AzureVMSS", "a", `"target":"`+vm+`","targetType":"AzureVMSS",`+storage, http.StatusBadRequest)
	put("a scope on a VM", "a", `"target":"`+vm+`","scope":{"include":["0"]},`+storage, http.StatusBadRequest)
	put("no storage location", "a", `"target":"`+vm+`"`, http.StatusBadRequest)
	put("a missing storage account", "a", `"target":"`+vm+`","storageLocation":{"storageId":"`+rg+`/providers/Microsoft.Storage/storageAccounts/none"}`, http.StatusNotFound)
	put("a VM's capture", "vm", `"target":"`+vm+`","timeLimitInSeconds":60,`+storage, http.StatusCreated)
	put("a scale set's capture, two instances, to a local file", "vmss", `"target":"`+vmss+`","targetType":"AzureVMSS","scope":{"include":["0","1"]},"storageLocation":{"filePath":"/var/captures/c.cap"}`, http.StatusCreated)
}
