// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package arm

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// Backup of an Azure file share: the storage account discovered and
// registered under its own container name, an inquiry before the share is
// protectable, the item named as the vault lists it, the container kept
// until it is unregistered and refused while it holds items, and the
// share and a locked account kept from deletion.
func TestFileShareBackup(t *testing.T) {
	a := New(func(string) bool { return true })
	rg := "/subscriptions/" + sub1 + "/resourceGroups/files"
	a.AddResource(rg)
	vault := rg + "/providers/Microsoft.RecoveryServices/vaults/v1"
	a.AddResource(vault)
	other := rg + "/providers/Microsoft.RecoveryServices/vaults/v2"
	a.AddResource(other)
	policy := vault + "/backupPolicies/files-daily"
	a.AddResource(policy)
	account := rg + "/providers/Microsoft.Storage/storageAccounts/st1"
	share := account + "/fileServices/default/shares/data"
	container := vault + "/backupFabrics/Azure/protectionContainers/StorageContainer;Storage;files;st1"
	register := func(extra string) string {
		return `{"properties":{"containerType":"StorageContainer","backupManagementType":"AzureStorage","sourceResourceId":"` + account + `"` + extra + `}}`
	}

	code, resp := do(t, a, http.MethodPut, container, register(""))
	expect(t, "an account that does not exist", code, resp, http.StatusNotFound)
	a.AddResource(account)
	code, resp = do(t, a, http.MethodPut, container, register(""))
	expect(t, "an account the vault has not discovered", code, resp, http.StatusNotFound)
	code, resp = do(t, a, http.MethodPost, vault+"/backupFabrics/Azure/refreshContainers", ``)
	expect(t, "refresh", code, resp, http.StatusAccepted)
	code, resp = do(t, a, http.MethodPut, vault+"/backupFabrics/Azure/protectionContainers/StorageContainer;Storage;files;st2", register(""))
	expect(t, "another account's container name", code, resp, http.StatusBadRequest)
	code, resp = do(t, a, http.MethodPut, container, register(`,"accessType":"IdentityBased"`))
	expect(t, "identity access with no identity", code, resp, http.StatusBadRequest)
	code, resp = do(t, a, http.MethodPut, container, register(`,"acquireStorageAccountLock":"NotAcquire"`))
	expect(t, "register", code, resp, http.StatusAccepted)
	c, _ := a.Resource(container)
	if p, _ := c["properties"].(map[string]any); p["registrationStatus"] != "Registered" || p["friendlyName"] != "st1" {
		t.Errorf("container: %v", c)
	}
	code, resp = do(t, a, http.MethodPut, container, register(`,"acquireStorageAccountLock":"Acquire"`))
	expect(t, "a change without Reregister", code, resp, http.StatusBadRequest)
	code, resp = do(t, a, http.MethodPut, container, register(`,"acquireStorageAccountLock":"NotAcquire","operationType":"Reregister","accessType":"IdentityBased","identityInfo":{"isSystemAssignedIdentity":true}`))
	expect(t, "re-register", code, resp, http.StatusAccepted)
	code, resp = do(t, a, http.MethodPost, other+"/backupFabrics/Azure/refreshContainers", ``)
	expect(t, "the other vault's refresh", code, resp, http.StatusAccepted)
	code, resp = do(t, a, http.MethodPut, other+"/backupFabrics/Azure/protectionContainers/StorageContainer;Storage;files;st1", register(""))
	expect(t, "an account registered with another vault", code, resp, http.StatusBadRequest)

	// Protectable only after an inquiry, and only shares there then.
	a.AddResource(share)
	name := FileShareItemName(share)
	item := container + "/protectedItems/" + name
	itemBody := func(source, policyID string) string {
		return `{"properties":{"protectedItemType":"AzureFileShareProtectedItem","sourceResourceId":"` + source + `","policyId":"` + policyID + `"}}`
	}
	list := func(collection string) []map[string]any {
		t.Helper()
		code, resp := do(t, a, http.MethodGet, vault+"/"+collection, ``)
		expect(t, collection, code, resp, http.StatusOK)
		var out struct{ Value []map[string]any }
		if err := json.Unmarshal([]byte(resp), &out); err != nil {
			t.Fatal(err)
		}
		return out.Value
	}
	if got := list("backupProtectableItems"); len(got) != 0 {
		t.Errorf("protectable before an inquiry: %v", got)
	}
	code, resp = do(t, a, http.MethodPut, item, itemBody(account, policy))
	expect(t, "a share not inquired", code, resp, http.StatusNotFound)
	code, resp = do(t, a, http.MethodPost, container+"/inquire", ``)
	expect(t, "inquire", code, resp, http.StatusAccepted)
	got := list("backupProtectableItems")
	if len(got) != 1 || got[0]["name"] != name {
		t.Fatalf("protectable: %v", got)
	}
	if p, _ := got[0]["properties"].(map[string]any); p["friendlyName"] != "data" || !strings.EqualFold(p["parentContainerFabricId"].(string), account) {
		t.Errorf("protectable item: %v", got[0])
	}

	code, resp = do(t, a, http.MethodPut, item, itemBody(rg+"/providers/Microsoft.Storage/storageAccounts/st9", policy))
	expect(t, "another account", code, resp, http.StatusBadRequest)
	code, resp = do(t, a, http.MethodPut, container+"/protectedItems/azurefileshare;0000", itemBody(account, policy))
	expect(t, "a name the vault did not list", code, resp, http.StatusNotFound)
	code, resp = do(t, a, http.MethodPut, item, itemBody(account, other+"/backupPolicies/p"))
	expect(t, "another vault's policy", code, resp, http.StatusBadRequest)
	code, resp = do(t, a, http.MethodPut, item, itemBody(account, policy))
	expect(t, "protect", code, resp, http.StatusAccepted)
	it, _ := a.Resource(item)
	if p, _ := it["properties"].(map[string]any); p["protectionState"] != "IRPending" || p["workloadType"] != "AzureFileShare" || p["friendlyName"] != "data" {
		t.Errorf("item: %v", it)
	}
	if got := list("backupProtectableItems"); len(got) != 0 {
		t.Errorf("a protected share is still protectable: %v", got)
	}
	if got := list("backupProtectedItems"); len(got) != 1 || got[0]["name"] != name {
		t.Errorf("protected: %v", got)
	}
	code, resp = do(t, a, http.MethodDelete, share, ``)
	expect(t, "deleting a backed-up share", code, resp, http.StatusConflict)
	code, resp = do(t, a, http.MethodDelete, container, ``)
	expect(t, "unregistering a container with items", code, resp, http.StatusBadRequest)

	code, resp = do(t, a, http.MethodDelete, item, ``)
	expect(t, "stop protection", code, resp, http.StatusAccepted)
	if !a.HasResource(container) {
		t.Error("the storage container went with its last item")
	}
	code, resp = do(t, a, http.MethodDelete, container, ``)
	expect(t, "unregister", code, resp, http.StatusAccepted)
	if a.HasResource(container) {
		t.Error("the container is still registered")
	}

	// A container that holds the account's lock keeps the account.
	code, resp = do(t, a, http.MethodPut, container, register(`,"acquireStorageAccountLock":"Acquire"`))
	expect(t, "register with the lock", code, resp, http.StatusAccepted)
	code, resp = do(t, a, http.MethodDelete, account, ``)
	expect(t, "deleting a locked account", code, resp, http.StatusConflict)
}
