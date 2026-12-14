// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package manager

import (
	"context"
	"strings"
	"testing"

	"github.com/benbjohnson/clock"
	"github.com/go-logr/logr"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/Azure/azure-service-operator/v2/pkg/outoftree"

	sqlv1 "github.com/highfivelabs/aso-extensions/apis/sql/v1"
)

func TestDisableGlobalCredential(t *testing.T) {
	ctx := context.Background()
	cfg := outoftree.ConfigValues{WorkloadIdentityAuthMode: outoftree.WorkloadIdentityAuthModeStrict}
	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	kube := outoftree.NewKubeClient(fake.NewClientBuilder().WithScheme(scheme).Build())
	global := outoftree.NewDefaultCredential(nil, "operator", "subscription", nil)
	user := &sqlv1.User{ObjectMeta: metav1.ObjectMeta{Namespace: "tenant", Name: "user"}}

	legacy, err := newCredentialProvider(ctx, logr.Discard(), kube, clock.New(), cfg, Options{GlobalCredential: global})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := legacy.GetCredential(ctx, user); err != nil || got != global {
		t.Fatalf("fallback = %v, %v", got, err)
	}

	tenantOnly, err := newCredentialProvider(ctx, logr.Discard(), kube, clock.New(), cfg, Options{
		GlobalCredential:        global,
		DisableGlobalCredential: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := tenantOnly.GetCredential(ctx, user); got != nil || err == nil || !strings.Contains(err.Error(), "global credential not configured") {
		t.Fatalf("tenant without credential got %v, %v", got, err)
	}
}
