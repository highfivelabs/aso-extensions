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
)

// A Site Recovery network mapping, Azure to Azure, on our generated fabrics:
// the hand-written VaultsReplicationNetworkMapping is owned by the primary
// fabric, sits under its azureNetwork (named at the claim), names the
// recovery fabric by object (sent by name) and the two virtual networks by
// ARM ID, and is PUT once (the fake refuses a second PUT) and followed to
// its end. Its fields are immutable (CEL); a mapping of the same network to
// the same fabric twice is refused (the fake's rule); deleted, it goes, and
// then its fabric can.
func TestVaultsReplicationNetworkMapping(t *testing.T) {
	ctx := context.Background()
	ns := namespace(t, "asrnm")
	strictCredential(t, ns, clientA)
	trustNamespace(ns)
	rgID := "/subscriptions/" + subID + "/resourceGroups/" + ns + "-rg"
	armFake.AddResource(rgID)
	resourceGroup(t, ns, "rg", ns+"-rg")
	westNet := rgID + "/providers/Microsoft.Network/virtualNetworks/west-net"
	eastNet := rgID + "/providers/Microsoft.Network/virtualNetworks/east-net"
	armFake.AddResource(westNet)
	armFake.AddResource(eastNet)
	on := func(name string) *genruntime.KnownResourceReference {
		return &genruntime.KnownResourceReference{Name: name}
	}

	vault := &rs.Vault{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "vault"},
		Spec: rs.Vault_Spec{
			AzureName: "dr", Owner: on("rg"), Location: ptr("eastus"),
			Sku: &rs.Sku{Name: ptr(rs.SkuName_RS0), Tier: ptr("Standard")},
		},
	}
	fabric := func(name, location string) *rs.VaultsReplicationFabric {
		return &rs.VaultsReplicationFabric{
			ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: name},
			Spec: rs.VaultsReplicationFabric_Spec{Owner: on("vault"), Properties: &rs.FabricCreationInputProperties{
				CustomDetails: &rs.FabricSpecificCreationInput{Azure: &rs.AzureFabricCreationInput{
					InstanceType: ptr(rs.AzureFabricCreationInput_InstanceType_Azure), Location: ptr(location),
				}},
			}},
		}
	}
	west, east := fabric("west", "westus"), fabric("east", "eastus")
	mapping := func(name string) *rsv.VaultsReplicationNetworkMapping {
		return &rsv.VaultsReplicationNetworkMapping{
			ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: name},
			Spec: rsv.VaultsReplicationNetworkMapping_Spec{
				Owner:                    on("west"),
				RecoveryFabricReference:  &genruntime.ResourceReference{Group: "recoveryservices.azure.hfl.dev", Kind: "VaultsReplicationFabric", Name: "east"},
				PrimaryNetworkReference:  &genruntime.ResourceReference{ARMID: westNet},
				RecoveryNetworkReference: &genruntime.ResourceReference{ARMID: eastNet},
			},
		}
	}
	m := mapping("west-to-east")
	defer func() {
		if t.Failed() {
			for _, l := range armFake.Requests() {
				if contains(l, ns) {
					t.Log("fake resource manager: " + l)
				}
			}
			_ = k8s.Get(ctx, client.ObjectKeyFromObject(m), m)
			t.Logf("mapping: annotations %v, spec %+v, status %+v", m.Annotations, m.Spec, m.Status)
		}
	}()
	for _, o := range []client.Object{vault, west, east, m} {
		if err := k8s.Create(ctx, o); err != nil {
			t.Fatal(err)
		}
	}
	eventually(t, timeout, "VaultsReplicationNetworkMapping Ready", ready(m))

	vaultID := rgID + "/providers/Microsoft.RecoveryServices/vaults/dr"
	westID := vaultID + "/replicationFabrics/west"
	mappingID := westID + "/replicationNetworks/azureNetwork/replicationNetworkMappings/west-to-east"
	if err := k8s.Get(ctx, client.ObjectKeyFromObject(m), m); err != nil {
		t.Fatal(err)
	}
	if m.Spec.AzureName != "west-to-east" || m.Spec.NetworkName != "azureNetwork" || m.Annotations[genruntime.ResourceIDAnnotation] != mappingID {
		t.Errorf("names: spec %+v, annotations %v", m.Spec, m.Annotations)
	}
	if m.Status.State != "Paired" || !strings.EqualFold(m.Status.RecoveryFabricArmId, vaultID+"/replicationFabrics/east") ||
		m.Status.RecoveryNetworkId != eastNet || m.Status.PrimaryNetworkId != westNet || m.Status.InstanceType != "AzureToAzure" {
		t.Errorf("status: %+v", m.Status)
	}
	expectResource(t, mappingID, func(r map[string]any) error {
		if properties(r)["recoveryFabricFriendlyName"] != "east" {
			return fmt.Errorf("resource: %v", r)
		}
		return nil
	})

	// Immutable.
	refused(t, change(t, m, func(m *rsv.VaultsReplicationNetworkMapping) {
		m.Spec.RecoveryNetworkReference = &genruntime.ResourceReference{ARMID: westNet}
	}), "a new recovery network", "immutable")
	// The same network to the same fabric again.
	again := mapping("again")
	if err := k8s.Create(ctx, again); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "a second mapping of the network refused", notReadyWith(again, "mapped to east already"))

	// Resyncs never PUT again (the fake would refuse it).
	puts := 0
	for _, l := range armFake.Requests() {
		if strings.HasPrefix(l, "PUT "+mappingID+" ") {
			puts++
		}
	}
	if puts != 1 {
		t.Errorf("%d PUTs of the mapping, want 1", puts)
	}

	for _, o := range []client.Object{again, m, west, east, vault} {
		if err := k8s.Delete(ctx, o); err != nil {
			t.Fatal(err)
		}
		eventually(t, timeout, fmt.Sprintf("%T %s gone", o, o.GetName()), gone(o))
	}
	if armFake.HasResource(mappingID) || armFake.HasResource(westID) {
		t.Fatal("the mapping or its fabric is still in Resource Manager")
	}
}
