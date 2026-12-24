// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package arm

import (
	"encoding/json"
	"maps"
	"net/http"
	"strings"
)

const tagsAPI = "/providers/microsoft.resources/tags/default"

// serveTags is Azure's tag API for a resource that is not a scope's TagSet
// (Microsoft.Resources/tags/default, 2021-04-01): GET shows the resource's
// tags, and PATCH merges tags into them, deletes them by name and value, or
// replaces them. Names ignore case. The PUT and the DELETE of a set of tags
// are the ordinary resource's (TagSet).
func (a *ARM) serveTags(w http.ResponseWriter, r *http.Request, path string) bool {
	key := strings.ToLower(path)
	id, ok := strings.CutSuffix(key, tagsAPI)
	if !ok || r.Method != http.MethodGet && r.Method != http.MethodPatch {
		return false
	}
	if _, set := a.resources[key]; set {
		return false
	}
	res, ok := a.resources[id]
	if !ok {
		return false
	}
	tags := map[string]any{}
	if old, _ := (*res)["tags"].(map[string]any); old != nil {
		tags = maps.Clone(old)
	}
	if r.Method == http.MethodPatch {
		var body struct {
			Operation  string `json:"operation"`
			Properties struct {
				Tags map[string]any `json:"tags"`
			} `json:"properties"`
		}
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "InvalidRequestContent", err.Error())
			return true
		}
		same := func(name string) string {
			for k := range tags {
				if strings.EqualFold(k, name) {
					return k
				}
			}
			return name
		}
		switch strings.ToLower(body.Operation) {
		case "merge":
			for k, v := range body.Properties.Tags {
				tags[same(k)] = v
			}
		case "delete":
			for k, v := range body.Properties.Tags {
				if name := same(k); tags[name] == v {
					delete(tags, name)
				}
			}
		case "replace":
			tags = body.Properties.Tags
		default:
			writeError(w, http.StatusBadRequest, "InvalidTagsOperation", "The operation must be Merge, Replace or Delete.")
			return true
		}
		(*res)["tags"] = tags
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"id": path, "name": "default", "type": "Microsoft.Resources/tags", "properties": map[string]any{"tags": tags},
	})
	return true
}

// SetTag sets a stored resource's tag, for tests (one that Azure Policy or a
// person put there).
func (a *ARM) SetTag(id, name, value string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	res, ok := a.resources[strings.ToLower(id)]
	if !ok {
		return
	}
	tags := map[string]any{name: value}
	if old, _ := (*res)["tags"].(map[string]any); old != nil {
		tags = maps.Clone(old)
		tags[name] = value
	}
	(*res)["tags"] = tags
}

// LeaveOut makes a GET of the resource leave out a property under
// properties, as Azure does with a password, for tests.
func (a *ARM) LeaveOut(id, property string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.leftOut == nil {
		a.leftOut = map[string][]string{}
	}
	key := strings.ToLower(id)
	a.leftOut[key] = append(a.leftOut[key], property)
}

// FailNextPut makes Azure accept the resource's next PUT and then fail, for
// tests: the response says Creating, and every read after it Failed.
func (a *ARM) FailNextPut(id string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.failing == nil {
		a.failing = map[string]bool{}
	}
	a.failing[strings.ToLower(id)] = true
}

// shown is a rendered resource without what LeaveOut leaves out.
func (a *ARM) shown(id string, res resource) resource {
	names := a.leftOut[strings.ToLower(id)]
	properties, _ := res["properties"].(map[string]any)
	if len(names) == 0 || properties == nil {
		return res
	}
	res, properties = maps.Clone(res), maps.Clone(properties)
	for _, name := range names {
		delete(properties, name)
	}
	res["properties"] = properties
	return res
}

// withState is a rendered resource with another provisioningState.
func withState(res resource, state string) resource {
	res = maps.Clone(res)
	properties, _ := res["properties"].(map[string]any)
	if properties = maps.Clone(properties); properties == nil {
		properties = map[string]any{}
	}
	properties["provisioningState"] = state
	res["properties"] = properties
	return res
}
