// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package e2e

import (
	"context"
	"fmt"
	"testing"

	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/Azure/azure-service-operator/v2/pkg/genruntime"

	costmanagement "github.com/highfivelabs/aso-extensions/apis/arm/costmanagement/v20260601"
)

// A cost view of a resource group, with a filter whose parts are free-form
// JSON, and a change to it: the fake, as Azure says it does, refuses a PUT on
// a view that exists without its latest eTag (etag_extensions.go adds it).
func TestCostView(t *testing.T) {
	ctx := context.Background()
	ns := namespace(t, "costview")
	strictCredential(t, ns, clientA)
	trustNamespace(ns)
	rgID := "/subscriptions/" + subID + "/resourceGroups/" + ns + "-rg"
	armFake.AddResource(rgID)
	resourceGroup(t, ns, "rg", ns+"-rg")

	view := &costmanagement.View{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "by-service"},
		Spec: costmanagement.View_Spec{
			Owner:       &genruntime.ArbitraryOwnerReference{Group: "resources.azure.com", Kind: "ResourceGroup", Name: "rg"},
			DisplayName: ptr("By service"),
			Query: &costmanagement.ReportConfigDefinition{
				Type: ptr(costmanagement.ReportType_Usage), Timeframe: ptr(costmanagement.ReportTimeframeType_MonthToDate),
				DataSet: &costmanagement.ReportConfigDataset{Filter: &costmanagement.ReportConfigFilter{And: &apiextensionsv1.JSON{Raw: []byte(
					`[{"tags":{"name":"env","operator":"In","values":["prod"]}},` +
						`{"or":[{"dimensions":{"name":"ServiceName","operator":"In","values":["Storage"]}},{"dimensions":{"name":"ServiceName","operator":"In","values":["Bandwidth"]}}]}]`)}}},
			},
		},
	}
	if err := k8s.Create(ctx, view); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "View Ready", ready(view))
	id := rgID + "/providers/Microsoft.CostManagement/views/by-service"
	expectResource(t, id, func(r map[string]any) error {
		query, _ := properties(r)["query"].(map[string]any)
		dataSet, _ := query["dataSet"].(map[string]any)
		filter, _ := dataSet["filter"].(map[string]any)
		and, _ := filter["and"].([]any)
		if len(and) != 2 {
			return fmt.Errorf("filter: %v", filter)
		}
		if _, set := filter["or"]; set {
			return fmt.Errorf("an unset \"or\" was sent: %v", filter)
		}
		if or, _ := and[1].(map[string]any)["or"].([]any); len(or) != 2 {
			return fmt.Errorf("the nested filter: %v", and[1])
		}
		return nil
	})

	for _, name := range []string{"Spend by service", "Month by service"} {
		if err := change(t, view, func(v *costmanagement.View) { v.Spec.DisplayName = ptr(name) }); err != nil {
			t.Fatal(err)
		}
		expectResource(t, id, func(r map[string]any) error {
			if properties(r)["displayName"] != name {
				return fmt.Errorf("displayName %v, want %q", properties(r)["displayName"], name)
			}
			return nil
		})
		eventually(t, timeout, "View Ready after the change", ready(view))
	}
	if view.Spec.ETag != nil {
		t.Fatalf("the eTag was written to the spec: %v", *view.Spec.ETag)
	}

	if err := k8s.Delete(ctx, view); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "View gone", gone(view))
	if armFake.HasResource(id) {
		t.Fatalf("%s is still in Resource Manager", id)
	}
}
