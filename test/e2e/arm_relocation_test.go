// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package e2e

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	asoasg "github.com/Azure/azure-service-operator/v2/api/network/v1api20240101/storage"
	"github.com/Azure/azure-service-operator/v2/pkg/genruntime"
	"github.com/Azure/azure-service-operator/v2/pkg/genruntime/conditions"
	"github.com/Azure/azure-service-operator/v2/pkg/outoftree"

	network "github.com/highfivelabs/aso-extensions/apis/arm/network/v20260301"
	"github.com/highfivelabs/aso-extensions/pkg/policy"
)

// writes counts the fake's mutating requests (PUT, PATCH, DELETE, POST) to
// the resource id.
func writes(id string) int {
	return requests("PUT", id) + requests("PATCH", id) + requests("DELETE", id) + requests("POST", id)
}

// allRequests counts every request the fake answered for the resource id.
func allRequests(id string) int {
	return writes(id) + requests("GET", id) + requests("HEAD", id)
}

// readyReason is nil when obj's Ready condition, for its current
// generation, has the status and reason, and its message contains text.
func readyReason(obj conditioned, status metav1.ConditionStatus, reason, text string) func() error {
	return func() error {
		if err := k8s.Get(context.Background(), client.ObjectKeyFromObject(obj), obj); err != nil {
			return err
		}
		for _, c := range obj.GetConditions() {
			if c.Type != conditions.ConditionTypeReady {
				continue
			}
			if c.Status == status && c.Reason == reason && c.ObservedGeneration == obj.GetGeneration() && strings.Contains(c.Message, text) {
				return nil
			}
			return fmt.Errorf("Ready=%s reason=%s generation %d of %d: %s", c.Status, c.Reason, c.ObservedGeneration, obj.GetGeneration(), c.Message)
		}
		return fmt.Errorf("no Ready condition yet")
	}
}

// readAgain waits until the fake has answered another GET of id, then
// lets the reconcile finish.
func readAgain(t *testing.T, what, id string, before int) {
	t.Helper()
	eventually(t, timeout, what, func() error {
		if requests("GET", id) <= before {
			return fmt.Errorf("not read again yet")
		}
		return nil
	})
	time.Sleep(2 * time.Second)
}

func annotate[T client.Object](t *testing.T, obj T, key, value string) {
	t.Helper()
	if err := change(t, obj, func(o T) {
		a := o.GetAnnotations()
		if a == nil {
			a = map[string]string{}
		}
		if value == "" {
			delete(a, key)
		} else {
			a[key] = value
		}
		o.SetAnnotations(a)
	}); err != nil {
		t.Fatalf("annotating %s=%q: %v", key, value, err)
	}
}

