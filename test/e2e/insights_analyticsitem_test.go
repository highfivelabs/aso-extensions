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

	"github.com/Azure/azure-service-operator/v2/pkg/genruntime"

	ai "github.com/highfivelabs/aso-extensions/apis/insights/v20150501"
)

// Application Insights Analytics items of docs/plan.md f96, written by hand,
// on ASO's Component stand-in: a shared query, a function and a user's own
// query are saved with the Ids Azure assigns (kept in the resource-id
// annotation); a change is saved on the same Id; an item already in the
// component under the same name is adopted, not duplicated; the CEL rules
// refuse a function without an alias and a change of scope; deleting the
// objects deletes the items.
func TestAnalyticsItems(t *testing.T) {
	ctx := context.Background()
	ns := namespace(t, "ai-items")
	strictCredential(t, ns, clientA)
	trustNamespace(ns)
	rgID := "/subscriptions/" + subID + "/resourceGroups/" + ns + "-rg"
	componentID := rgID + "/providers/Microsoft.Insights/components/" + ns + "-ai"
	armFake.AddResource(rgID)
	armFake.AddResource(componentID)
	resourceGroup(t, ns, "rg", ns+"-rg")
	appInsightsComponent(t, ns, "ai", "rg", ns+"-rg", ns+"-ai")
	item := func(name string, spec ai.ComponentsAnalyticsItem_Spec) *ai.ComponentsAnalyticsItem {
		spec.Owner = &genruntime.KnownResourceReference{Name: "ai"}
		return &ai.ComponentsAnalyticsItem{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: name}, Spec: spec}
	}

	// The CEL rules.
	if err := k8s.Create(ctx, item("no-alias", ai.ComponentsAnalyticsItem_Spec{Type: "function", Content: "requests"})); err == nil || !strings.Contains(err.Error(), "functionAlias is required") {
		t.Fatalf("a function without an alias: %v", err)
	}
	if err := k8s.Create(ctx, item("query-alias", ai.ComponentsAnalyticsItem_Spec{Type: "query", FunctionAlias: "x"})); err == nil {
		t.Fatal("a query with a function alias was accepted")
	}

	errorsQuery := item("errors", ai.ComponentsAnalyticsItem_Spec{AzureName: "Errors in the last day", Type: "query", Content: "exceptions | where timestamp > ago(1d)"})
	function := item("by-service", ai.ComponentsAnalyticsItem_Spec{Type: "function", Content: "requests | summarize count() by cloud_RoleName", FunctionAlias: "requestsByService"})
	mine := item("mine", ai.ComponentsAnalyticsItem_Spec{Scope: "user", Type: "query", Content: "traces | take 10"})
	for _, o := range []*ai.ComponentsAnalyticsItem{errorsQuery, function, mine} {
		if err := k8s.Create(ctx, o); err != nil {
			t.Fatal(err)
		}
	}
	for _, o := range []*ai.ComponentsAnalyticsItem{errorsQuery, function, mine} {
		eventually(t, timeout, o.Name+" Ready", ready(o))
	}

	shared := armFake.AnalyticsItems(componentID)
	find := func(name string) (string, map[string]any) {
		for id, it := range armFake.AnalyticsItems(componentID) {
			if it["Name"] == name {
				return id, it
			}
		}
		return "", nil
	}
	errorsID, saved := find("Errors in the last day")
	if errorsID == "" || saved["Scope"] != "shared" || saved["Type"] != "query" {
		t.Fatalf("the shared query: %v (all: %v)", saved, shared)
	}
	if _, fn := find("by-service"); fn == nil || fn["Properties"].(map[string]any)["functionAlias"] != "requestsByService" {
		t.Fatalf("the function: %v", fn)
	}
	if _, my := find("mine"); my == nil || my["Scope"] != "user" {
		t.Fatalf("the user's query: %v", my)
	}
	eventually(t, timeout, "the Id recorded", func() error {
		if err := k8s.Get(ctx, client.ObjectKeyFromObject(errorsQuery), errorsQuery); err != nil {
			return err
		}
		want := componentID + "/analyticsItems/" + errorsID
		if got := errorsQuery.GetAnnotations()[genruntime.ResourceIDAnnotation]; got != want || errorsQuery.Status.Id != errorsID {
			return fmt.Errorf("resource-id %q, status.id %q; want %q", got, errorsQuery.Status.Id, want)
		}
		return nil
	})
	eventually(t, timeout, "the user item's path and credential", func() error {
		if err := k8s.Get(ctx, client.ObjectKeyFromObject(mine), mine); err != nil {
			return err
		}
		if id := mine.GetAnnotations()[genruntime.ResourceIDAnnotation]; !strings.Contains(id, "/myanalyticsItems/") || mine.Status.CredentialFrom == "" {
			return fmt.Errorf("resource-id %q, credentialFrom %q", id, mine.Status.CredentialFrom)
		}
		return nil
	})

	// A change is saved on the same Id.
	if err := change(t, errorsQuery, func(o *ai.ComponentsAnalyticsItem) { o.Spec.Content = "exceptions | where timestamp > ago(2d)" }); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "the change saved", func() error {
		it := armFake.AnalyticsItems(componentID)[errorsID]
		if it == nil || it["Content"] != "exceptions | where timestamp > ago(2d)" {
			return fmt.Errorf("item: %v", it)
		}
		return nil
	})
	// The scope cannot change.
	if err := change(t, errorsQuery, func(o *ai.ComponentsAnalyticsItem) { o.Spec.Scope = "user" }); err == nil || !strings.Contains(err.Error(), "scope is immutable") {
		t.Fatalf("a change of scope: %v", err)
	}

	// An item of the same name already in the component is adopted.
	before := len(armFake.AnalyticsItems(componentID))
	adopted := item("errors-again", ai.ComponentsAnalyticsItem_Spec{AzureName: "Errors in the last day", Type: "query", Content: "exceptions | take 5"})
	if err := k8s.Create(ctx, adopted); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "the adopting item Ready", ready(adopted))
	if n := len(armFake.AnalyticsItems(componentID)); n != before {
		t.Fatalf("%d items after adopting, want %d", n, before)
	}
	if it := armFake.AnalyticsItems(componentID)[errorsID]; it["Content"] != "exceptions | take 5" {
		t.Fatalf("the adopted item: %v", it)
	}
	if err := k8s.Delete(ctx, adopted); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "the adopting object gone", gone(adopted))

	// Deleted: the items go.
	for _, o := range []*ai.ComponentsAnalyticsItem{errorsQuery, function, mine} {
		if err := k8s.Delete(ctx, o); err != nil {
			t.Fatal(err)
		}
	}
	for _, o := range []*ai.ComponentsAnalyticsItem{errorsQuery, function, mine} {
		eventually(t, timeout, o.Name+" gone", gone(o))
	}
	if left := armFake.AnalyticsItems(componentID); len(left) != 0 {
		t.Fatalf("items left after the objects were deleted: %v", left)
	}
}
