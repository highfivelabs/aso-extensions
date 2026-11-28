// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package arm

import (
	"net/http"
	"testing"
)

// A pool's size in TiB, a volume's quota and subnet, a backup's volume.
func TestNetApp(t *testing.T) {
	a := New(func(string) bool { return true })
	rg := "/subscriptions/" + sub1 + "/resourceGroups/files"
	account := rg + "/providers/Microsoft.NetApp/netAppAccounts/anf"
	subnet := rg + "/providers/Microsoft.Network/virtualNetworks/vnet/subnets/anf"
	for _, id := range []string{rg, account, subnet} {
		a.AddResource(id)
	}
	put := func(what, id, props string, want int) {
		t.Helper()
		code, resp := do(t, a, http.MethodPut, id, `{"location":"westus","properties":`+props+`}`)
		expect(t, what, code, resp, want)
	}
	pool := account + "/capacityPools/p"
	put("a pool of half a TiB", pool, `{"size":549755813888,"serviceLevel":"Standard"}`, http.StatusBadRequest)
	put("a pool of no service level", pool, `{"size":1099511627776}`, http.StatusBadRequest)
	put("a pool", pool, `{"size":2199023255552,"serviceLevel":"Premium"}`, http.StatusCreated)
	volume := pool + "/volumes/v"
	put("a volume of 10 GiB", volume, `{"creationToken":"v","usageThreshold":10737418240,"subnetId":"`+subnet+`"}`, http.StatusBadRequest)
	put("a volume of no path", volume, `{"usageThreshold":107374182400,"subnetId":"`+subnet+`"}`, http.StatusBadRequest)
	put("a volume on a missing subnet", volume, `{"creationToken":"v","usageThreshold":107374182400,"subnetId":"`+subnet+`x"}`, http.StatusNotFound)
	put("a volume", volume, `{"creationToken":"v","usageThreshold":107374182400,"subnetId":"`+subnet+`"}`, http.StatusCreated)
	backup := account + "/backupVaults/bv/backups/b"
	a.AddResource(account + "/backupVaults/bv")
	put("a backup of a missing volume", backup, `{"volumeResourceId":"`+volume+`x"}`, http.StatusNotFound)
	put("a backup", backup, `{"volumeResourceId":"`+volume+`"}`, http.StatusCreated)
}
