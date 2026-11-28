// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package e2e

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/Azure/azure-service-operator/v2/pkg/genruntime"

	netapp "github.com/highfivelabs/aso-extensions/apis/arm/netapp/v20260801"
)

// Azure NetApp Files (docs/plan.md f93, row t21a) in ASO's resource group:
// an account joined to Active Directory (its password from a Secret, kept
// out of the status), a capacity pool, a snapshot policy, a volume in the
// pool on a subnet by ARM ID naming the policy by object, and a backup vault
// with a backup of the volume by object. A volume on a subnet that is not
// there is refused (the fake's rule), then fixed by a change; the CRD itself
// refuses a quota under 50 GiB. Deleted, children first, all go.
func TestNetAppFiles(t *testing.T) {
	ctx := context.Background()
	ns := namespace(t, "netapp")
	strictCredential(t, ns, clientA)
	trustNamespace(ns)
	rgID := "/subscriptions/" + subID + "/resourceGroups/" + ns + "-rg"
	subnetID := rgID + "/providers/Microsoft.Network/virtualNetworks/vnet/subnets/anf"
	for _, id := range []string{rgID, rgID + "/providers/Microsoft.Network/virtualNetworks/vnet", subnetID} {
		armFake.AddResource(id)
	}
	resourceGroup(t, ns, "rg", ns+"-rg")
	const adPassword = "YWQtam9pbi1wYXNz"
	if err := k8s.Create(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "ad"},
		StringData: map[string]string{"password": adPassword}}); err != nil {
		t.Fatal(err)
	}
	meta := func(name string) metav1.ObjectMeta { return metav1.ObjectMeta{Namespace: ns, Name: name} }
	owner := func(name string) *genruntime.KnownResourceReference {
		return &genruntime.KnownResourceReference{Name: name}
	}

	account := &netapp.NetAppAccount{ObjectMeta: meta("anf"), Spec: netapp.NetAppAccount_Spec{
		Owner: owner("rg"), Location: ptr("westus"),
		ActiveDirectories: []netapp.ActiveDirectory{{
			Domain: ptr("corp.example.com"), Dns: ptr("10.0.0.4"), SmbServerName: ptr("anf"), Username: ptr("join"),
			Password: &genruntime.SecretReference{Name: "ad", Key: "password"},
		}},
	}}
	pool := &netapp.NetAppAccountsCapacityPool{ObjectMeta: meta("pool"), Spec: netapp.NetAppAccountsCapacityPool_Spec{
		Owner: owner("anf"), Location: ptr("westus"), Size: ptr(4 << 40),
		ServiceLevel: ptr(netapp.PoolProperties_ServiceLevel_Premium),
	}}
	policy := &netapp.NetAppAccountsSnapshotPolicy{ObjectMeta: meta("hourly"), Spec: netapp.NetAppAccountsSnapshotPolicy_Spec{
		Owner: owner("anf"), Location: ptr("westus"), Enabled: ptr(true),
		HourlySchedule: &netapp.HourlySchedule{Minute: ptr(5), SnapshotsToKeep: ptr(24)},
	}}
	volume := &netapp.NetAppAccountsCapacityPoolsVolume{ObjectMeta: meta("data"), Spec: netapp.NetAppAccountsCapacityPoolsVolume_Spec{
		Owner: owner("pool"), Location: ptr("westus"), CreationToken: ptr("data"), UsageThreshold: ptr(100 << 30),
		SubnetReference: &genruntime.ResourceReference{ARMID: subnetID + "-missing"},
		DataProtection: &netapp.VolumePropertiesDataProtection{Snapshot: &netapp.VolumeSnapshotProperties{
			SnapshotPolicyReference: &genruntime.ResourceReference{Group: "netapp.azure.hfl.dev", Kind: "NetAppAccountsSnapshotPolicy", Name: "hourly"},
		}},
	}}
	vault := &netapp.NetAppAccountsBackupVault{ObjectMeta: meta("vault"), Spec: netapp.NetAppAccountsBackupVault_Spec{
		Owner: owner("anf"), Location: ptr("westus"),
	}}
	backup := &netapp.NetAppAccountsBackupVaultsBackup{ObjectMeta: meta("first"), Spec: netapp.NetAppAccountsBackupVaultsBackup_Spec{
		Owner: owner("vault"), Label: ptr("first"),
		VolumeResourceReference: &genruntime.ResourceReference{Group: "netapp.azure.hfl.dev", Kind: "NetAppAccountsCapacityPoolsVolume", Name: "data"},
	}}
	for _, o := range []client.Object{account, pool, policy, volume, vault} {
		if err := k8s.Create(ctx, o); err != nil {
			t.Fatalf("%s: %v", o.GetName(), err)
		}
	}
	for _, o := range []conditioned{account, pool, policy, vault} {
		eventually(t, timeout, o.GetName()+" Ready", ready(o))
	}
	eventually(t, timeout, "a volume on a missing subnet refused", notReadyWith(volume, "anf-missing"))
	if err := change(t, volume, func(v *netapp.NetAppAccountsCapacityPoolsVolume) {
		v.Spec.SubnetReference.ARMID = subnetID
	}); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "the volume Ready after the change", ready(volume))
	if err := k8s.Create(ctx, backup); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "backup Ready", ready(backup))

	accountID := rgID + "/providers/Microsoft.NetApp/netAppAccounts/anf"
	volumeID := accountID + "/capacityPools/pool/volumes/data"
	expectResource(t, accountID, func(r map[string]any) error {
		ads, _ := properties(r)["activeDirectories"].([]any)
		if len(ads) != 1 || !strings.Contains(fmt.Sprint(ads[0]), adPassword) {
			return fmt.Errorf("activeDirectories: %v", ads)
		}
		return nil
	})
	expectResource(t, volumeID, func(r map[string]any) error {
		p := properties(r)
		protection, _ := p["dataProtection"].(map[string]any)
		snapshot, _ := protection["snapshot"].(map[string]any)
		if p["subnetId"] != subnetID || p["creationToken"] != "data" || snapshot["snapshotPolicyId"] != accountID+"/snapshotPolicies/hourly" {
			return fmt.Errorf("properties: %v", p)
		}
		return nil
	})
	expectResource(t, accountID+"/backupVaults/vault/backups/first", func(r map[string]any) error {
		if properties(r)["volumeResourceId"] != volumeID {
			return fmt.Errorf("properties: %v", properties(r))
		}
		return nil
	})
	eventually(t, timeout, "the password out of the account's status", func() error {
		if err := k8s.Get(ctx, client.ObjectKeyFromObject(account), account); err != nil {
			return err
		}
		b, err := json.Marshal(account.Status)
		if err != nil {
			return err
		}
		if strings.Contains(string(b), adPassword) {
			return fmt.Errorf("the status holds the password: %s", b)
		}
		return nil
	})

	for _, o := range []client.Object{backup, vault, volume, policy, pool, account} {
		if err := k8s.Delete(ctx, o); err != nil {
			t.Fatal(err)
		}
		eventually(t, timeout, o.GetName()+" gone", gone(o))
	}
	if armFake.HasResource(accountID) {
		t.Errorf("%s is still in the fake", accountID)
	}
}
