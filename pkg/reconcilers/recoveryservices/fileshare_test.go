// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package recoveryservices

import (
	"testing"
)

// A storage account's container is named as Azure names it; anything else
// is refused.
func TestStorageContainerName(t *testing.T) {
	n, err := StorageContainerName("/subscriptions/s/resourceGroups/RG1/providers/Microsoft.Storage/storageAccounts/st1")
	if err != nil || n != "StorageContainer;Storage;RG1;st1" {
		t.Errorf("name %q %v", n, err)
	}
	if _, err := StorageContainerName("/subscriptions/s/resourceGroups/rg/providers/Microsoft.Compute/virtualMachines/vm"); err == nil {
		t.Error("a virtual machine was named")
	}
}

// A share's ID splits into its account and name; an account is no share.
func TestSplitFileShareID(t *testing.T) {
	a, s, err := SplitFileShareID("/subscriptions/s/resourceGroups/rg/providers/Microsoft.Storage/storageAccounts/st1/fileServices/default/shares/data")
	if err != nil || a != "/subscriptions/s/resourceGroups/rg/providers/Microsoft.Storage/storageAccounts/st1" || s != "data" {
		t.Errorf("%q %q %v", a, s, err)
	}
	if _, _, err := SplitFileShareID("/subscriptions/s/resourceGroups/rg/providers/Microsoft.Storage/storageAccounts/st1"); err == nil {
		t.Error("an account was taken for a share")
	}
}

// A share is found by its name and account, whichever field names the
// account (a protected item's sourceResourceId, a protectable item's
// parentContainerFabricId), in any case.
func TestFindShare(t *testing.T) {
	account := "/subscriptions/s/resourceGroups/rg/providers/Microsoft.Storage/storageAccounts/st1"
	items := []fileShareItem{
		{Name: "azurefileshare;other-account", Properties: fileShareItemProperties{FriendlyName: "data", ParentContainerFabricID: account + "x"}},
		{Name: "azurefileshare;other-share", Properties: fileShareItemProperties{FriendlyName: "logs", ParentContainerFabricID: account}},
		{Name: "azurefileshare;this", Properties: fileShareItemProperties{FriendlyName: "Data", ParentContainerFabricID: "/SUBSCRIPTIONS/s/resourcegroups/rg/providers/microsoft.storage/storageaccounts/st1"}},
	}
	if got := findShare(items, account, "data"); got != "azurefileshare;this" {
		t.Errorf("found %q", got)
	}
	protected := []fileShareItem{{Name: "azurefileshare;p", Properties: fileShareItemProperties{FriendlyName: "data", SourceResourceID: account}}}
	if got := findShare(protected, account, "data"); got != "azurefileshare;p" {
		t.Errorf("found %q among protected items", got)
	}
	if got := findShare(items, account, "none"); got != "" {
		t.Errorf("found %q for a share not listed", got)
	}
}

// A registered container matches until the lock, the access or the
// identity asked for differs.
func TestContainerMatches(t *testing.T) {
	sys := true
	current := &container{Properties: containerProperties{RegistrationStatus: "Registered", SourceResourceID: "/a", AcquireStorageAccountLock: "NotAcquire", AccessType: "KeyBased"}}
	want := &container{Properties: containerProperties{SourceResourceID: "/A", AcquireStorageAccountLock: "NotAcquire"}}
	if !containerMatches(current, want) {
		t.Error("the same registration does not match")
	}
	want.Properties.AcquireStorageAccountLock = "Acquire"
	if containerMatches(current, want) {
		t.Error("a lock change matches")
	}
	want.Properties.AcquireStorageAccountLock = "NotAcquire"
	want.Properties.AccessType = "IdentityBased"
	want.Properties.IdentityInfo = &containerIdentity{IsSystemAssignedIdentity: &sys}
	if containerMatches(current, want) {
		t.Error("an access change matches")
	}
	current.Properties.RegistrationStatus = "NotRegistered"
	if containerMatches(current, &container{Properties: containerProperties{SourceResourceID: "/a"}}) {
		t.Error("an unregistered container matches")
	}
}
