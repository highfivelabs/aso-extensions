// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package e2e

import (
	"context"
	"fmt"
	"maps"
	"reflect"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/Azure/azure-service-operator/v2/pkg/genruntime"

	network "github.com/highfivelabs/aso-extensions/apis/arm/network/v20261001preview"
)

// A private Traffic Manager profile with an endpoint, and a topology map with a
// site, each its own object: changing the parent sends the list Azure holds, so
// the child stays (docs/plan.md f172).
func TestPrivateTrafficManagerKeepsChildren(t *testing.T) {
	ctx := context.Background()
	ns := namespace(t, "private-tm")
	strictCredential(t, ns, clientA)
	trustNamespace(ns)
	rgID := "/subscriptions/" + subID + "/resourceGroups/" + ns + "-rg"
	armFake.AddResource(rgID)
	resourceGroup(t, ns, "rg", ns+"-rg")
	nw := rgID + "/providers/Microsoft.Network/"

	topology := &network.TopologyMap{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "offices"},
		Spec:       network.TopologyMap_Spec{Owner: &genruntime.KnownResourceReference{Name: "rg"}, Location: ptr("westeurope")},
	}
	site := &network.TopologyMapsSite{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "oslo"},
		Spec: network.TopologyMapsSite_Spec{
			Owner:      &genruntime.KnownResourceReference{Name: "offices"},
			Properties: &network.SiteProperties{VirtualNetworkReferences: []genruntime.ResourceReference{{ARMID: nw + "virtualNetworks/oslo"}}},
		},
	}
	profile := &network.PrivateTrafficManagerProfile{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "orders"},
		Spec:       network.PrivateTrafficManagerProfile_Spec{Owner: &genruntime.KnownResourceReference{Name: "rg"}, Location: ptr("westeurope")},
	}
	endpoint := &network.PrivateTrafficManagerProfilesEndpoint{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "primary"},
		Spec: network.PrivateTrafficManagerProfilesEndpoint_Spec{
			Owner:      &genruntime.KnownResourceReference{Name: "orders"},
			Properties: &network.EndpointProperties{Target: ptr("10.1.2.3"), Weight: ptr(7), Priority: ptr(2)},
		},
	}
	objs := []conditioned{topology, site, profile, endpoint}
	for _, o := range objs {
		if err := k8s.Create(ctx, o); err != nil {
			t.Fatal(err)
		}
	}
	for _, o := range objs {
		eventually(t, timeout, o.GetName()+" Ready", ready(o))
	}

	mapID, profileID := nw+"topologyMaps/offices", nw+"privateTrafficManagerProfiles/orders"
	children := map[string]string{mapID: mapID + "/sites/oslo", profileID: profileID + "/endpoints/primary"}
	before := map[string]map[string]any{}
	// All but the state, which is Azure's own and in no PUT.
	settings := func(r map[string]any) map[string]any {
		props := maps.Clone(properties(r))
		delete(props, "provisioningState")
		return props
	}
	for _, child := range children {
		r, _ := armFake.Resource(child)
		if before[child] = settings(r); len(before[child]) == 0 {
			t.Fatalf("%s has no settings: %v", child, r)
		}
	}
	if err := change(t, topology, func(o *network.TopologyMap) { o.Spec.Tags = map[string]string{"team": "network"} }); err != nil {
		t.Fatal(err)
	}
	if err := change(t, profile, func(o *network.PrivateTrafficManagerProfile) { o.Spec.Tags = map[string]string{"team": "network"} }); err != nil {
		t.Fatal(err)
	}
	for parent, child := range children {
		expectResource(t, parent, func(r map[string]any) error {
			if tags, _ := r["tags"].(map[string]any); tags["team"] != "network" {
				return fmt.Errorf("resource: %v", r)
			}
			return nil
		})
		if !armFake.HasResource(child) {
			t.Fatalf("a PUT of %s removed %s", parent, child)
		}
		if r, _ := armFake.Resource(child); !reflect.DeepEqual(settings(r), before[child]) {
			t.Errorf("a PUT of %s changed %s: %v, was %v", parent, child, settings(r), before[child])
		}
	}

	for _, o := range []client.Object{endpoint, profile, site, topology} {
		if err := k8s.Delete(ctx, o); err != nil {
			t.Fatal(err)
		}
		eventually(t, timeout, o.GetName()+" gone", gone(o))
	}
}
