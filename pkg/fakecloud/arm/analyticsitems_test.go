// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package arm

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// request sends a request with a query and headers of its own (do adds only
// api-version) as the bearer token given.
func request(t *testing.T, a *ARM, method, path, query, body, token string, header http.Header) (int, string, http.Header) {
	t.Helper()
	q := "api-version=2015-05-01"
	if query != "" {
		q += "&" + query
	}
	req := httptest.NewRequest(method, path+"?"+q, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	for k, vs := range header {
		for _, v := range vs {
			req.Header.Add(k, v)
		}
	}
	rec := httptest.NewRecorder()
	a.ServeHTTP(rec, req)
	return rec.Code, rec.Body.String(), rec.Header()
}

// Analytics items: named by a query parameter, an Id Azure assigns, a name
// taken once per type unless overridden, a function's alias, the scope
// path's scope, and a user's own items seen by that identity only.
func TestAnalyticsItems(t *testing.T) {
	a := New(func(string) bool { return true })
	component := "/subscriptions/" + sub1 + "/resourceGroups/ai/providers/Microsoft.Insights/components/app"
	a.AddResource("/subscriptions/" + sub1 + "/resourceGroups/ai")
	shared, mine := component+"/analyticsItems/item", component+"/myanalyticsItems/item"

	code, body, _ := request(t, a, http.MethodPut, "/subscriptions/"+sub1+"/resourceGroups/ai/providers/Microsoft.Insights/components/none/analyticsItems/item", "", `{"Name":"q","Type":"query"}`, "ok", nil)
	expect(t, "an item of a component that does not exist", code, body, http.StatusNotFound)
	a.AddResource(component)

	for what, b := range map[string]string{
		"no name":              `{"Type":"query","Content":"requests"}`,
		"an unknown type":      `{"Name":"q","Type":"dashboard"}`,
		"a function no alias":  `{"Name":"f","Type":"function","Content":"requests"}`,
		"user scope on shared": `{"Name":"q","Type":"query","Scope":"user"}`,
	} {
		code, body, _ := request(t, a, http.MethodPut, shared, "", b, "ok", nil)
		expect(t, what, code, body, http.StatusBadRequest)
	}

	code, body, _ = request(t, a, http.MethodPut, shared, "", `{"Name":"Errors","Type":"query","Content":"exceptions","Scope":"shared"}`, "ok", nil)
	expect(t, "a query", code, body, http.StatusOK)
	item := map[string]any{}
	_ = json.Unmarshal([]byte(body), &item)
	id, _ := item["Id"].(string)
	if id == "" || item["Version"] != "1.0" || item["TimeCreated"] == "" {
		t.Fatalf("saved item: %s", body)
	}
	code, body, _ = request(t, a, http.MethodPut, shared, "", `{"Name":"Errors","Type":"query","Content":"exceptions | take 1"}`, "ok", nil)
	expect(t, "a second item of the same name", code, body, http.StatusConflict)
	code, body, _ = request(t, a, http.MethodPut, shared, "overrideItem=true", `{"Name":"Errors","Type":"query","Content":"exceptions | take 2"}`, "ok", nil)
	expect(t, "the same name, overridden", code, body, http.StatusOK)
	if !strings.Contains(body, `"Id":"`+id+`"`) {
		t.Errorf("override made another item: %s", body)
	}
	code, body, _ = request(t, a, http.MethodPut, shared, "", `{"Id":"`+id+`","Name":"Errors","Type":"query","Content":"exceptions | take 3"}`, "ok", nil)
	expect(t, "a change by Id", code, body, http.StatusOK)
	code, body, _ = request(t, a, http.MethodPut, shared, "", `{"Id":"00000000-0000-0000-0000-000000000000","Name":"x","Type":"query"}`, "ok", nil)
	expect(t, "an Id Azure did not assign", code, body, http.StatusNotFound)

	code, body, _ = request(t, a, http.MethodGet, shared, "id="+id, "", "ok", nil)
	expect(t, "get by id", code, body, http.StatusOK)
	if !strings.Contains(body, "take 3") {
		t.Errorf("get by id: %s", body)
	}
	code, body, _ = request(t, a, http.MethodGet, shared, "name=Errors", "", "ok", nil)
	expect(t, "get by name", code, body, http.StatusOK)
	code, body, _ = request(t, a, http.MethodPut, shared, "", `{"Name":"ByService","Type":"function","Content":"requests","Properties":{"functionAlias":"byService"}}`, "ok", nil)
	expect(t, "a function", code, body, http.StatusOK)
	code, body, _ = request(t, a, http.MethodGet, component+"/analyticsItems", "", "", "ok", nil)
	expect(t, "list", code, body, http.StatusOK)
	if strings.Count(body, `"Id"`) != 2 {
		t.Errorf("list: %s", body)
	}

	// A user's own items: another identity sees none of them.
	code, body, _ = request(t, a, http.MethodPut, mine, "", `{"Name":"Mine","Type":"query","Content":"traces","Scope":"user"}`, "alice", nil)
	expect(t, "a user item", code, body, http.StatusOK)
	code, body, _ = request(t, a, http.MethodGet, mine, "name=Mine", "", "alice", nil)
	expect(t, "the user's own item", code, body, http.StatusOK)
	code, body, _ = request(t, a, http.MethodGet, mine, "name=Mine", "", "bob", nil)
	expect(t, "another identity's item", code, body, http.StatusNotFound)
	code, body, _ = request(t, a, http.MethodGet, shared, "name=Mine", "", "alice", nil)
	expect(t, "a user item among the shared ones", code, body, http.StatusNotFound)

	code, body, _ = request(t, a, http.MethodDelete, shared, "id="+id, "", "ok", nil)
	expect(t, "delete", code, body, http.StatusOK)
	code, body, _ = request(t, a, http.MethodDelete, shared, "id="+id, "", "ok", nil)
	expect(t, "delete again", code, body, http.StatusNotFound)
	if n := len(a.AnalyticsItems(component)); n != 2 {
		t.Errorf("%d items left, want the function and the user item", n)
	}
}
