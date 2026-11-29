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

	asostorage "github.com/Azure/azure-service-operator/v2/api/storage/v20260601/storage"
	"github.com/Azure/azure-service-operator/v2/pkg/genruntime"
	"github.com/Azure/azure-service-operator/v2/pkg/genruntime/conditions"

	st "github.com/highfivelabs/aso-extensions/apis/storage/v20260901"
)

// Blob container immutability policies of docs/plan.md f96, written by
// hand, on ASO's StorageAccountsBlobServicesContainer stand-ins: an
// unlocked policy is made, changed (PUT with If-Match) and deleted (DELETE
// with If-Match, which the fake requires); a locked one is made and locked,
// extended (POST extend), cannot be unlocked or shortened (CEL), and its
// object's delete is refused, Ready false, until detach-on-delete, which
// leaves the policy in Azure.
func TestImmutabilityPolicies(t *testing.T) {
	ctx := context.Background()
	ns := namespace(t, "st-worm")
	strictCredential(t, ns, clientA)
	trustNamespace(ns)
	rgID := "/subscriptions/" + subID + "/resourceGroups/" + ns + "-rg"
	accountID := rgID + "/providers/Microsoft.Storage/storageAccounts/worm" + strings.ReplaceAll(ns, "-", "")
	armFake.AddResource(rgID)
	armFake.AddResource(accountID)
	resourceGroup(t, ns, "rg", ns+"-rg")
	containerOf := func(name string) string {
		id := accountID + "/blobServices/default/containers/" + name
		armFake.AddResource(id)
		c := &asostorage.StorageAccountsBlobServicesContainer{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: name}}
		c.Spec.AzureName, c.Spec.Owner = name, &genruntime.KnownResourceReference{Name: "blob"}
		asoStandIn(t, c, id)
		return id
	}
	draftID := containerOf("drafts") + "/immutabilityPolicies/default"
	recordsID := containerOf("records") + "/immutabilityPolicies/default"
	policy := func(name, container string, days int, locked bool) *st.StorageAccountsBlobServicesContainersImmutabilityPolicy {
		return &st.StorageAccountsBlobServicesContainersImmutabilityPolicy{
			ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: name},
			Spec: st.StorageAccountsBlobServicesContainersImmutabilityPolicy_Spec{
				Owner: &genruntime.KnownResourceReference{Name: container}, ImmutabilityPeriodSinceCreationInDays: days, Locked: locked,
			},
		}
	}
	days := func(id string) (int, string) {
		r, ok := armFake.Resource(id)
		if !ok {
			return -1, ""
		}
		p := properties(r)
		d, _ := p["immutabilityPeriodSinceCreationInDays"].(float64)
		s, _ := p["state"].(string)
		return int(d), s
	}
	inAzure := func(id string, wantDays int, wantState string) func() error {
		return func() error {
			if d, s := days(id); d != wantDays || s != wantState {
				return fmt.Errorf("%s: %d days, %q; want %d, %q", id, d, s, wantDays, wantState)
			}
			return nil
		}
	}

	both := policy("both", "drafts", 7, false)
	both.Spec.AllowProtectedAppendWrites, both.Spec.AllowProtectedAppendWritesAll = true, true
	if err := k8s.Create(ctx, both); err == nil || !strings.Contains(err.Error(), "mutually exclusive") {
		t.Fatalf("both append-write settings: %v", err)
	}

	// An object whose resource-id annotation names another container's
	// policy (set before the claim, with the finalizer, so the claim never
	// runs) is refused: the target is always derived from the owner.
	other := containerOf("other")
	forged := policy("forged", "other", 7, true)
	forged.Finalizers = []string{"serviceoperator.azure.com/finalizer"}
	forged.Annotations = map[string]string{genruntime.ResourceIDAnnotation: draftID}
	if err := k8s.Create(ctx, forged); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "a forged resource-id refused", notReadyWith(forged, "is not its owner's immutability policy"))
	if armFake.HasResource(draftID) || armFake.HasResource(other+"/immutabilityPolicies/default") {
		t.Fatal("a policy was made through a forged resource-id")
	}
	if err := k8s.Delete(ctx, forged); err != nil {
		t.Fatal(err)
	}
	if err := change(t, forged, func(p *st.StorageAccountsBlobServicesContainersImmutabilityPolicy) { p.Finalizers = nil }); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "the forged object gone", gone(forged))

	// Unlocked: made, changed with If-Match, deleted with If-Match.
	drafts := policy("drafts", "drafts", 7, false)
	if err := k8s.Create(ctx, drafts); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "the unlocked policy Ready", ready(drafts))
	eventually(t, timeout, "7 days, unlocked", inAzure(draftID, 7, "Unlocked"))
	if err := change(t, drafts, func(p *st.StorageAccountsBlobServicesContainersImmutabilityPolicy) {
		p.Spec.ImmutabilityPeriodSinceCreationInDays = 3
		p.Spec.AllowProtectedAppendWrites = true
	}); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "shortened while unlocked", inAzure(draftID, 3, "Unlocked"))
	eventually(t, timeout, "the status", func() error {
		if err := k8s.Get(ctx, client.ObjectKeyFromObject(drafts), drafts); err != nil {
			return err
		}
		if s := drafts.Status; s.State != "Unlocked" || s.Etag == "" || s.ImmutabilityPeriodSinceCreationInDays != 3 || !s.AllowProtectedAppendWrites {
			return fmt.Errorf("status: %+v", s)
		}
		return nil
	})
	if err := k8s.Delete(ctx, drafts); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "the unlocked policy's object gone", gone(drafts))
	if armFake.HasResource(draftID) {
		t.Fatal("the unlocked policy is still in Azure after its object was deleted")
	}

	// Locked: made and locked, extended, never unlocked or shortened.
	records := policy("records", "records", 7, true)
	if err := k8s.Create(ctx, records); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "the locked policy Ready", ready(records))
	eventually(t, timeout, "7 days, locked", inAzure(recordsID, 7, "Locked"))
	if err := change(t, records, func(p *st.StorageAccountsBlobServicesContainersImmutabilityPolicy) { p.Spec.Locked = false }); err == nil || !strings.Contains(err.Error(), "cannot be unlocked") {
		t.Fatalf("unlocking: %v", err)
	}
	if err := change(t, records, func(p *st.StorageAccountsBlobServicesContainersImmutabilityPolicy) {
		p.Spec.ImmutabilityPeriodSinceCreationInDays = 3
	}); err == nil || !strings.Contains(err.Error(), "can only be extended") {
		t.Fatalf("shortening a locked policy: %v", err)
	}
	if err := change(t, records, func(p *st.StorageAccountsBlobServicesContainersImmutabilityPolicy) {
		p.Spec.ImmutabilityPeriodSinceCreationInDays = 30
	}); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "extended to 30 days", inAzure(recordsID, 30, "Locked"))

	// Deleting the object of a locked policy is refused until detached.
	if err := k8s.Delete(ctx, records); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "the delete refused", func() error {
		if err := k8s.Get(ctx, client.ObjectKeyFromObject(records), records); err != nil {
			return err
		}
		c, ok := conditions.GetCondition(records, conditions.ConditionTypeReady)
		if !ok || c.Reason != "LockedPolicyCannotBeDeleted" || !strings.Contains(c.Message, "detach-on-delete") {
			return fmt.Errorf("ready: %+v", c)
		}
		return nil
	})
	if err := change(t, records, func(p *st.StorageAccountsBlobServicesContainersImmutabilityPolicy) {
		genruntime.AddAnnotation(p, "serviceoperator.azure.com/reconcile-policy", "detach-on-delete")
	}); err != nil {
		t.Fatal(err)
	}
	// ASO reconciles on a change of reconcile-policy only to or from skip, so
	// on an object already being deleted detach-on-delete takes effect at the
	// next retry (LockedDeleteRequeue, ten minutes) or at once on a change of
	// the spec, as in TestPrivilegedIdentityManagement.
	if err := change(t, records, func(p *st.StorageAccountsBlobServicesContainersImmutabilityPolicy) {
		p.Spec.ImmutabilityPeriodSinceCreationInDays = 31
	}); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "the detached object gone", gone(records))
	if d, s := days(recordsID); d != 30 || s != "Locked" {
		t.Fatalf("the locked policy after detaching: %d days, %q", d, s)
	}
}
