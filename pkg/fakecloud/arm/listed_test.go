// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package arm

import (
	"net/http"
	"strings"
	"testing"
)

// Resources returned only in a list: no GET of one, pages of two, a masking
// rule deleted by a PUT that disables it, and a configuration that stays.
func TestListedResources(t *testing.T) {
	a := New(func(string) bool { return true })
	rg := "/subscriptions/" + sub1 + "/resourceGroups/data"
	a.AddResource(rg)
	policy := rg + "/providers/Microsoft.Sql/servers/s/databases/d/dataMaskingPolicies/Default"
	a.AddResource(policy)
	rules := policy + "/rules"
	const mask = `"schemaName":"dbo","tableName":"people","columnName":"ssn","maskingFunction":"Default"`

	for _, name := range []string{"a", "b", "c"} {
		code, resp := do(t, a, http.MethodPut, rules+"/"+name, `{"properties":{`+mask+`}}`)
		expect(t, "put a rule", code, resp, http.StatusCreated)
	}
	code, resp := do(t, a, http.MethodGet, rules+"/a", ``)
	expect(t, "get one rule", code, resp, http.StatusMethodNotAllowed)
	code, resp = do(t, a, http.MethodDelete, rules+"/a", ``)
	expect(t, "delete a rule", code, resp, http.StatusMethodNotAllowed)
	code, resp = do(t, a, http.MethodGet, rules, ``)
	expect(t, "list", code, resp, http.StatusOK)
	if strings.Count(resp, `"name":null`) != 2 || !strings.Contains(resp, `"nextLink"`) || strings.Contains(resp, "/rules/c\"") {
		t.Fatalf("the first page: %s", resp)
	}

	code, resp = do(t, a, http.MethodPut, rules+"/a", `{"properties":{"ruleState":"Disabled"}}`)
	expect(t, "disable a rule without its column", code, resp, http.StatusBadRequest)
	code, resp = do(t, a, http.MethodPut, rules+"/a", `{"properties":{`+mask+`,"ruleState":"Disabled"}}`)
	expect(t, "disable a rule", code, resp, http.StatusOK)
	if a.HasResource(rules+"/a") || !a.HasResource(rules+"/b") {
		t.Fatal("a disabled rule is deleted, and no other")
	}
	code, resp = do(t, a, http.MethodGet, rules, ``)
	expect(t, "list the rest", code, resp, http.StatusOK)
	if strings.Contains(resp, `"nextLink"`) || !strings.Contains(resp, "/rules/c\"") {
		t.Fatalf("the only page: %s", resp)
	}

	config := rg + "/providers/Microsoft.Advisor/configurations/default"
	code, resp = do(t, a, http.MethodPut, config, `{"properties":{"exclude":true}}`)
	expect(t, "put a configuration", code, resp, http.StatusCreated)
	code, resp = do(t, a, http.MethodDelete, config, ``)
	expect(t, "delete a configuration", code, resp, http.StatusMethodNotAllowed)
}
