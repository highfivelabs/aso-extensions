// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package e2e

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/Azure/azure-service-operator/v2/pkg/outoftree"

	"github.com/highfivelabs/aso-extensions/pkg/fakecloud/entra"
)

var templateDeploymentGVK = schema.GroupVersionKind{Group: "resources.azure.hfl.dev", Version: "v20250401", Kind: "TemplateDeployment"}

// A template deployment's guardrails (docs/plan.md f99), on the fake
// Resource Manager, which counts each deployment's runs: a run makes its
// resource and puts its output in status and a ConfigMap; a reconcile with
// no change of spec (as a resync) runs nothing; a change of tag runs it once
// more; the API server refuses Complete, onErrorDeployment and a
// subscription deployment with no location; a template spec version runs by
// reference; a failed run is not run again; deleting the object deletes the
// record and leaves what the run made.
func TestTemplateDeployment(t *testing.T) {
	ctx := context.Background()
	ns := namespace(t, "tdep")
	strictCredential(t, ns, clientA)
	trustNamespace(ns)
	rgName := ns + "-rg"
	rgID := "/subscriptions/" + subID + "/resourceGroups/" + rgName
	resourceGroup(t, ns, "rg", rgName)
	armFake.AddResource(rgID)
	depID := rgID + "/providers/Microsoft.Resources/deployments/"
	identityID := rgID + "/providers/Microsoft.ManagedIdentity/userAssignedIdentities/made-by-template"
	rgOwner := map[string]any{"group": "resources.azure.com", "kind": "ResourceGroup", "name": "rg"}
	template := map[string]any{
		"$schema":        "https://schema.management.azure.com/schemas/2019-04-01/deploymentTemplate.json#",
		"contentVersion": "1.0.0.0",
		"resources": []any{map[string]any{
			"type": "Microsoft.ManagedIdentity/userAssignedIdentities", "apiVersion": "2023-01-31",
			"name": "made-by-template", "location": "westus",
		}},
		"outputs": map[string]any{"greeting": map[string]any{"type": "string", "value": "hello"}},
	}

	// A run at a resource group.
	run := templateDeployment(ns, "run", map[string]any{
		"owner": rgOwner,
		"tags":  map[string]any{"rerun": "1"},
		"properties": map[string]any{
			"mode":     "Incremental",
			"template": template,
		},
		"operatorSpec": map[string]any{"configMapExpressions": []any{map[string]any{
			"name": "outputs", "key": "greeting", "value": "string(self.status.properties.outputs.greeting.value)",
		}}},
	})
	if err := k8s.Create(ctx, run); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "TemplateDeployment Ready", readyUnstructured(run))
	if !armFake.HasResource(identityID) {
		t.Fatalf("the run made no %s", identityID)
	}
	if got := armFake.DeploymentRuns(depID + "run"); got != 1 {
		t.Fatalf("runs after create: %d, want 1", got)
	}
	expectResource(t, depID+"run", func(r map[string]any) error {
		tags, _ := r["tags"].(map[string]any)
		if len(fmt.Sprint(tags["aso-extensions-spec"])) != 32 || tags["rerun"] != "1" {
			return fmt.Errorf("the record's tags: %v, want the spec's hash, and the spec's own", tags)
		}
		return nil
	})
	if v, _, _ := unstructured.NestedString(run.Object, "status", "properties", "outputs", "greeting", "value"); v != "hello" {
		t.Errorf("status.properties.outputs.greeting.value: %q, want hello", v)
	}
	eventually(t, timeout, "the output in a ConfigMap", func() error {
		cm := &corev1.ConfigMap{}
		if err := k8s.Get(ctx, client.ObjectKey{Namespace: ns, Name: "outputs"}, cm); err != nil {
			return err
		}
		if cm.Data["greeting"] != "hello" {
			return fmt.Errorf("ConfigMap data: %v", cm.Data)
		}
		return nil
	})

	// An output the ConfigMap cannot be written from yet (the expression
	// fails: an Error, which ASO does not retry), then can: the next
	// reconcile, postponed, writes it (patch 0063), with no second run. The
	// reconcile is started by a change of the per-resource credential
	// annotation, to a copy of the namespace's credential; ASO's predicate
	// takes any change of it (reconcile-policy would pass through skip,
	// whose watch writes the ConfigMap itself).
	late := templateDeployment(ns, "late", map[string]any{
		"owner":      rgOwner,
		"properties": map[string]any{"mode": "Incremental", "template": map[string]any{"resources": []any{}}},
		"operatorSpec": map[string]any{"configMapExpressions": []any{map[string]any{
			"name": "late-outputs", "key": "late", "value": "string(self.status.properties.outputs.late.value)",
		}}},
	})
	if err := k8s.Create(ctx, late); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "the late output's write failing", notReadyUnstructured(late, "late"))
	if !armFake.SetDeploymentOutput(depID+"late", "late", "now") {
		t.Fatal("no record for the late deployment")
	}
	secret(t, ns, "late-credential", map[string]string{"AZURE_SUBSCRIPTION_ID": subID, "AZURE_TENANT_ID": tenantID, "AZURE_CLIENT_ID": clientA})
	setAnnotation(t, late, "serviceoperator.azure.com/credential-from", "late-credential")
	eventually(t, timeout, "the late output in a ConfigMap", func() error {
		cm := &corev1.ConfigMap{}
		if err := k8s.Get(ctx, client.ObjectKey{Namespace: ns, Name: "late-outputs"}, cm); err != nil {
			return err
		}
		if cm.Data["late"] != "now" {
			return fmt.Errorf("ConfigMap data: %v", cm.Data)
		}
		return nil
	})
	eventually(t, timeout, "late TemplateDeployment Ready", readyUnstructured(late))
	if got := armFake.DeploymentRuns(depID + "late"); got != 1 {
		t.Fatalf("runs of the late deployment: %d, want 1 (writing the ConfigMap ran the template again)", got)
	}

	// Objects made again with the same name, over the record an earlier
	// object left (detach-on-delete, as a cluster migration does): another
	// spec runs, though its generation is 1 again; the same spec does not
	// run again.
	madeID := func(name string) string {
		return rgID + "/providers/Microsoft.ManagedIdentity/userAssignedIdentities/" + name
	}
	makes := func(name string) map[string]any {
		return map[string]any{"owner": rgOwner, "properties": map[string]any{"mode": "Incremental", "template": map[string]any{
			"resources": []any{map[string]any{"type": "Microsoft.ManagedIdentity/userAssignedIdentities", "apiVersion": "2023-01-31", "name": name, "location": "westus"}},
		}}}
	}
	first := templateDeployment(ns, "again", makes("first"))
	first.SetAnnotations(map[string]string{"serviceoperator.azure.com/reconcile-policy": "detach-on-delete"})
	if err := k8s.Create(ctx, first); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "first TemplateDeployment Ready", readyUnstructured(first))
	if err := k8s.Delete(ctx, first); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "first TemplateDeployment gone", func() error {
		err := k8s.Get(ctx, client.ObjectKeyFromObject(first), templateDeployment(ns, "again", nil))
		if errors.IsNotFound(err) {
			return nil
		}
		return fmt.Errorf("still there: %w", err)
	})
	if !armFake.HasResource(depID + "again") {
		t.Fatal("detach-on-delete deleted the record")
	}
	second := templateDeployment(ns, "again", makes("second"))
	if err := k8s.Create(ctx, second); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "second TemplateDeployment Ready", readyUnstructured(second))
	if got := armFake.DeploymentRuns(depID + "again"); got != 2 {
		t.Fatalf("runs over the earlier object's record: %d, want 2 (the new object's spec did not run)", got)
	}
	if !armFake.HasResource(madeID("second")) {
		t.Errorf("the second object's template made nothing")
	}
	second.SetAnnotations(nil)
	setAnnotation(t, second, "serviceoperator.azure.com/reconcile-policy", "detach-on-delete")
	if err := k8s.Delete(ctx, second); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "second TemplateDeployment gone", func() error {
		err := k8s.Get(ctx, client.ObjectKeyFromObject(second), templateDeployment(ns, "again", nil))
		if errors.IsNotFound(err) {
			return nil
		}
		return fmt.Errorf("still there: %w", err)
	})
	third := templateDeployment(ns, "again", makes("second"))
	if err := k8s.Create(ctx, third); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "third TemplateDeployment Ready", readyUnstructured(third))
	if got := armFake.DeploymentRuns(depID + "again"); got != 2 {
		t.Fatalf("runs after the same spec made again: %d, want 2 (it ran again)", got)
	}

	// A reconcile with no change of spec, as a resync: ASO's predicate starts
	// one when reconcile-policy goes to or from skip. The status is read
	// again (a GET); the template does not run.
	resync(t, run, depID+"run")
	if got := armFake.DeploymentRuns(depID + "run"); got != 1 {
		t.Fatalf("runs after a reconcile with no change of spec: %d, want 1 (the template ran again)", got)
	}
	eventually(t, timeout, "still Ready", readyUnstructured(run))

	// A change of tag is a change of spec: the template runs once more.
	if err := unstructured.SetNestedField(run.Object, "2", "spec", "tags", "rerun"); err != nil {
		t.Fatal(err)
	}
	if err := k8s.Update(ctx, run); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "Ready after the tag", readyUnstructured(run))
	if got := armFake.DeploymentRuns(depID + "run"); got != 2 {
		t.Fatalf("runs after a change of tag: %d, want 2", got)
	}

	// Refused by the API server, before anything reaches Azure.
	for name, spec := range map[string]map[string]any{
		"complete": {"owner": rgOwner, "properties": map[string]any{"mode": "Complete", "template": template}},
		"onerror": {"owner": rgOwner, "properties": map[string]any{"mode": "Incremental", "template": template,
			"onErrorDeployment": map[string]any{"type": "LastSuccessful"}}},
		"subscription": {"owner": map[string]any{"armId": "/subscriptions/" + subID},
			"properties": map[string]any{"mode": "Incremental", "template": map[string]any{"resources": []any{}}}},
	} {
		err := k8s.Create(ctx, templateDeployment(ns, name, spec))
		if !errors.IsInvalid(err) {
			t.Errorf("%s: %v, want the API server to refuse it", name, err)
		}
	}
	for _, name := range []string{"complete", "onerror"} {
		if n := armFake.DeploymentRuns(depID + name); n != 0 {
			t.Errorf("%s ran %d times", name, n)
		}
	}

	// At a subscription, with a location.
	subDep := templateDeployment(ns, "subscription", map[string]any{
		"owner":      map[string]any{"armId": "/subscriptions/" + subID},
		"azureName":  ns + "-sub",
		"location":   "westus",
		"properties": map[string]any{"mode": "Incremental", "template": map[string]any{"resources": []any{}}},
	})
	if err := k8s.Create(ctx, subDep); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "subscription TemplateDeployment Ready", readyUnstructured(subDep))
	if got := armFake.DeploymentRuns("/subscriptions/" + subID + "/providers/Microsoft.Resources/deployments/" + ns + "-sub"); got != 1 {
		t.Errorf("subscription runs: %d, want 1", got)
	}

	// A template spec version by reference.
	specID := rgID + "/providers/Microsoft.Resources/templateSpecs/ts/versions/v1"
	armFake.AddResource(rgID + "/providers/Microsoft.Resources/templateSpecs/ts")
	putFake(t, ns, specID, `{"location":"westus","properties":{"mainTemplate":{"resources":[{"type":"Microsoft.ManagedIdentity/userAssignedIdentities","apiVersion":"2023-01-31","name":"from-spec"}]}}}`)
	linked := templateDeployment(ns, "linked", map[string]any{
		"owner": rgOwner,
		"properties": map[string]any{"mode": "Incremental",
			"templateLink": map[string]any{"reference": map[string]any{"armId": specID}}},
	})
	if err := k8s.Create(ctx, linked); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "linked TemplateDeployment Ready", readyUnstructured(linked))
	if !armFake.HasResource(rgID + "/providers/Microsoft.ManagedIdentity/userAssignedIdentities/from-spec") {
		t.Errorf("the template spec's run made nothing")
	}

	// A failed run: Ready False, and not run again.
	failing := templateDeployment(ns, "failing", map[string]any{
		"owner": rgOwner,
		"properties": map[string]any{"mode": "Incremental", "template": map[string]any{"resources": []any{map[string]any{
			"type": "Microsoft.Network/virtualNetworks/subnets", "apiVersion": "2024-05-01", "name": "missing/s",
		}}}},
	})
	if err := k8s.Create(ctx, failing); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "failed run on Ready", notReadyUnstructured(failing, "resource deployment operation failed"))
	// ASO would retry a retryable error within seconds; a failed run is
	// fatal. A resync (through skip, whose watch marks the object Ready from
	// the record, then back) reads the record, which holds this generation's
	// failed run: nothing runs, and the failure is back on Ready.
	time.Sleep(5 * time.Second)
	resync(t, failing, depID+"failing")
	if got := armFake.DeploymentRuns(depID + "failing"); got != 1 {
		t.Errorf("failed runs: %d, want 1 (a failed run was run again)", got)
	}
	eventually(t, timeout, "failure held on Ready", notReadyUnstructured(failing, "not run again until the spec changes"))

	// Deleting the object deletes the record; what the run made stays.
	if err := k8s.Delete(ctx, run); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "TemplateDeployment gone", func() error {
		err := k8s.Get(ctx, client.ObjectKeyFromObject(run), templateDeployment(ns, "run", nil))
		if errors.IsNotFound(err) {
			return nil
		}
		return fmt.Errorf("still there: %w", err)
	})
	if armFake.HasResource(depID + "run") {
		t.Errorf("the deployment record stayed")
	}
	if !armFake.HasResource(identityID) {
		t.Errorf("deleting the deployment deleted what its run made")
	}
}

