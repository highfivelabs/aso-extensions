// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package e2e

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// Kinds whose ARM ID has a segment that is no resource
// (generator/fixed-segments.txt): the segment's name is fixed (an IoT hub's
// events endpoint), a property of the resource (an app's Relay namespace) or a
// property of operatorSpec (a labelled column, a trust group's region). Each is
// at the right ID, and one that is part of operatorSpec is required and fixed.
func TestKindsWithNamesInTheirPath(t *testing.T) {
	ctx := context.Background()
	ns := namespace(t, "pathnames")
	strictCredential(t, ns, clientA)
	trustNamespace(ns)
	rgID := "/subscriptions/" + subID + "/resourceGroups/" + ns + "-rg"
	armFake.AddResource(rgID)
	hub := rgID + "/providers/Microsoft.Devices/IotHubs/plant"
	app := rgID + "/providers/Microsoft.Web/sites/shop"
	database := rgID + "/providers/Microsoft.Sql/servers/main/databases/shop"
	for _, id := range []string{hub, app, strings.TrimSuffix(database, "/databases/shop"), database} {
		armFake.AddResource(id)
	}
	const key = "conformance-relay-key"
	if err := k8s.Create(ctx, &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "relay"},
		StringData: map[string]string{"key": key},
	}); err != nil {
		t.Fatal(err)
	}

	object := func(group, version, kind, name string, spec map[string]any) *unstructured.Unstructured {
		obj := &unstructured.Unstructured{Object: map[string]any{"spec": spec}}
		obj.SetGroupVersionKind(schema.GroupVersionKind{Group: group, Version: version, Kind: kind})
		obj.SetNamespace(ns)
		obj.SetName(name)
		return obj
	}
	column := func() map[string]any {
		return map[string]any{"schemaName": "dbo", "tableName": "customers", "columnName": "email"}
	}
	label := func(names map[string]any) *unstructured.Unstructured {
		spec := map[string]any{"azureName": "current", "owner": map[string]any{"armId": database}, "properties": map[string]any{"labelName": "Confidential"}}
		if names != nil {
			spec["operatorSpec"] = names
		}
		return object("sql.azure.hfl.dev", "v20250101", "ServersDatabasesSensitivityLabel", "email", spec)
	}

	noColumn := column()
	delete(noColumn, "columnName")
	for name, names := range map[string]map[string]any{"no names": nil, "no column": noColumn} {
		refused(t, k8s.Create(ctx, label(names)), "a label with "+name, "part of the ARM ID")
	}

	for _, c := range []struct {
		obj *unstructured.Unstructured
		id  string
	}{
		{
			object("devices.azure.hfl.dev", "v20230630", "IotHubsConsumerGroup", "analytics",
				map[string]any{"owner": map[string]any{"armId": hub}, "properties": map[string]any{"name": "analytics"}}),
			hub + "/eventHubEndpoints/events/ConsumerGroups/analytics",
		},
		{
			object("web.azure.hfl.dev", "v20260715", "SitesHybridConnectionNamespacesRelay", "erp", map[string]any{
				"owner": map[string]any{"armId": app}, "serviceBusNamespace": "relay", "relayName": "erp",
				"hostname": "erp.conformance.example", "port": int64(443), "sendKeyName": "send",
				"sendKeyValue": map[string]any{"name": "relay", "key": "key"},
			}),
			app + "/hybridConnectionNamespaces/relay/relays/erp",
		},
		{label(column()), database + "/schemas/dbo/tables/customers/columns/email/sensitivityLabels/current"},
	} {
		t.Run(c.obj.GetKind(), func(t *testing.T) {
			if err := k8s.Create(ctx, c.obj); err != nil {
				t.Fatal(err)
			}
			eventually(t, timeout, c.obj.GetName()+" Ready", readyUnstructured(c.obj))
			if !armFake.HasResource(c.id) {
				t.Fatalf("%s is not in Resource Manager", c.id)
			}
			if err := k8s.Get(ctx, client.ObjectKeyFromObject(c.obj), c.obj); err != nil {
				t.Fatal(err)
			}
			if raw, err := json.Marshal(c.obj); err != nil || strings.Contains(string(raw), key) {
				t.Fatalf("the relay's key is in %s (%v)", c.obj.GetName(), err)
			}
			if c.obj.GetKind() == "ServersDatabasesSensitivityLabel" {
				err := change(t, c.obj.DeepCopy(), func(moved *unstructured.Unstructured) {
					if err := unstructured.SetNestedField(moved.Object, "phone", "spec", "operatorSpec", "columnName"); err != nil {
						t.Fatal(err)
					}
				})
				refused(t, err, "a label moved to another column", "cannot be changed")
			}
			if err := k8s.Delete(ctx, c.obj); err != nil {
				t.Fatal(err)
			}
			eventually(t, timeout, c.obj.GetName()+" gone", gone(c.obj))
			if armFake.HasResource(c.id) {
				t.Fatalf("%s is still in Resource Manager", c.id)
			}
		})
	}
}
