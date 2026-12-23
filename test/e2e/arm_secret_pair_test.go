// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package e2e

import (
	"context"
	"fmt"
	"testing"

	"github.com/Azure/azure-service-operator/v2/pkg/genruntime"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	solutions "github.com/highfivelabs/aso-extensions/apis/arm/solutions/v20210701"
)

// A value that may be given as text or from a Secret (packageFileUri and
// packageFileUriFromSecret): the Secret's value reaches Azure, and a change of
// the Secret alone sends the new one (patch 0067).
func TestOptionalSecretPairRotation(t *testing.T) {
	ctx := context.Background()
	ns := namespace(t, "secret-pair")
	strictCredential(t, ns, clientA)
	trustNamespace(ns)
	rgID := "/subscriptions/" + subID + "/resourceGroups/" + ns + "-rg"
	armFake.AddResource(rgID)
	resourceGroup(t, ns, "rg", ns+"-rg")
	secret(t, ns, "package", map[string]string{"url": "https://example.blob.core.windows.net/p/app.zip?sig=one"})

	def := &solutions.ApplicationDefinition{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "definition"},
		Spec: solutions.ApplicationDefinition_Spec{
			Owner: &genruntime.KnownResourceReference{Name: "rg"}, Location: ptr("westus"),
			LockLevel:                ptr(solutions.ApplicationLockLevel("ReadOnly")),
			PackageFileUriFromSecret: &genruntime.SecretReference{Name: "package", Key: "url"},
		},
	}
	if err := k8s.Create(ctx, def); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "definition Ready", ready(def))
	sent := func(want string) {
		t.Helper()
		expectResource(t, rgID+"/providers/Microsoft.Solutions/applicationDefinitions/definition", func(r map[string]any) error {
			if got := properties(r)["packageFileUri"]; got != want {
				return fmt.Errorf("packageFileUri %v, want %s", got, want)
			}
			return nil
		})
	}
	sent("https://example.blob.core.windows.net/p/app.zip?sig=one")

	var s corev1.Secret
	if err := k8s.Get(ctx, client.ObjectKey{Namespace: ns, Name: "package"}, &s); err != nil {
		t.Fatal(err)
	}
	s.Data["url"] = []byte("https://example.blob.core.windows.net/p/app.zip?sig=two")
	if err := k8s.Update(ctx, &s); err != nil {
		t.Fatal(err)
	}
	sent("https://example.blob.core.windows.net/p/app.zip?sig=two")
}
