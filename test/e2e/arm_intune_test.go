// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package e2e

import (
	"context"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/Azure/azure-service-operator/v2/pkg/genruntime"

	intune "github.com/highfivelabs/aso-extensions/apis/arm/intune/v20150114preview"
)

// An Intune app protection policy, which belongs to the tenant, and an app it
// protects, owned by the policy's object: the app's ARM ID is under the
// policy's, with no subscription in it, and Azure returns it only in the
// policy's list of apps.
func TestIntunePolicyApp(t *testing.T) {
	ctx := context.Background()
	ns := namespace(t, "intune")
	strictCredential(t, ns, clientA)
	trustNamespace(ns)
	const host = "fef.msua01.manage.microsoft.com"

	policy := &intune.IosPolicy{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "mail"},
		Spec: intune.IosPolicy_Spec{
			OperatorSpec: &intune.IosPolicyOperatorSpec{HostName: ptr(host)},
			FriendlyName: ptr("Mail"),
		},
	}
	app := &intune.IosPoliciesApp{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "outlook"},
		Spec: intune.IosPoliciesApp_Spec{
			Owner:        &genruntime.KnownResourceReference{Name: "mail"},
			OperatorSpec: &intune.IosPoliciesAppOperatorSpec{HostName: ptr(host)},
			Properties:   &intune.MAMPolicyAppOrGroupIdProperties{Url: ptr("https://" + host + "/providers/Microsoft.Intune/locations/" + host + "/apps/outlook")},
		},
	}
	objs := []conditioned{policy, app}
	for _, o := range objs {
		if err := k8s.Create(ctx, o); err != nil {
			t.Fatal(err)
		}
	}
	for _, o := range objs {
		eventually(t, timeout, o.GetName()+" Ready", ready(o))
	}
	policyID := "/providers/Microsoft.Intune/locations/" + host + "/iosPolicies/mail"
	for _, id := range []string{policyID, policyID + "/apps/outlook"} {
		if !armFake.HasResource(id) {
			t.Fatalf("%s is not in Azure", id)
		}
	}

	for _, o := range []conditioned{app, policy} {
		if err := k8s.Delete(ctx, o); err != nil {
			t.Fatal(err)
		}
		eventually(t, timeout, o.GetName()+" gone", gone(o))
	}
	if armFake.HasResource(policyID) {
		t.Fatalf("%s is still in Azure", policyID)
	}
}
