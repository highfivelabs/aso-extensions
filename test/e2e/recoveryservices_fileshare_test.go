// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package e2e

import (
	"context"
	"fmt"
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/Azure/azure-service-operator/v2/pkg/genruntime"

	rs "github.com/highfivelabs/aso-extensions/apis/arm/recoveryservices/v20260701"
	rsv "github.com/highfivelabs/aso-extensions/apis/recoveryservices/v20260701"
	fakearm "github.com/highfivelabs/aso-extensions/pkg/fakecloud/arm"
)

// Backup of an Azure file share in our Recovery Services vault: a
// VaultsProtectionContainer registers the storage account (named from it,
// after a refresh of the vault's storage containers; the fake refuses an
// undiscovered account), then a VaultsProtectedFileShare finds the name
// Azure gives the share (an inquiry of the container, then the vault's
// protectable items), records it, and PUTs the item with our policy. All
// applied at once, as a chart does: the share waits for the container. The
// container is re-registered for a change of access; the share's state is
// changed; deleting the container first waits (the fake, as Azure, refuses
// to unregister a container with items) until the share is gone.
func TestVaultsProtectedFileShare(t *testing.T) {
	ctx := context.Background()
	ns := namespace(t, "rsfs")
	strictCredential(t, ns, clientA)
	trustNamespace(ns)
	rgID := "/subscriptions/" + subID + "/resourceGroups/" + ns + "-rg"
	armFake.AddResource(rgID)
	resourceGroup(t, ns, "rg", ns+"-rg")
	accountID := rgID + "/providers/Microsoft.Storage/storageAccounts/files1"
	shareID := accountID + "/fileServices/default/shares/data"
	armFake.AddResource(accountID)
	armFake.AddResource(shareID)

	vault := &rs.Vault{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "vault"},
		Spec: rs.Vault_Spec{
			AzureName: "files", Owner: &genruntime.KnownResourceReference{Name: "rg"}, Location: ptr("westus"),
			Sku: &rs.Sku{Name: ptr(rs.SkuName_RS0), Tier: ptr("Standard")},
		},
	}
	policy := &rs.VaultsBackupPolicy{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "daily"},
		Spec: rs.VaultsBackupPolicy_Spec{
			AzureName: "files-daily", Owner: &genruntime.KnownResourceReference{Name: "vault"}, Location: ptr("westus"),
			Properties: &rs.ProtectionPolicy{AzureStorage: &rs.AzureFileShareProtectionPolicy{
				BackupManagementType: ptr(rs.AzureFileShareProtectionPolicy_BackupManagementType_AzureStorage),
				WorkLoadType:         ptr(rs.WorkloadType_AzureFileShare),
				SchedulePolicy: &rs.SchedulePolicy{SimpleSchedulePolicy: &rs.SimpleSchedulePolicy{
					SchedulePolicyType:   ptr(rs.SimpleSchedulePolicy_SchedulePolicyType("SimpleSchedulePolicy")),
					ScheduleRunFrequency: ptr(rs.ScheduleRunType_Daily),
					ScheduleRunTimes:     []string{"2026-01-01T02:00:00Z"},
				}},
			}},
		},
	}
	container := &rsv.VaultsProtectionContainer{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "files1"},
		Spec: rsv.VaultsProtectionContainer_Spec{
			Owner:                   &genruntime.KnownResourceReference{Name: "vault"},
			SourceResourceReference: &genruntime.ResourceReference{ARMID: accountID},
		},
	}
	share := &rsv.VaultsProtectedFileShare{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "data"},
		Spec: rsv.VaultsProtectedFileShare_Spec{
			Owner:                   &genruntime.KnownResourceReference{Name: "vault"},
			SourceResourceReference: &genruntime.ResourceReference{ARMID: shareID},
			PolicyReference:         &genruntime.ResourceReference{Group: "recoveryservices.azure.hfl.dev", Kind: "VaultsBackupPolicy", Name: "daily"},
		},
	}
	defer func() {
		if t.Failed() {
			for _, l := range armFake.Requests() {
				if contains(l, ns) {
					t.Log("fake resource manager: " + l)
				}
			}
			_ = k8s.Get(ctx, client.ObjectKeyFromObject(share), share)
			t.Logf("share: annotations %v, spec %+v, status %+v", share.Annotations, share.Spec, share.Status)
			_ = k8s.Get(ctx, client.ObjectKeyFromObject(container), container)
			t.Logf("container: annotations %v, spec %+v, status %+v", container.Annotations, container.Spec, container.Status)
		}
	}()
	for _, o := range []client.Object{vault, policy, share, container} {
		if err := k8s.Create(ctx, o); err != nil {
			t.Fatal(err)
		}
	}
	eventually(t, timeout, "VaultsProtectionContainer Ready", ready(container))
	eventually(t, timeout, "VaultsProtectedFileShare Ready", ready(share))

	vaultID := rgID + "/providers/Microsoft.RecoveryServices/vaults/files"
	containerName := "StorageContainer;Storage;" + ns + "-rg;files1"
	containerID := vaultID + "/backupFabrics/Azure/protectionContainers/" + containerName
	itemName := fakearm.FileShareItemName(shareID)
	itemID := containerID + "/protectedItems/" + itemName
	for _, o := range []client.Object{container, share} {
		if err := k8s.Get(ctx, client.ObjectKeyFromObject(o), o); err != nil {
			t.Fatal(err)
		}
	}
	if container.Spec.AzureName != containerName || container.Status.RegistrationStatus != "Registered" || container.Status.AcquireStorageAccountLock != "NotAcquire" {
		t.Errorf("container: spec %+v, status %+v", container.Spec, container.Status)
	}
	if share.Spec.AzureName != itemName || share.Spec.ContainerName != containerName || share.Annotations[genruntime.ResourceIDAnnotation] != itemID {
		t.Errorf("share not named as the vault lists it: spec %+v, annotations %v", share.Spec, share.Annotations)
	}
	if share.Status.ProtectionState != "IRPending" || share.Status.FriendlyName != "data" || share.Status.WorkloadType != "AzureFileShare" ||
		!strings.EqualFold(share.Status.SourceResourceId, accountID) || !strings.EqualFold(share.Status.PolicyId, vaultID+"/backupPolicies/files-daily") {
		t.Errorf("share status: %+v", share.Status)
	}
	var refreshed, inquired bool
	for _, l := range armFake.Requests() {
		refreshed = refreshed || strings.HasPrefix(l, "POST "+vaultID+"/backupFabrics/Azure/refreshContainers ")
		inquired = inquired || strings.HasPrefix(l, "POST "+containerID+"/inquire ")
	}
	if !refreshed || !inquired {
		t.Errorf("refreshed %v, inquired %v", refreshed, inquired)
	}

	// Identity-based access: a re-registration.
	if err := change(t, container, func(c *rsv.VaultsProtectionContainer) {
		c.Spec.AccessType = ptr("IdentityBased")
		c.Spec.IdentityInfo = &rsv.ContainerIdentityInfo{IsSystemAssignedIdentity: ptr(true)}
	}); err != nil {
		t.Fatal(err)
	}
	expectResource(t, containerID, func(r map[string]any) error {
		if properties(r)["accessType"] != "IdentityBased" {
			return fmt.Errorf("resource: %v", r)
		}
		return nil
	})
	// Backups suspended.
	if err := change(t, share, func(s *rsv.VaultsProtectedFileShare) { s.Spec.ProtectionState = ptr("BackupsSuspended") }); err != nil {
		t.Fatal(err)
	}
	expectResource(t, itemID, func(r map[string]any) error {
		if properties(r)["protectionState"] != "BackupsSuspended" {
			return fmt.Errorf("resource: %v", r)
		}
		return nil
	})

	// The container deleted first waits for the share.
	if err := k8s.Delete(ctx, container); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "container delete refused while it holds the share", notReadyWith(container, "holds protected items"))
	for _, o := range []client.Object{share, container, policy, vault} {
		if err := k8s.Delete(ctx, o); client.IgnoreNotFound(err) != nil {
			t.Fatal(err)
		}
		eventually(t, timeout, fmt.Sprintf("%T gone", o), gone(o))
	}
	if armFake.HasResource(itemID) || armFake.HasResource(containerID) {
		t.Fatal("the share's item or the container is still in Resource Manager")
	}
}

