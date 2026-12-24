// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package arm

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
)

// Resources Azure returns only in the list of their siblings (docs/plan.md
// f171), as their specs describe them: an Azure SQL database's data masking
// rules, Advisor's configurations of a subscription or a resource group, and
// the apps and groups of an Intune app protection policy. A PUT makes or
// changes one, a GET of the list returns them, two a page, and a GET of one is
// 405. A masking rule has no DELETE: a PUT with ruleState Disabled deletes it,
// and its name is null in the list, as in the spec's examples. A configuration
// has no DELETE at all.
var (
	maskingRules  = regexp.MustCompile(`(?i)^.+/providers/Microsoft\.Sql/servers/[^/]+/databases/[^/]+/dataMaskingPolicies/[^/]+/rules$`)
	advisorConfig = regexp.MustCompile(`(?i)^.+/providers/Microsoft\.Advisor/configurations$`)
	// subscriptionConfigs is the list of a subscription, with its slash, in lower case.
	subscriptionConfigs = regexp.MustCompile(`^(/subscriptions/[^/]+)/providers/microsoft\.advisor/configurations/$`)
	intuneItems         = regexp.MustCompile(`(?i)^/providers/Microsoft\.Intune/locations/[^/]+/(?:android|ios)Policies/[^/]+/(?:apps|groups)$`)
)

// listedPage is how many resources a page of a list holds.
const listedPage = 2

func isListed(list string) bool {
	return maskingRules.MatchString(list) || advisorConfig.MatchString(list) || intuneItems.MatchString(list)
}

// serveListed serves the lists and refuses what Azure has no operation for;
// false when path is neither, or is a write the fake handles as any other's.
func (a *ARM) serveListed(w http.ResponseWriter, r *http.Request, path string) bool {
	if isListed(path) {
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, "MethodNotAllowed", r.Method)
			return true
		}
		a.writeList(w, r, path)
		return true
	}

	list, _, ok := cutLast(path)
	if !ok || !isListed(list) {
		return false
	}
	switch r.Method {
	case http.MethodPut:
		return maskingRules.MatchString(list) && a.deletedByPut(w, r, path)
	case http.MethodDelete:
		if intuneItems.MatchString(list) {
			return false
		}
	}
	writeError(w, http.StatusMethodNotAllowed, "MethodNotAllowed", "The requested resource does not support http method '"+r.Method+"'.")
	return true
}

func cutLast(path string) (string, string, bool) {
	i := strings.LastIndex(path, "/")
	if i < 0 {
		return "", "", false
	}
	return path[:i], path[i+1:], true
}

// writeList writes a page of the resources directly under list.
func (a *ARM) writeList(w http.ResponseWriter, r *http.Request, list string) {
	prefix := strings.ToLower(list) + "/"
	var keys []string
	// Advisor lists a subscription's configuration with those of its resource
	// groups, all called default.
	subscription := subscriptionConfigs.FindStringSubmatch(prefix)
	for key := range a.resources {
		if strings.HasPrefix(key, prefix) && !strings.Contains(key[len(prefix):], "/") {
			keys = append(keys, key)
		} else if subscription != nil && strings.HasPrefix(key, subscription[1]+"/resourcegroups/") && advisorConfig.MatchString(key[:strings.LastIndex(key, "/")]) {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)

	after := r.URL.Query().Get("$skipToken")
	value := []any{}
	out := map[string]any{}
	for i, key := range keys {
		if key <= after {
			continue
		}
		if len(value) == listedPage {
			next := url.Values{"api-version": {r.URL.Query().Get("api-version")}, "$skipToken": {keys[i-1]}}
			out["nextLink"] = "https://" + r.Host + list + "?" + next.Encode()
			break
		}
		item := map[string]any{}
		for k, v := range *a.resources[key] {
			item[k] = v
		}
		if maskingRules.MatchString(list) {
			item["name"] = nil
		}
		value = append(value, item)
	}
	out["value"] = value
	writeJSON(w, http.StatusOK, out)
}

// deletedByPut deletes a masking rule whose PUT disables it; false for any
// other PUT, whose body it leaves to be read again.
func (a *ARM) deletedByPut(w http.ResponseWriter, r *http.Request, id string) bool {
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "InvalidRequestContent", err.Error())
		return true
	}
	r.Body = io.NopCloser(bytes.NewReader(raw))

	var body struct {
		Properties map[string]any `json:"properties"`
	}
	key := strings.ToLower(id)
	res, ok := a.resources[key]
	if json.Unmarshal(raw, &body) != nil || !ok || body.Properties["ruleState"] != "Disabled" {
		return false
	}
	for _, name := range []string{"schemaName", "tableName", "columnName", "maskingFunction"} {
		if s, _ := body.Properties[name].(string); s == "" {
			writeError(w, http.StatusBadRequest, "InvalidParameterValue", "A masking rule is deleted with its "+name+".")
			return true
		}
	}
	delete(a.resources, key)
	writeJSON(w, http.StatusOK, *res)
	return true
}