// A generated kind moved from one object to another with no write to Azure
// (HFL-1036, docs/plan.md "Moving a resource between clusters"): a
// reconcile with nothing to change sends no PUT (a field dropped from the
// spec is still sent); krm.hfl.dev/reconcile-policy
// pause sends nothing at all; a paused object released with
// krm.hfl.dev/deletion-policy abandon sends no DELETE; observe reads the
// resource, reports each field the spec sets that Azure holds differently
// (Ready False, Drifted) and writes nothing, and is Ready at zero
// difference; managing it then writes nothing. An unknown value sends
// nothing and holds the deletion; observing a resource that is not there
// creates nothing.
func TestRelocationWritesNothing(t *testing.T) {
	ctx := context.Background()
	ns := namespace(t, "relocate")
	strictCredential(t, ns, clientA)
	trustNamespace(ns)
	rgID := "/subscriptions/" + subID + "/resourceGroups/" + ns + "-rg"
	asgID := rgID + "/providers/Microsoft.Network/applicationSecurityGroups/web"
	armFake.AddResource(rgID)
	armFake.AddResource(asgID)
	resourceGroup(t, ns, "rg", ns+"-rg")
	asg := &asoasg.ApplicationSecurityGroup{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "web",
		Annotations: map[string]string{genruntime.ResourceIDAnnotation: asgID}}}
	asg.Spec.AzureName = "web"
	asg.Spec.Location = ptr("westus")
	asg.Spec.Owner = &genruntime.KnownResourceReference{Name: "rg"}
	if err := k8s.Create(ctx, asg); err != nil {
		t.Fatal(err)
	}
	asg.Status.Conditions = []conditions.Condition{asoReady(asg.Generation)}
	if err := k8s.Status().Update(ctx, asg); err != nil {
		t.Fatal(err)
	}
	id := asgID + "/addressPrefixSets/partners"
	prefixSet := func(name string, prefixes ...string) *network.ApplicationSecurityGroupsAddressPrefixSet {
		return &network.ApplicationSecurityGroupsAddressPrefixSet{
			ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: name},
			Spec: network.ApplicationSecurityGroupsAddressPrefixSet_Spec{
				AzureName:  "partners",
				Owner:      &genruntime.KnownResourceReference{Name: "web"},
				Properties: &network.AddressPrefixSetPropertiesFormat{AddressPrefixes: prefixes},
			},
		}
	}
	livePrefixes := func() string {
		r, ok := armFake.Resource(id)
		if !ok {
			return "<none>"
		}
		return fmt.Sprint(properties(r)["addressPrefixes"])
	}

	// Managed: made with one PUT.
	src := prefixSet("source", "203.0.113.0/24")
	if err := k8s.Create(ctx, src); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "source Ready", ready(src))
	if n := requests("PUT", id); n != 1 {
		t.Fatalf("%d PUTs to make the prefix set, want 1", n)
	}

	// A reconcile with nothing to change (operatorSpec, which is not sent:
	// a new generation, the same body) reads the resource and writes
	// nothing.
	gets := requests("GET", id)
	if err := change(t, src, func(o *network.ApplicationSecurityGroupsAddressPrefixSet) {
		o.Spec.OperatorSpec = &network.ApplicationSecurityGroupsAddressPrefixSetOperatorSpec{}
	}); err != nil {
		t.Fatal(err)
	}
	readAgain(t, "the unchanged spec read back", id, gets)
	eventually(t, timeout, "source Ready after the unchanged reconcile", ready(src))
	if n := writes(id); n != 1 {
		t.Fatalf("%d writes after a reconcile with nothing to change, want 1 (the first PUT): %v", n, armFake.Requests())
	}

	// manage, set explicitly, reconciles (the annotation is watched) and
	// writes nothing either.
	gets = requests("GET", id)
	annotate(t, src, policy.ReconcilePolicyAnnotation, "manage")
	readAgain(t, "the explicit manage read back", id, gets)
	if n := writes(id); n != 1 {
		t.Fatalf("%d writes after reconcile-policy manage, want 1", n)
	}

	// A field dropped from the spec is sent too, though Azure still holds
	// everything the new body sets: the body differs from the last one
	// applied. (Azure refuses a set with no prefixes; the failed body is
	// not recorded as applied.)
	applied := src.Annotations[outoftree.AppliedHashAnnotation]
	if applied == "" {
		t.Fatalf("no %s after the first PUT: %v", outoftree.AppliedHashAnnotation, src.Annotations)
	}
	if err := change(t, src, func(o *network.ApplicationSecurityGroupsAddressPrefixSet) {
		o.Spec.Properties = nil
	}); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "the dropped field sent and refused", notReadyWith(src, "at least one address prefix"))
	if n := requests("PUT", id); n != 2 {
		t.Fatalf("%d PUTs after a field was dropped, want 2", n)
	}
	if got := src.Annotations[outoftree.AppliedHashAnnotation]; got != outoftree.NotApplied {
		t.Fatalf("%s is %q after a refused PUT, want %q", outoftree.AppliedHashAnnotation, got, outoftree.NotApplied)
	}

	// A change of spec is written.
	if err := change(t, src, func(o *network.ApplicationSecurityGroupsAddressPrefixSet) {
		o.Spec.Properties = &network.AddressPrefixSetPropertiesFormat{AddressPrefixes: []string{"203.0.113.0/24", "2001:db8::/32"}}
	}); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "the change written", func() error {
		if got := livePrefixes(); got != "[203.0.113.0/24 2001:db8::/32]" {
			return fmt.Errorf("addressPrefixes %s", got)
		}
		return nil
	})
	eventually(t, timeout, "source Ready after the change", ready(src))
	if n := requests("PUT", id); n != 3 {
		t.Fatalf("%d PUTs after a change of spec, want 3", n)
	}
	if got := src.Annotations[outoftree.AppliedHashAnnotation]; got == "" || got == applied {
		t.Fatalf("%s is %q after a new body was applied, want a new hash", outoftree.AppliedHashAnnotation, got)
	}

	// Fence: paused, the source sends nothing, not even a read, whatever
	// its spec says.
	annotate(t, src, policy.ReconcilePolicyAnnotation, "pause")
	eventually(t, timeout, "source paused", readyReason(src, metav1.ConditionFalse, policy.ReasonPaused, ""))
	before := allRequests(id)
	if err := change(t, src, func(o *network.ApplicationSecurityGroupsAddressPrefixSet) {
		o.Spec.Properties.AddressPrefixes = []string{"198.51.100.0/24"}
	}); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "the paused change seen", readyReason(src, metav1.ConditionFalse, policy.ReasonPaused, ""))
	time.Sleep(2 * time.Second)
	if n := allRequests(id); n != before {
		t.Fatalf("a paused object sent %d requests: %v", n-before, armFake.Requests())
	}

	// Release: abandoned, deleting the object sends no DELETE.
	annotate(t, src, policy.DeletionPolicyAnnotation, "abandon")
	if err := k8s.Delete(ctx, src); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "source released", gone(src))
	if n := allRequests(id); n != before {
		t.Fatalf("releasing the object sent %d requests: %v", n-before, armFake.Requests())
	}
	if got := livePrefixes(); got != "[203.0.113.0/24 2001:db8::/32]" {
		t.Fatalf("after the release the prefix set holds %s", got)
	}

	// Adopt, observed first, with a spec that differs from Azure: Ready
	// False, Drifted, naming the field; nothing written.
	dst := prefixSet("destination", "203.0.113.0/24")
	dst.Annotations = map[string]string{policy.ReconcilePolicyAnnotation: "observe"}
	if err := k8s.Create(ctx, dst); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "drift reported", readyReason(dst, metav1.ConditionFalse, policy.ReasonDrifted, "properties.addressPrefixes"))
	if n := writes(id); n != 3 {
		t.Fatalf("%d writes after an observed adoption, want 3 (the source's): %v", n, armFake.Requests())
	}

	// The spec as Azure holds it: Ready, still nothing written.
	if err := change(t, dst, func(o *network.ApplicationSecurityGroupsAddressPrefixSet) {
		o.Spec.Properties.AddressPrefixes = []string{"203.0.113.0/24", "2001:db8::/32"}
	}); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "observed at zero difference", ready(dst))
	if dst.Status.Properties == nil || fmt.Sprint(dst.Status.Properties.AddressPrefixes) != "[203.0.113.0/24 2001:db8::/32]" {
		t.Fatalf("observed status %+v, want Azure's prefixes", dst.Status.Properties)
	}
	if n := writes(id); n != 3 {
		t.Fatalf("%d writes while observed, want 3", n)
	}

	// Managed: the first reconcile and the ones after it write nothing.
	gets = requests("GET", id)
	annotate(t, dst, policy.ReconcilePolicyAnnotation, "")
	readAgain(t, "the managed adoption read back", id, gets)
	eventually(t, timeout, "destination Ready, managed", ready(dst))
	if n := writes(id); n != 3 {
		t.Fatalf("%d writes once managed at zero difference, want 3: %v", n, armFake.Requests())
	}

	// An unknown value sends nothing and holds the deletion until fixed.
	annotate(t, dst, policy.ReconcilePolicyAnnotation, "Observe")
	eventually(t, timeout, "the unknown value refused", readyReason(dst, metav1.ConditionFalse, policy.ReasonInvalidAnnotation, `"Observe"`))
	before = allRequests(id)
	if err := k8s.Delete(ctx, dst); err != nil {
		t.Fatal(err)
	}
	time.Sleep(3 * time.Second)
	if err := gone(dst)(); err == nil {
		t.Fatal("an object with an unknown reconcile-policy was deleted; its deletion must wait")
	}
	if n := allRequests(id); n != before {
		t.Fatalf("an object with an unknown value sent %d requests: %v", n-before, armFake.Requests())
	}
	// Paused (or observed), deleting releases it: nothing is sent.
	annotate(t, dst, policy.ReconcilePolicyAnnotation, "pause")
	eventually(t, timeout, "destination released", gone(dst))
	if n := allRequests(id); n != before {
		t.Fatalf("releasing a paused object sent %d requests: %v", n-before, armFake.Requests())
	}
	if !armFake.HasResource(id) {
		t.Fatal("the prefix set was deleted")
	}

	// Observing what is not there creates nothing.
	ghost := prefixSet("ghost", "192.0.2.0/24")
	ghost.Spec.AzureName = "ghost"
	ghost.Annotations = map[string]string{policy.ReconcilePolicyAnnotation: "observe"}
	if err := k8s.Create(ctx, ghost); err != nil {
		t.Fatal(err)
	}
	ghostID := asgID + "/addressPrefixSets/ghost"
	eventually(t, timeout, "the missing resource reported", readyReason(ghost, metav1.ConditionFalse, conditions.ReasonAzureResourceNotFound.Name, ""))
	if n := writes(ghostID); n != 0 || armFake.HasResource(ghostID) {
		t.Fatalf("observing a missing resource sent %d writes", n)
	}
}
