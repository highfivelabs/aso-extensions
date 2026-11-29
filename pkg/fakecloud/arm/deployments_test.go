// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package arm

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// Template deployments: what a PUT needs, what a run makes and keeps, a
// failed run, a template spec's template, Complete mode, and a DELETE that
// removes the record only.
func TestTemplateDeployments(t *testing.T) {
	a := New(func(string) bool { return true })
	sub := "/subscriptions/" + sub1
	rg := sub + "/resourceGroups/apps"
	a.AddResource(rg)
	put := func(what, path, body string, want int) string {
		t.Helper()
		code, resp := do(t, a, http.MethodPut, path, body)
		expect(t, what, code, resp, want)
		return resp
	}
	dep := rg + "/providers/Microsoft.Resources/deployments/"
	identityTemplate := `{"resources":[{"type":"Microsoft.ManagedIdentity/userAssignedIdentities","apiVersion":"2023-01-31","name":"id1","location":"westeurope"}],` +
		`"outputs":{"greeting":{"type":"string","value":"hello"},"computed":{"type":"string","value":"[reference('id1').principalId]"},"secret":{"type":"securestring","value":"s"}}}`

	put("no mode", dep+"d", `{"properties":{"template":{}}}`, http.StatusBadRequest)
	put("neither template nor link", dep+"d", `{"properties":{"mode":"Incremental"}}`, http.StatusBadRequest)
	put("both template and link", dep+"d", `{"properties":{"mode":"Incremental","template":{},"templateLink":{"uri":"https://example.com/t.json"}}}`, http.StatusBadRequest)
	resp := put("a run", dep+"d", `{"properties":{"mode":"Incremental","template":`+identityTemplate+`}}`, http.StatusCreated)
	for _, want := range []string{`"greeting":{"type":"string","value":"hello"}`, `"outputResources":[{"id":"` + rg + `/providers/Microsoft.ManagedIdentity/userAssignedIdentities/id1"}]`, `"templateHash"`} {
		if !strings.Contains(resp, want) {
			t.Errorf("record lacks %s: %s", want, resp)
		}
	}
	if strings.Contains(resp, `"computed"`) || strings.Contains(resp, `"secret"`) || strings.Contains(resp, `"template":`) {
		t.Errorf("record keeps an expression, a secure output or the template: %s", resp)
	}
	identity := rg + "/providers/Microsoft.ManagedIdentity/userAssignedIdentities/id1"
	if !a.HasResource(identity) {
		t.Fatalf("the run made no %s", identity)
	}
	put("the same run again", dep+"d", `{"properties":{"mode":"Incremental","template":`+identityTemplate+`}}`, http.StatusOK)
	if runs := a.DeploymentRuns(dep + "d"); runs != 2 {
		t.Errorf("runs: %d, want 2 (each PUT runs the template)", runs)
	}

	// A failed run is kept, Failed, and the PUT refused.
	failing := `{"properties":{"mode":"Incremental","template":{"resources":[{"type":"Microsoft.Network/virtualNetworks/subnets","apiVersion":"2024-05-01","name":"missing/s"}]}}}`
	if resp := put("a failed run", dep+"bad", failing, http.StatusBadRequest); !strings.Contains(resp, "DeploymentFailed") {
		t.Errorf("failed run: %s", resp)
	}
	if r, ok := a.Resource(dep + "bad"); !ok || r["properties"].(map[string]any)["provisioningState"] != "Failed" {
		t.Errorf("failed record: %v", r)
	}

	// A subscription's deployment needs a location, and cannot be Complete.
	subDep := sub + "/providers/Microsoft.Resources/deployments/"
	rgTemplate := `{"resources":[{"type":"Microsoft.Resources/resourceGroups","apiVersion":"2022-09-01","name":"made","location":"westeurope"}]}`
	put("no location at a subscription", subDep+"s", `{"properties":{"mode":"Incremental","template":`+rgTemplate+`}}`, http.StatusBadRequest)
	put("Complete at a subscription", subDep+"s", `{"location":"westeurope","properties":{"mode":"Complete","template":`+rgTemplate+`}}`, http.StatusBadRequest)
	put("a subscription's run", subDep+"s", `{"location":"westeurope","properties":{"mode":"Incremental","template":`+rgTemplate+`}}`, http.StatusCreated)
	if !a.HasResource(sub + "/resourceGroups/made") {
		t.Errorf("the subscription's run made no resource group")
	}

	// A template spec version's template.
	spec := rg + "/providers/Microsoft.Resources/templateSpecs/ts/versions/v1"
	put("a link to no template spec", dep+"linked", `{"properties":{"mode":"Incremental","templateLink":{"id":"`+spec+`"}}}`, http.StatusNotFound)
	a.AddResource(rg + "/providers/Microsoft.Resources/templateSpecs/ts")
	put("a template spec version", spec, `{"location":"westeurope","properties":{"mainTemplate":{"resources":[{"type":"Microsoft.ManagedIdentity/userAssignedIdentities","apiVersion":"2023-01-31","name":"fromspec"}]}}}`, http.StatusCreated)
	put("a run of a template spec", dep+"linked", `{"properties":{"mode":"Incremental","templateLink":{"id":"`+spec+`"}}}`, http.StatusCreated)
	fromSpec := rg + "/providers/Microsoft.ManagedIdentity/userAssignedIdentities/fromspec"
	if !a.HasResource(fromSpec) {
		t.Errorf("the template spec's run made no %s", fromSpec)
	}

	// Complete deletes what the template does not name, not deployments or
	// what it names.
	put("a Complete run", dep+"complete", `{"properties":{"mode":"Complete","template":`+identityTemplate+`}}`, http.StatusCreated)
	if a.HasResource(fromSpec) || a.HasResource(rg+"/providers/Microsoft.Resources/templateSpecs/ts") {
		t.Errorf("Complete kept what the template does not name")
	}
	if !a.HasResource(identity) || !a.HasResource(dep+"d") {
		t.Errorf("Complete deleted what the template names, or a deployment")
	}

	// A test can change a record's outputs without a run.
	if !a.SetDeploymentOutput(dep+"d", "later", "now") || a.DeploymentRuns(dep+"d") != 2 {
		t.Errorf("SetDeploymentOutput: not set, or counted as a run")
	}
	if r, _ := a.Resource(dep + "d"); !strings.Contains(fmt.Sprint(r["properties"]), "later") {
		t.Errorf("SetDeploymentOutput: the record has no output later: %v", r)
	}
	if a.SetDeploymentOutput(dep+"none", "x", "y") {
		t.Errorf("SetDeploymentOutput set an output on no record")
	}

	// DELETE removes the record, not what the run made.
	if code, body := do(t, a, http.MethodDelete, dep+"d", ""); code != http.StatusOK {
		t.Fatalf("delete: %d %s", code, body)
	}
	if a.HasResource(dep+"d") || !a.HasResource(identity) {
		t.Errorf("delete: the record stays, or the run's resource went")
	}
}
