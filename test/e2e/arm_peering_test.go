// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package e2e

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/Azure/azure-service-operator/v2/pkg/genruntime"

	peering "github.com/highfivelabs/aso-extensions/apis/arm/peering/v20250501"
)

// A provider's direct peering with a registered ASN and a registered prefix,
// whose Peering Service keys, made by Azure, go to Secrets and are nowhere in
// the objects.
func TestPeeringServiceKeys(t *testing.T) {
	ctx := context.Background()
	ns := namespace(t, "peering")
	strictCredential(t, ns, clientA)
	trustNamespace(ns)
	rgID := "/subscriptions/" + subID + "/resourceGroups/" + ns + "-rg"
	armFake.AddResource(rgID)
	resourceGroup(t, ns, "rg", ns+"-rg")

	direct := &peering.Peering{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "direct"},
		Spec: peering.Peering_Spec{
			Owner: &genruntime.KnownResourceReference{Name: "rg"}, Location: ptr("westus"),
			Kind: ptr(peering.Kind("Direct")), Sku: &peering.PeeringSku{Name: ptr("Basic_Direct_Free")},
			PeeringLocation: ptr("Seattle"),
		},
	}
	onPeering := &genruntime.KnownResourceReference{Name: "direct"}
	asn := &peering.PeeringsRegisteredAsn{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "asn"},
		Spec: peering.PeeringsRegisteredAsn_Spec{
			Owner: onPeering, Asn: ptr(65001),
			OperatorSpec: &peering.PeeringsRegisteredAsnOperatorSpec{Secrets: &peering.PeeringsRegisteredAsnOperatorSecrets{
				PeeringServicePrefixKey: &genruntime.SecretDestination{Name: "asn-key", Key: "key"},
			}},
		},
	}
	prefix := &peering.PeeringsRegisteredPrefix{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "prefix"},
		Spec: peering.PeeringsRegisteredPrefix_Spec{
			Owner: onPeering, Prefix: ptr("192.0.2.0/24"),
			OperatorSpec: &peering.PeeringsRegisteredPrefixOperatorSpec{Secrets: &peering.PeeringsRegisteredPrefixOperatorSecrets{
				PeeringServicePrefixKey: &genruntime.SecretDestination{Name: "prefix-key", Key: "key"},
			}},
		},
	}
	for _, o := range []conditioned{direct, asn, prefix} {
		if err := k8s.Create(ctx, o); err != nil {
			t.Fatal(err)
		}
		eventually(t, timeout, o.GetName()+" Ready", ready(o))
	}

	id := rgID + "/providers/Microsoft.Peering/peerings/direct"
	for _, c := range []struct {
		o          conditioned
		id, secret string
	}{
		{asn, id + "/registeredAsns/asn", "asn-key"},
		{prefix, id + "/registeredPrefixes/prefix", "prefix-key"},
	} {
		var key string
		expectResource(t, c.id, func(r map[string]any) error {
			if key, _ = properties(r)["peeringServicePrefixKey"].(string); key == "" {
				return fmt.Errorf("no key: %v", r)
			}
			return nil
		})
		eventually(t, timeout, "the key in Secret "+c.secret, func() error {
			if got := secretValue(ns, c.secret, "key"); got != key {
				return fmt.Errorf("Secret %s does not hold the key Azure made", c.secret)
			}
			return nil
		})
		if err := k8s.Get(ctx, client.ObjectKeyFromObject(c.o), c.o); err != nil {
			t.Fatal(err)
		}
		if raw, err := json.Marshal(c.o); err != nil || strings.Contains(string(raw), key) {
			t.Fatalf("the key is in %s (%v)", c.o.GetName(), err)
		}
	}

	for _, o := range []conditioned{prefix, asn, direct} {
		if err := k8s.Delete(ctx, o); err != nil {
			t.Fatal(err)
		}
		eventually(t, timeout, o.GetName()+" gone", gone(o))
	}
	if armFake.HasResource(id) {
		t.Fatalf("%s is still in Resource Manager", id)
	}
}