// A container's source must be a storage account, and a share's a file
// share: refused at the claim.
func TestVaultsProtectionContainerRefusesOtherSources(t *testing.T) {
	ctx := context.Background()
	ns := namespace(t, "rsfx")
	strictCredential(t, ns, clientA)
	trustNamespace(ns)
	rgID := "/subscriptions/" + subID + "/resourceGroups/" + ns + "-rg"
	armFake.AddResource(rgID)
	resourceGroup(t, ns, "rg", ns+"-rg")
	vault := &rs.Vault{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "vault"},
		Spec: rs.Vault_Spec{
			AzureName: "files", Owner: &genruntime.KnownResourceReference{Name: "rg"}, Location: ptr("westus"),
			Sku: &rs.Sku{Name: ptr(rs.SkuName_RS0), Tier: ptr("Standard")},
		},
	}
	container := &rsv.VaultsProtectionContainer{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "vm"},
		Spec: rsv.VaultsProtectionContainer_Spec{
			Owner:                   &genruntime.KnownResourceReference{Name: "vault"},
			SourceResourceReference: &genruntime.ResourceReference{ARMID: rgID + "/providers/Microsoft.Compute/virtualMachines/app"},
		},
	}
	share := &rsv.VaultsProtectedFileShare{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "account"},
		Spec: rsv.VaultsProtectedFileShare_Spec{
			Owner:                   &genruntime.KnownResourceReference{Name: "vault"},
			SourceResourceReference: &genruntime.ResourceReference{ARMID: rgID + "/providers/Microsoft.Storage/storageAccounts/files1"},
			ProtectionState:         ptr("ProtectionStopped"),
		},
	}
	for _, o := range []client.Object{vault, container, share} {
		if err := k8s.Create(ctx, o); err != nil {
			t.Fatal(err)
		}
	}
	eventually(t, timeout, "VaultsProtectionContainer refused", notReadyWith(container, "not a storage account"))
	eventually(t, timeout, "VaultsProtectedFileShare refused", notReadyWith(share, "not an Azure file share"))
	for _, o := range []client.Object{container, share, vault} {
		if err := k8s.Delete(ctx, o); err != nil {
			t.Fatal(err)
		}
		eventually(t, timeout, fmt.Sprintf("%T gone", o), gone(o))
	}
}
