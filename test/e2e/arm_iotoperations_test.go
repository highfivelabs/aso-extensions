// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package e2e

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// What the API asks for that its specification describes only in part: a
// broker's persistence of all or no messages (values with no definition of
// their own), the empty settings of anonymous authentication, and headers for
// a custom authentication server, which come from a Secret and are not shown in
// the status.
func TestIoTOperationsValuesAndHeaders(t *testing.T) {
	ctx := context.Background()
	ns := namespace(t, "iotoperations")
	strictCredential(t, ns, clientA)
	trustNamespace(ns)
	rgID := "/subscriptions/" + subID + "/resourceGroups/" + ns + "-rg"
	armFake.AddResource(rgID)
	resourceGroup(t, ns, "rg", ns+"-rg")
	instance := rgID + "/providers/Microsoft.IoTOperations/instances/line"
	armFake.AddResource(instance)
	armFake.AddResource(instance + "/brokers/default")
	const token = "Bearer conformance-header-token"
	if err := k8s.Create(ctx, &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "auth-headers"},
		StringData: map[string]string{"Authorization": token},
	}); err != nil {
		t.Fatal(err)
	}

	location := map[string]any{
		"nameReference": map[string]any{"armId": rgID + "/providers/Microsoft.ExtendedLocation/customLocations/plant"},
		"type":          "CustomLocation",
	}
	for _, c := range []struct {
		kind, name, owner, id string
		properties            map[string]any
		sent                  map[string]any
	}{
		{
			"InstancesBroker", "persistent", instance, instance + "/brokers/persistent",
			map[string]any{"persistence": map[string]any{
				"maxSize":         "10Gi",
				"retain":          map[string]any{"all": map[string]any{"mode": "All"}},
				"stateStore":      map[string]any{"none": map[string]any{"mode": "None"}},
				"subscriberQueue": map[string]any{"all": map[string]any{"mode": "All"}},
			}},
			map[string]any{"persistence": map[string]any{
				"maxSize":         "10Gi",
				"retain":          map[string]any{"mode": "All"},
				"stateStore":      map[string]any{"mode": "None"},
				"subscriberQueue": map[string]any{"mode": "All"},
			}},
		},
		{
			"InstancesRegistryEndpoint", "public", instance, instance + "/registryEndpoints/public",
			map[string]any{
				"host":           "registry.conformance.example",
				"authentication": map[string]any{"anonymous": map[string]any{"method": "Anonymous"}},
			},
			map[string]any{"authentication": map[string]any{"method": "Anonymous", "anonymousSettings": map[string]any{}}},
		},
		{
			"InstancesDataflowEndpoint", "telemetry", instance, instance + "/dataflowEndpoints/telemetry",
			map[string]any{
				"endpointType": "OpenTelemetry",
				"openTelemetrySettings": map[string]any{
					"host":           "collector.conformance.example:4317",
					"authentication": map[string]any{"anonymous": map[string]any{"method": "Anonymous"}},
				},
			},
			map[string]any{"openTelemetrySettings": map[string]any{
				"host":           "collector.conformance.example:4317",
				"authentication": map[string]any{"method": "Anonymous", "anonymousSettings": map[string]any{}},
			}},
		},
		{
			"InstancesBrokersAuthentication", "custom", instance + "/brokers/default", instance + "/brokers/default/authentications/custom",
			map[string]any{"authenticationMethods": []any{map[string]any{
				"method": "Custom",
				"customSettings": map[string]any{
					"endpoint":          "https://auth.conformance.example",
					"headersFromSecret": map[string]any{"name": "auth-headers"},
				},
			}}},
			map[string]any{"authenticationMethods": []any{map[string]any{
				"method": "Custom",
				"customSettings": map[string]any{
					"endpoint": "https://auth.conformance.example",
					"headers":  map[string]any{"Authorization": token},
				},
			}}},
		},
	} {
		t.Run(c.kind, func(t *testing.T) {
			obj := &unstructured.Unstructured{Object: map[string]any{"spec": map[string]any{
				"owner":            map[string]any{"armId": c.owner},
				"extendedLocation": location,
				"properties":       c.properties,
			}}}
			obj.SetGroupVersionKind(schema.GroupVersionKind{Group: "iotoperations.azure.hfl.dev", Version: "v20261001", Kind: c.kind})
			obj.SetNamespace(ns)
			obj.SetName(c.name)
			if err := k8s.Create(ctx, obj); err != nil {
				t.Fatal(err)
			}
			eventually(t, timeout, c.name+" Ready", readyUnstructured(obj))
			expectResource(t, c.id, func(r map[string]any) error {
				got := properties(r)
				for k, want := range c.sent {
					if !reflect.DeepEqual(got[k], want) {
						return fmt.Errorf("%s is %v, want %v", k, got[k], want)
					}
				}
				return nil
			})
			if err := k8s.Get(ctx, client.ObjectKeyFromObject(obj), obj); err != nil {
				t.Fatal(err)
			}
			if raw, err := json.Marshal(obj); err != nil || strings.Contains(string(raw), token) {
				t.Fatalf("the header is in %s (%v)", c.name, err)
			}
			if err := k8s.Delete(ctx, obj); err != nil {
				t.Fatal(err)
			}
			eventually(t, timeout, c.name+" gone", gone(obj))
			if armFake.HasResource(c.id) {
				t.Fatalf("%s is still in Resource Manager", c.id)
			}
		})
	}
}
