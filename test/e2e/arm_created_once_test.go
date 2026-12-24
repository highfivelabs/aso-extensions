// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package e2e

import (
	"context"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/Azure/azure-service-operator/v2/pkg/genruntime"

	edgeorder "github.com/highfivelabs/aso-extensions/apis/arm/edgeorder/v20240201"
)

// A kind whose PUT only creates (patch 0080, docs/plan.md f137) and whose
// resource is in Azure already, with no poller to follow it, as after a
// restart of the manager while Azure was making it: nothing is sent and the
// object is not Ready until Azure has made it. A new object whose resource
// Azure failed to make before sends it, also when that resource holds what the
// object would send. Once an object has made its resource,
// no PUT follows, whatever Azure says of the resource later: failed,
// cancelled, or gone, which the Ready condition reports.
func TestCreatedOnceWaitsForAzure(t *testing.T) {
	ctx := context.Background()
	ns := namespace(t, "created-once")
	strictCredential(t, ns, clientA)
	trustNamespace(ns)
	rgID := "/subscriptions/" + subID + "/resourceGroups/" + ns + "-rg"
	armFake.AddResource(rgID)
	address := func(name, state string) (*edgeorder.Address, string) {
		id := rgID + "/providers/Microsoft.EdgeOrder/addresses/" + name
		armFake.AddResource(id)
		armFake.SetProvisioningState(id, state)
		obj := &edgeorder.Address{
			ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: name},
			Spec: edgeorder.Address_Spec{
				Location:       ptr("westus"),
				Owner:          &genruntime.KnownResourceReference{ARMID: rgID},
				ContactDetails: &edgeorder.ContactDetails{},
			},
		}
		if err := k8s.Create(ctx, obj); err != nil {
			t.Fatal(err)
		}
		return obj, id
	}

	making, id := address("making", "Creating")
	eventually(t, timeout, "an address Azure is making", readyReason(making, metav1.ConditionFalse, "Reconciling", ""))
	readAgain(t, "the address read again", id, requests("GET", id))
	if err := readyReason(making, metav1.ConditionFalse, "Reconciling", "")(); err != nil {
		t.Fatalf("while Azure makes it: %v", err)
	}
	armFake.SetProvisioningState(id, "Succeeded")
	eventually(t, timeout, "the address Ready once made", ready(making))
	if n := requests("PUT", id); n != 0 {
		t.Fatalf("%d PUTs of an address Azure had, want none", n)
	}

	failed, id := address("failed", "Failed")
	eventually(t, timeout, "an address Azure failed to make, sent again", ready(failed))
	time.Sleep(time.Second)
	if n := requests("PUT", id); n != 1 {
		t.Fatalf("%d PUTs of an address Azure failed to make, want 1", n)
	}

	// operatorSpec may change, which makes a new generation to reconcile.
	again := func() {
		t.Helper()
		if err := change(t, failed, func(a *edgeorder.Address) {
			if a.Spec.OperatorSpec == nil {
				a.Spec.OperatorSpec = &edgeorder.AddressOperatorSpec{}
			} else {
				a.Spec.OperatorSpec = nil
			}
		}); err != nil {
			t.Fatal(err)
		}
	}
	for _, state := range []string{"Failed", "Cancelled"} {
		armFake.SetProvisioningState(id, state)
		again()
		eventually(t, timeout, "an address made once and now "+state, readyReason(failed, metav1.ConditionFalse, "Failed", "is "+state))
	}
	armFake.RemoveResource(id)
	again()
	eventually(t, timeout, "an address made once and now gone", readyReason(failed, metav1.ConditionFalse, "AzureResourceNotFound", "no longer has"))
	time.Sleep(time.Second)
	if n := requests("PUT", id); n != 1 {
		t.Fatalf("%d PUTs of an address made once, want 1", n)
	}

	// The object deleted, and its failed resource left in Azure with all it was
	// sent: a new object like it sends it again rather than finding it there.
	kept, id := address("kept", "Failed")
	eventually(t, timeout, "an address to make twice", ready(kept))
	if err := change(t, kept, func(a *edgeorder.Address) {
		a.Annotations = map[string]string{"serviceoperator.azure.com/reconcile-policy": "detach-on-delete"}
	}); err != nil {
		t.Fatal(err)
	}
	spec := *kept.Spec.DeepCopy()
	if err := k8s.Delete(ctx, kept); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "the address's object gone", gone(kept))
	if !armFake.HasResource(id) {
		t.Fatal("the detached address is gone from Azure")
	}
	armFake.SetProvisioningState(id, "Failed")
	sent := requests("PUT", id)
	recreated := &edgeorder.Address{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "kept"}, Spec: spec}
	if err := k8s.Create(ctx, recreated); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "the new object Ready", ready(recreated))
	if n := requests("PUT", id); n != sent+1 {
		t.Fatalf("%d PUTs for a new object whose resource had failed, want 1", n-sent)
	}
}
