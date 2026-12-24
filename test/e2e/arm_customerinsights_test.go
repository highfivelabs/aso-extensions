// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package e2e

import (
	"context"
	"fmt"
	"reflect"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/Azure/azure-service-operator/v2/pkg/genruntime"

	insights "github.com/highfivelabs/aso-extensions/apis/arm/customerinsights/v20170426"
)

// A connector's settings reach Azure as objects, though a Secret holds text,
// and a view is read and deleted as its user's (docs/plan.md f167).
func TestCustomerInsightsConnectorAndView(t *testing.T) {
	ctx := context.Background()
	ns := namespace(t, "customer-insights")
	strictCredential(t, ns, clientA)
	trustNamespace(ns)
	hub := "/subscriptions/" + subID + "/resourceGroups/" + ns + "-rg/providers/Microsoft.CustomerInsights/hubs/hub"
	armFake.AddResource("/subscriptions/" + subID + "/resourceGroups/" + ns + "-rg")
	armFake.AddResource(hub)
	secret(t, ns, "settings", map[string]string{
		"connectionKeyVaultUrl": `{"organizationId":"one","organizationUrl":"https://one.example.com/"}`,
		"note":                  "text",
	})

	connector := &insights.HubsConnector{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "connector"},
		Spec: insights.HubsConnector_Spec{
			Owner:               &genruntime.KnownResourceReference{ARMID: hub},
			ConnectorType:       ptr(insights.ConnectorType_AzureBlob),
			ConnectorProperties: &genruntime.SecretMapReference{Name: "settings"},
		},
	}
	view := &insights.HubsView{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "view"},
		Spec: insights.HubsView_Spec{
			Owner:  &genruntime.KnownResourceReference{ARMID: hub},
			UserId: ptr("someone"), Definition: ptr("{}"),
		},
	}
	for _, obj := range []genruntime.ARMMetaObject{connector, view} {
		if err := k8s.Create(ctx, obj); err != nil {
			t.Fatal(err)
		}
		eventually(t, timeout, obj.GetName()+" Ready", ready(obj))
	}
	expectResource(t, hub+"/connectors/connector", func(r map[string]any) error {
		want := map[string]any{
			"connectionKeyVaultUrl": map[string]any{"organizationId": "one", "organizationUrl": "https://one.example.com/"},
			"note":                  "text",
		}
		if got := properties(r)["connectorProperties"]; !reflect.DeepEqual(got, want) {
			return fmt.Errorf("connectorProperties %v, want %v", got, want)
		}
		return nil
	})

	if err := k8s.Delete(ctx, view); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "view deleted in Azure", func() error {
		if armFake.HasResource(hub + "/views/view") {
			return fmt.Errorf("the view is still there")
		}
		return nil
	})
}
