// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package e2e

import (
	"context"
	"fmt"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/Azure/azure-service-operator/v2/pkg/genruntime"

	network "github.com/highfivelabs/aso-extensions/apis/arm/network/v20260301"
)

// A network profile in ASO's resource group (Upjet gap row 1): its container
// network interface configuration's IP configuration names a subnet by ARM
// ID; a subnet that is not there is refused on the Ready condition, and
// naming the one that is makes the profile Ready, sent as Azure takes it
// (each configuration's properties wrapped); deleted, it goes.
func TestNetworkProfile(t *testing.T) {
	ctx := context.Background()
	ns := namespace(t, "netprofile")
	strictCredential(t, ns, clientA)
	trustNamespace(ns)
	rgID := "/subscriptions/" + subID + "/resourceGroups/" + ns + "-rg"
	armFake.AddResource(rgID)
	resourceGroup(t, ns, "rg", ns+"-rg")
	vnetID := rgID + "/providers/Microsoft.Network/virtualNetworks/vnet"
	subnetID := vnetID + "/subnets/aci"
	armFake.AddResource(vnetID)
	armFake.AddResource(subnetID)

	profile := &network.NetworkProfile{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "aci"},
		Spec: network.NetworkProfile_Spec{
			Owner:    &genruntime.KnownResourceReference{Name: "rg"},
			Location: ptr("westus"),
			ContainerNetworkInterfaceConfigurations: []network.ContainerNetworkInterfaceConfiguration{{
				Name: ptr("eth0"),
				IpConfigurations: []network.IPConfigurationProfile{{
					Name: ptr("ipconfig"),
					Subnet: &network.Subnet_NetworkProfile_SubResourceEmbedded{
						Reference: &genruntime.ResourceReference{ARMID: vnetID + "/subnets/missing"},
					},
				}},
			}},
		},
	}
	if err := k8s.Create(ctx, profile); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "the refusal on the profile's Ready condition", notReadyWith(profile, "missing"))
	if err := change(t, profile, func(profile *network.NetworkProfile) {
		profile.Spec.ContainerNetworkInterfaceConfigurations[0].IpConfigurations[0].Subnet.Reference.ARMID = subnetID
	}); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "profile Ready", ready(profile))
	profileID := rgID + "/providers/Microsoft.Network/networkProfiles/aci"
	expectResource(t, profileID, func(r map[string]any) error {
		configs, _ := properties(r)["containerNetworkInterfaceConfigurations"].([]any)
		if len(configs) != 1 {
			return fmt.Errorf("properties: %v", properties(r))
		}
		config, _ := configs[0].(map[string]any)
		ipConfigs, _ := properties(config)["ipConfigurations"].([]any)
		if len(ipConfigs) != 1 {
			return fmt.Errorf("configuration: %v", config)
		}
		ipConfig, _ := ipConfigs[0].(map[string]any)
		subnet, _ := properties(ipConfig)["subnet"].(map[string]any)
		if config["name"] != "eth0" || ipConfig["name"] != "ipconfig" || subnet["id"] != subnetID {
			return fmt.Errorf("configuration: %v", config)
		}
		return nil
	})

	if err := k8s.Delete(ctx, profile); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "profile gone", gone(profile))
	if armFake.HasResource(profileID) {
		t.Errorf("%s is still in the fake", profileID)
	}
}
