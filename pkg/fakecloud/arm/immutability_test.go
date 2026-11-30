// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package arm

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// A container's immutability policy: ETags on every write, If-Match
// required by the DELETE and the actions, lock for good, extend only
// longer and only when locked, no PUT or DELETE once locked.
func TestImmutabilityPolicy(t *testing.T) {
	a := New(func(string) bool { return true })
	account := "/subscriptions/" + sub1 + "/resourceGroups/st/providers/Microsoft.Storage/storageAccounts/lake"
	container := account + "/blobServices/default/containers/archive"
	policy := container + "/immutabilityPolicies/default"
	a.AddResource("/subscriptions/" + sub1 + "/resourceGroups/st")
	send := func(method, path, body, etag string) (int, string, string) {
		t.Helper()
		var h http.Header
		if etag != "" {
			h = http.Header{"If-Match": []string{etag}}
		}
		code, resp, header := request(t, a, method, path, "", body, "ok", h)
		return code, resp, header.Get("ETag")
	}

	code, body, _ := send(http.MethodPut, policy, `{"properties":{"immutabilityPeriodSinceCreationInDays":7}}`, "")
	expect(t, "a policy of a container that does not exist", code, body, http.StatusNotFound)
	a.AddResource(account)
	a.AddResource(container)
	code, body, _ = send(http.MethodPut, policy, `{"properties":{"immutabilityPeriodSinceCreationInDays":0}}`, "")
	expect(t, "a period of 0 days", code, body, http.StatusBadRequest)
	code, body, _ = send(http.MethodPut, policy, `{"properties":{"immutabilityPeriodSinceCreationInDays":7,"allowProtectedAppendWrites":true,"allowProtectedAppendWritesAll":true}}`, "")
	expect(t, "both append-write settings", code, body, http.StatusBadRequest)

	code, body, etag := send(http.MethodPut, policy, `{"properties":{"immutabilityPeriodSinceCreationInDays":7}}`, "")
	expect(t, "a policy", code, body, http.StatusOK)
	if etag == "" || !strings.Contains(body, `"state":"Unlocked"`) {
		t.Fatalf("policy: %s (ETag %q)", body, etag)
	}
	code, body, _ = send(http.MethodPut, policy, `{"properties":{"immutabilityPeriodSinceCreationInDays":8}}`, `"stale"`)
	expect(t, "a PUT with another ETag", code, body, http.StatusPreconditionFailed)
	code, body, etag2 := send(http.MethodPut, policy, `{"properties":{"immutabilityPeriodSinceCreationInDays":8}}`, etag)
	expect(t, "a PUT with its ETag", code, body, http.StatusOK)
	if etag2 == etag {
		t.Errorf("the ETag did not change on a write")
	}
	code, body, _ = send(http.MethodPost, policy+"/extend", `{"properties":{"immutabilityPeriodSinceCreationInDays":9}}`, etag2)
	expect(t, "extending an unlocked policy", code, body, http.StatusConflict)
	code, body, _ = send(http.MethodDelete, policy, "", "")
	expect(t, "a DELETE without If-Match", code, body, http.StatusBadRequest)
	code, body, _ = send(http.MethodDelete, policy, "", etag2)
	expect(t, "a DELETE with its ETag", code, body, http.StatusOK)
	got := map[string]any{}
	_ = json.Unmarshal([]byte(body), &got)
	if p, _ := got["properties"].(map[string]any); p["immutabilityPeriodSinceCreationInDays"] != float64(0) {
		t.Errorf("the DELETE's answer: %s", body)
	}
	code, body, _ = send(http.MethodGet, policy, "", "")
	expect(t, "the policy after its DELETE", code, body, http.StatusNotFound)

	_, _, etag = send(http.MethodPut, policy, `{"properties":{"immutabilityPeriodSinceCreationInDays":7,"allowProtectedAppendWrites":true}}`, "")
	code, body, _ = send(http.MethodPost, policy+"/lock", "", "")
	expect(t, "a lock without If-Match", code, body, http.StatusBadRequest)
	code, body, etag = send(http.MethodPost, policy+"/lock", "", etag)
	expect(t, "a lock", code, body, http.StatusOK)
	if !strings.Contains(body, `"state":"Locked"`) {
		t.Errorf("lock: %s", body)
	}
	code, body, _ = send(http.MethodPut, policy, `{"properties":{"immutabilityPeriodSinceCreationInDays":30}}`, etag)
	expect(t, "a PUT on a locked policy", code, body, http.StatusConflict)
	code, body, _ = send(http.MethodDelete, policy, "", etag)
	expect(t, "a DELETE of a locked policy", code, body, http.StatusConflict)
	code, body, _ = send(http.MethodPost, policy+"/extend", `{"properties":{"immutabilityPeriodSinceCreationInDays":3,"allowProtectedAppendWrites":true}}`, etag)
	expect(t, "shortening a locked policy", code, body, http.StatusBadRequest)
	code, body, _ = send(http.MethodPost, policy+"/extend", `{"properties":{"immutabilityPeriodSinceCreationInDays":30,"allowProtectedAppendWrites":false}}`, etag)
	expect(t, "changing append writes by extending", code, body, http.StatusBadRequest)
	code, body, _ = send(http.MethodPost, policy+"/extend", `{"properties":{"immutabilityPeriodSinceCreationInDays":30,"allowProtectedAppendWrites":true}}`, etag)
	expect(t, "extending a locked policy", code, body, http.StatusOK)
	if !strings.Contains(body, `"immutabilityPeriodSinceCreationInDays":30`) || !strings.Contains(body, `"state":"Locked"`) {
		t.Errorf("extend: %s", body)
	}
}