func templateDeployment(ns, name string, spec map[string]any) *unstructured.Unstructured {
	u := &unstructured.Unstructured{Object: map[string]any{}}
	u.SetGroupVersionKind(templateDeploymentGVK)
	u.SetNamespace(ns)
	u.SetName(name)
	if spec != nil {
		u.Object["spec"] = spec
	}
	return u
}

// resync starts two reconciles of u with no change of spec, as resyncs
// would (reconcile-policy to skip, then back to manage, each of which ASO's
// predicate takes as a change), and waits for the second to read the
// deployment id (a GET, which the pre-reconcile check does before it
// decides).
func resync(t *testing.T, u *unstructured.Unstructured, id string) {
	t.Helper()
	for _, policy := range []string{"skip", "manage"} {
		gets := deploymentGets(id)
		setAnnotation(t, u, "serviceoperator.azure.com/reconcile-policy", policy)
		eventually(t, timeout, "a reconcile with reconcile-policy "+policy, func() error {
			if deploymentGets(id) <= gets {
				return fmt.Errorf("no GET of %s since reconcile-policy %s", id, policy)
			}
			return nil
		})
	}
	time.Sleep(2 * time.Second)
}

func setAnnotation(t *testing.T, u *unstructured.Unstructured, key, value string) {
	t.Helper()
	if err := k8s.Get(context.Background(), client.ObjectKeyFromObject(u), u); err != nil {
		t.Fatal(err)
	}
	a := u.GetAnnotations()
	if a == nil {
		a = map[string]string{}
	}
	a[key] = value
	u.SetAnnotations(a)
	if err := k8s.Update(context.Background(), u); err != nil {
		t.Fatal(err)
	}
}

// putFake PUTs body at id in the fake Resource Manager, as something
// outside Kubernetes would (a template spec version made elsewhere).
func putFake(t *testing.T, ns, id, body string) {
	t.Helper()
	token := entra.Token(entra.Claims{Tenant: tenantID, ClientID: clientA,
		Subject: entra.ServiceAccountSubject(ns, outoftree.DefaultWorkloadIdentityServiceAccount), Scope: armScope})
	req := httptest.NewRequest(http.MethodPut, id+"?api-version=2022-02-01", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	armFake.ServeHTTP(rec, req)
	if rec.Code >= 300 {
		t.Fatalf("PUT %s: %d %s", id, rec.Code, rec.Body.String())
	}
}

// deploymentGets counts the fake's GETs of the deployment id.
func deploymentGets(id string) int {
	n := 0
	for _, l := range armFake.Log {
		if strings.HasPrefix(l, "GET ") && strings.EqualFold(strings.Fields(l)[1], id) {
			n++
		}
	}
	return n
}
