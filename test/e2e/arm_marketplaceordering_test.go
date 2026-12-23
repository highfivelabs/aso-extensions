// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package e2e

import (
	"context"
	"fmt"
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// Accepting an image's terms needs only the plan and accepted: the rest is
// what Azure says of the terms, sent back with the answer. The terms have no
// DELETE, so they stay when the object goes.
func TestMarketplaceAgreement(t *testing.T) {
	ctx := context.Background()
	ns := namespace(t, "marketplace")
	strictCredential(t, ns, clientA)
	trustNamespace(ns)
	id := "/subscriptions/" + subID + "/providers/Microsoft.MarketplaceOrdering/offerTypes/virtualmachine/publishers/contoso/offers/firewall/plans/byol/agreements/current"
	obj := &unstructured.Unstructured{Object: map[string]any{"spec": map[string]any{
		"owner":        map[string]any{"armId": "/subscriptions/" + subID},
		"operatorSpec": map[string]any{"publisherId": "contoso", "offerId": "firewall", "planId": "byol"},
		"properties":   map[string]any{"accepted": true},
	}}}
	obj.SetGroupVersionKind(schema.GroupVersionKind{Group: "marketplaceordering.azure.hfl.dev", Version: "v20210101", Kind: "Agreement"})
	obj.SetNamespace(ns)
	obj.SetName("firewall")
	obj.SetAnnotations(map[string]string{"serviceoperator.azure.com/reconcile-policy": "detach-on-delete"})
	if err := k8s.Create(ctx, obj); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "agreement Ready", readyUnstructured(obj))
	expectResource(t, id, func(r map[string]any) error {
		p := properties(r)
		if p["accepted"] != true || p["signature"] == nil || p["publisher"] != "contoso" || p["product"] != "firewall" || p["plan"] != "byol" {
			return fmt.Errorf("the terms are %v", p)
		}
		return nil
	})
	if err := k8s.Get(ctx, client.ObjectKeyFromObject(obj), obj); err != nil {
		t.Fatal(err)
	}
	if accepted, _, _ := unstructured.NestedBool(obj.Object, "status", "properties", "accepted"); !accepted {
		t.Fatalf("status is %v", obj.Object["status"])
	}
	if err := k8s.Delete(ctx, obj); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "agreement gone", gone(obj))
	if !armFake.HasResource(id) {
		t.Fatal("the terms are gone")
	}
}
