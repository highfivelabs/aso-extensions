// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package e2e

import (
	"context"
	"fmt"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/Azure/azure-service-operator/v2/pkg/genruntime"

	relay "github.com/highfivelabs/aso-extensions/apis/arm/relay/v20260101"
)

// A Relay namespace with an authorization rule, a hybrid connection and a WCF
// relay (each with a rule), its network rule set and the approval of a private
// endpoint connection. All are deleted.
func TestRelayNamespace(t *testing.T) {
	ctx := context.Background()
	ns := namespace(t, "relay")
	strictCredential(t, ns, clientA)
	trustNamespace(ns)
	rgID := "/subscriptions/" + subID + "/resourceGroups/" + ns + "-rg"
	armFake.AddResource(rgID)
	resourceGroup(t, ns, "rg", ns+"-rg")
	nsID := rgID + "/providers/Microsoft.Relay/namespaces/" + ns + "-relay"
	armFake.AddResource(nsID + "/privateEndpointConnections/pe-conn")

	meta := func(name string) metav1.ObjectMeta { return metav1.ObjectMeta{Namespace: ns, Name: name} }
	owner := func(name string) *genruntime.KnownResourceReference {
		return &genruntime.KnownResourceReference{Name: name}
	}
	rights := []relay.AccessRights{relay.AccessRights_Listen, relay.AccessRights_Send}

	objs := []struct {
		obj conditioned
		id  string
	}{
		{&relay.Namespace{ObjectMeta: meta("ns"), Spec: relay.Namespace_Spec{
			AzureName: ns + "-relay", Owner: owner("rg"), Location: ptr("westus"),
			Sku: &relay.Sku{Name: ptr(relay.SkuName_Standard)},
		}}, nsID},
		{&relay.NamespacesAuthorizationRule{ObjectMeta: meta("rule"), Spec: relay.NamespacesAuthorizationRule_Spec{
			AzureName: "app", Owner: owner("ns"), Rights: rights,
		}}, nsID + "/authorizationRules/app"},
		{&relay.NamespacesHybridConnection{ObjectMeta: meta("hc"), Spec: relay.NamespacesHybridConnection_Spec{
			AzureName: "onprem", Owner: owner("ns"), RequiresClientAuthorization: ptr(true), UserMetadata: ptr("sql"),
		}}, nsID + "/hybridConnections/onprem"},
		{&relay.NamespacesHybridConnectionsAuthorizationRule{ObjectMeta: meta("hc-rule"), Spec: relay.NamespacesHybridConnectionsAuthorizationRule_Spec{
			AzureName: "listen", Owner: owner("hc"), Rights: rights,
		}}, nsID + "/hybridConnections/onprem/authorizationRules/listen"},
		{&relay.NamespacesWcfRelay{ObjectMeta: meta("wcf"), Spec: relay.NamespacesWcfRelay_Spec{
			AzureName: "wcf", Owner: owner("ns"), RelayType: ptr(relay.Relaytype_NetTcp),
		}}, nsID + "/wcfRelays/wcf"},
		{&relay.NamespacesWcfRelaysAuthorizationRule{ObjectMeta: meta("wcf-rule"), Spec: relay.NamespacesWcfRelaysAuthorizationRule_Spec{
			AzureName: "send", Owner: owner("wcf"), Rights: rights,
		}}, nsID + "/wcfRelays/wcf/authorizationRules/send"},
		{&relay.NamespacesNetworkRuleSet{ObjectMeta: meta("rules"), Spec: relay.NamespacesNetworkRuleSet_Spec{
			Owner: owner("ns"), DefaultAction: ptr(relay.DefaultAction_Deny),
			IpRules: []relay.NWRuleSetIpRules{{IpMask: ptr("203.0.113.0/24"), Action: ptr(relay.NetworkRuleIPAction_Allow)}},
		}}, nsID + "/networkRuleSets/default"},
		{&relay.NamespacesPrivateEndpointConnection{ObjectMeta: meta("connection"), Spec: relay.NamespacesPrivateEndpointConnection_Spec{
			AzureName: "pe-conn", Owner: owner("ns"),
			PrivateLinkServiceConnectionState: &relay.ConnectionState{Status: ptr(relay.PrivateLinkConnectionStatus_Approved)},
		}}, nsID + "/privateEndpointConnections/pe-conn"},
	}
	for _, o := range objs {
		if err := k8s.Create(ctx, o.obj); err != nil {
			t.Fatal(err)
		}
	}
	for _, o := range objs {
		eventually(t, timeout, o.id+" Ready", ready(o.obj))
		expectResource(t, o.id, func(map[string]any) error { return nil })
	}
	expectResource(t, nsID+"/hybridConnections/onprem", func(r map[string]any) error {
		if p := properties(r); p["requiresClientAuthorization"] != true || p["userMetadata"] != "sql" {
			return fmt.Errorf("resource: %v", r)
		}
		return nil
	})

	for i := len(objs) - 1; i >= 0; i-- {
		obj := objs[i].obj
		if err := k8s.Delete(ctx, obj); err != nil {
			t.Fatal(err)
		}
		eventually(t, timeout, objs[i].id+" gone", gone(obj))
	}
	if armFake.HasResource(nsID) {
		t.Fatalf("%s is still in Resource Manager", nsID)
	}
	// The network rule set has no DELETE: it is left, and goes with its namespace.
}
