// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package e2e

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// The key of Traffic Manager's Real User Measurements, which Azure makes: it
// is written to the Secret that operatorSpec names, and not shown in the
// status.
func TestTrafficManagerUserMetricsKey(t *testing.T) {
	ctx := context.Background()
	ns := namespace(t, "trafficmanagerkey")
	strictCredential(t, ns, clientA)
	trustNamespace(ns)

	obj := &unstructured.Unstructured{Object: map[string]any{"spec": map[string]any{
		"owner":        map[string]any{"armId": "/subscriptions/" + subID},
		"operatorSpec": map[string]any{"secrets": map[string]any{"key": map[string]any{"name": "measurements", "key": "key"}}},
	}}}
	obj.SetGroupVersionKind(schema.GroupVersionKind{Group: "network.azure.hfl.dev", Version: "v20260901", Kind: "TrafficManagerUserMetricsKey"})
	obj.SetNamespace(ns)
	obj.SetName("measurements")
	if err := k8s.Create(ctx, obj); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "the key Ready", readyUnstructured(obj))
	id := "/subscriptions/" + subID + "/providers/Microsoft.Network/trafficManagerUserMetricsKeys/default"
	var made string
	expectResource(t, id, func(r map[string]any) error {
		made, _ = properties(r)["key"].(string)
		return nil
	})
	if got := secretValue(ns, "measurements", "key"); made == "" || got != made {
		t.Fatalf("the Secret holds %d characters, want the %d of Azure's key", len(got), len(made))
	}
	if err := k8s.Get(ctx, client.ObjectKeyFromObject(obj), obj); err != nil {
		t.Fatal(err)
	}
	if raw, err := json.Marshal(obj); err != nil || strings.Contains(string(raw), made) {
		t.Fatalf("the key is in the object (%v)", err)
	}
	if err := k8s.Delete(ctx, obj); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "the key gone", gone(obj))
	if armFake.HasResource(id) {
		t.Fatalf("%s is still in Resource Manager", id)
	}
}
