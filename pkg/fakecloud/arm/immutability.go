// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package arm

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strings"

	"github.com/google/uuid"
)

// Blob container immutability policies
// (Microsoft.Storage/storageAccounts/blobServices/containers/immutabilityPolicies,
// the singleton default, API 2026-09-01: the BlobContainers_*ImmutabilityPolicy
// operations and their examples), as far as the fake models them:
//
//   - GET answers the policy with its ETag (the ETag header and the body's
//     etag, a quoted string, new on every write); 404 when there is none.
//   - PUT needs the container (404); immutabilityPeriodSinceCreationInDays
//     is at least 1, and allowProtectedAppendWrites and
//     allowProtectedAppendWritesAll are not both true (400). A locked
//     policy takes no PUT (409). If-Match is honoured when given (412 on
//     another ETag) and not required. The policy is Unlocked until locked.
//   - DELETE requires If-Match with the policy's ETag (400 without, 412 on
//     another); a locked policy cannot be deleted (409). Azure answers with
//     the period set to 0; the fake then has no policy (404 on GET).
//   - POST .../default/lock requires If-Match; the policy is Locked from
//     then on, for good.
//   - POST .../default/extend requires If-Match and a locked policy (409 on
//     an unlocked one); the period may only grow (400), and the
//     append-write settings cannot change through it (400).
//
// Not modelled: blobs (so nothing is ever protected or expires, and a
// container or account holding a locked policy's unexpired blobs, which
// Azure will not delete, is deleted like any other), the limit Azure puts
// on how often a locked policy is extended, version-level immutability
// (immutableStorageWithVersioning on the account and container), legal
// holds, and Azure's exact error codes for these refusals (the codes are
// the fake's).
var immutabilityPolicyPath = regexp.MustCompile(`(?i)^(/subscriptions/[^/]+/resourcegroups/[^/]+/providers/microsoft\.storage/storageaccounts/[^/]+/blobservices/default/containers/[^/]+)/immutabilitypolicies/default(?:/(lock|extend))?$`)

const immutabilityPolicyType = "Microsoft.Storage/storageAccounts/blobServices/containers/immutabilityPolicies"

// serveImmutabilityPolicy answers immutability policy requests; it reports
// whether path was one.
func (a *ARM) serveImmutabilityPolicy(w http.ResponseWriter, r *http.Request, path string) bool {
	m := immutabilityPolicyPath.FindStringSubmatch(path)
	if m == nil {
		return false
	}
	container, action := m[1], strings.ToLower(m[2])
	id := container + "/immutabilityPolicies/default"
	key := strings.ToLower(id)
	res, exists := a.resources[key]
	var current map[string]any
	if exists {
		current = map[string]any(*res)
	}
	props := func() map[string]any { p, _ := current["properties"].(map[string]any); return p }
	answer := func(status int, body map[string]any) {
		w.Header().Set("ETag", stringOf(body["etag"]))
		writeJSON(w, status, body)
	}
	matchIf := func(required bool) bool {
		got := r.Header.Get("If-Match")
		if got == "" {
			if required {
				writeError(w, http.StatusBadRequest, "MissingIfMatchHeader", "The If-Match header with the immutability policy's ETag is required for this operation.")
				return false
			}
			return true
		}
		if current == nil {
			writeError(w, http.StatusNotFound, "ImmutabilityPolicyNotFound", "The container has no immutability policy.")
			return false
		}
		if got != "*" && got != stringOf(current["etag"]) {
			writeError(w, http.StatusPreconditionFailed, "ConditionNotMet", "The ETag in If-Match is not the immutability policy's.")
			return false
		}
		return true
	}
	isLocked := func() bool { return current != nil && stringOf(props()["state"]) == "Locked" }
	save := func(p map[string]any) map[string]any {
		body := map[string]any{"id": id, "name": "default", "type": immutabilityPolicyType, "etag": `"` + uuid.NewString() + `"`, "properties": p}
		rr := resource(body)
		a.resources[key] = &rr
		return body
	}

	switch {
	case action == "" && r.Method == http.MethodGet:
		if current == nil {
			writeError(w, http.StatusNotFound, "ImmutabilityPolicyNotFound", "The container has no immutability policy.")
			return true
		}
		answer(http.StatusOK, current)
	case action == "" && r.Method == http.MethodPut:
		if !a.exists(container) {
			writeError(w, http.StatusNotFound, "ContainerNotFound", "The container "+container+" was not found.")
			return true
		}
		body := map[string]any{}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "InvalidRequestContent", err.Error())
			return true
		}
		if !matchIf(false) {
			return true
		}
		if isLocked() {
			writeError(w, http.StatusConflict, "ImmutabilityPolicyLocked", "A locked immutability policy can only be extended.")
			return true
		}
		in, _ := body["properties"].(map[string]any)
		days, _ := in["immutabilityPeriodSinceCreationInDays"].(float64)
		if days < 1 {
			writeError(w, http.StatusBadRequest, "InvalidImmutabilityPeriod", "immutabilityPeriodSinceCreationInDays is at least 1.")
			return true
		}
		appendWrites, _ := in["allowProtectedAppendWrites"].(bool)
		appendAll, _ := in["allowProtectedAppendWritesAll"].(bool)
		if appendWrites && appendAll {
			writeError(w, http.StatusBadRequest, "InvalidImmutabilityPolicy", "allowProtectedAppendWrites and allowProtectedAppendWritesAll are mutually exclusive.")
			return true
		}
		answer(http.StatusOK, save(map[string]any{
			"immutabilityPeriodSinceCreationInDays": days, "state": "Unlocked",
			"allowProtectedAppendWrites": appendWrites, "allowProtectedAppendWritesAll": appendAll,
		}))
	case action == "" && r.Method == http.MethodDelete:
		if !matchIf(true) {
			return true
		}
		if isLocked() {
			writeError(w, http.StatusConflict, "ImmutabilityPolicyLocked", "A locked immutability policy cannot be deleted.")
			return true
		}
		delete(a.resources, key)
		p := props()
		p["immutabilityPeriodSinceCreationInDays"] = 0
		answer(http.StatusOK, current)
	case action == "lock" && r.Method == http.MethodPost:
		if !matchIf(true) {
			return true
		}
		p := props()
		p["state"] = "Locked"
		answer(http.StatusOK, save(p))
	case action == "extend" && r.Method == http.MethodPost:
		body := map[string]any{}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if !matchIf(true) {
			return true
		}
		if !isLocked() {
			writeError(w, http.StatusConflict, "ImmutabilityPolicyNotLocked", "Only a locked immutability policy is extended; change an unlocked one with a PUT.")
			return true
		}
		p := props()
		in, _ := body["properties"].(map[string]any)
		days, _ := in["immutabilityPeriodSinceCreationInDays"].(float64)
		if old, _ := p["immutabilityPeriodSinceCreationInDays"].(float64); days < old {
			writeError(w, http.StatusBadRequest, "InvalidImmutabilityPeriod", "A locked immutability policy's period can only grow.")
			return true
		}
		for _, f := range []string{"allowProtectedAppendWrites", "allowProtectedAppendWritesAll"} {
			if v, ok := in[f].(bool); ok && v != (p[f] == true) {
				writeError(w, http.StatusBadRequest, "InvalidImmutabilityPolicy", f+" cannot be changed by extending the policy.")
				return true
			}
		}
		p["immutabilityPeriodSinceCreationInDays"] = days
		answer(http.StatusOK, save(p))
	default:
		writeError(w, http.StatusMethodNotAllowed, "MethodNotAllowed", r.Method+" is not allowed on "+path+".")
	}
	return true
}
