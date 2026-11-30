// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package arm

import (
	"encoding/json"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Application Insights Analytics items (saved queries and functions of a
// component; Microsoft.Insights/components/{analyticsItems,myanalyticsItems},
// API 2015-05-01, analyticsItems_API.json and its examples), as far as the
// fake models them:
//
//   - An item is not a path segment: GET, PUT and DELETE go to
//     .../components/{c}/{scopePath}/item and GET and DELETE name the item
//     by the query parameter id (Azure's) or name. scopePath is
//     analyticsItems (shared by everyone with access to the component) or
//     myanalyticsItems (the calling identity's own: the fake keeps one set
//     per bearer token). GET .../components/{c}/{scopePath} lists them.
//   - The component must exist (404).
//   - PUT: Name is required; Type is query, function, folder or recent; a
//     function has Properties.functionAlias; Scope, when given, is shared
//     on analyticsItems and user on myanalyticsItems. Without Id it makes a
//     new item, with an Id Azure assigns (a GUID), unless an item of the
//     same Name and Type is there: then 409, or, with overrideItem=true,
//     that item is replaced. With an Id it replaces that item (404 if
//     there is none). The answer is the item, with Version 1.0 and its
//     times.
//   - DELETE removes the item named (404 if there is none).
//
// Not modelled: the queries running, Azure's checks of Content, folders'
// contents, and Azure's error codes for these refusals (the codes are the
// fake's).
var analyticsItemPath = regexp.MustCompile(`(?i)^(/subscriptions/[^/]+/resourcegroups/[^/]+/providers/microsoft\.insights/components/[^/]+)/(analyticsitems|myanalyticsitems)(/item)?$`)

// serveAnalyticsItems answers Analytics item requests; it reports whether
// path was one.
func (a *ARM) serveAnalyticsItems(w http.ResponseWriter, r *http.Request, path string) bool {
	m := analyticsItemPath.FindStringSubmatch(path)
	if m == nil {
		return false
	}
	component, scopePath, single := m[1], strings.ToLower(m[2]), m[3] != ""
	if !a.exists(component) {
		writeError(w, http.StatusNotFound, "ResourceNotFound", "The component "+component+" was not found.")
		return true
	}
	set := a.analyticsItemSet(component, scopePath, r)
	q := r.URL.Query()
	switch {
	case !single && r.Method == http.MethodGet:
		out := []map[string]any{}
		for _, item := range set {
			out = append(out, item)
		}
		sort.Slice(out, func(i, j int) bool { return stringOf(out[i]["Id"]) < stringOf(out[j]["Id"]) })
		writeJSON(w, http.StatusOK, out)
	case single && r.Method == http.MethodGet:
		if id, item := findAnalyticsItem(set, q.Get("id"), q.Get("name")); id != "" {
			writeJSON(w, http.StatusOK, item)
			return true
		}
		writeError(w, http.StatusNotFound, "ItemNotFound", "The Analytics item was not found.")
	case single && r.Method == http.MethodDelete:
		if id, _ := findAnalyticsItem(set, q.Get("id"), q.Get("name")); id != "" {
			delete(set, id)
			w.WriteHeader(http.StatusOK)
			return true
		}
		writeError(w, http.StatusNotFound, "ItemNotFound", "The Analytics item was not found.")
	case single && r.Method == http.MethodPut:
		a.putAnalyticsItem(w, r, set, scopePath, strings.EqualFold(q.Get("overrideItem"), "true"))
	default:
		writeError(w, http.StatusMethodNotAllowed, "MethodNotAllowed", r.Method+" is not allowed on "+path+".")
	}
	return true
}

// analyticsItemSet is the items of a component's shared scope, or the
// calling identity's own.
func (a *ARM) analyticsItemSet(component, scopePath string, r *http.Request) map[string]map[string]any {
	if a.analyticsItems == nil {
		a.analyticsItems = map[string]map[string]map[string]any{}
	}
	key := strings.ToLower(component) + "|" + scopePath
	if scopePath == "myanalyticsitems" {
		key += "|" + r.Header.Get("Authorization")
	}
	set, ok := a.analyticsItems[key]
	if !ok {
		set = map[string]map[string]any{}
		a.analyticsItems[key] = set
	}
	return set
}

// AnalyticsItems are the shared Analytics items of a component, by Id, for
// tests.
func (a *ARM) AnalyticsItems(component string) map[string]map[string]any {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := map[string]map[string]any{}
	for k, set := range a.analyticsItems {
		if strings.HasPrefix(k, strings.ToLower(component)+"|") {
			for id, item := range set {
				out[id] = item
			}
		}
	}
	return out
}

func findAnalyticsItem(set map[string]map[string]any, id, name string) (string, map[string]any) {
	if id != "" {
		if item, ok := set[id]; ok {
			return id, item
		}
		return "", nil
	}
	if name == "" {
		return "", nil
	}
	for k, item := range set {
		if stringOf(item["Name"]) == name {
			return k, item
		}
	}
	return "", nil
}

func (a *ARM) putAnalyticsItem(w http.ResponseWriter, r *http.Request, set map[string]map[string]any, scopePath string, override bool) {
	body := map[string]any{}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "InvalidRequestContent", err.Error())
		return
	}
	bad := func(msg string) { writeError(w, http.StatusBadRequest, "InvalidAnalyticsItem", msg) }
	name, typ := stringOf(body["Name"]), strings.ToLower(stringOf(body["Type"]))
	if name == "" {
		bad("An Analytics item has a Name.")
		return
	}
	switch typ {
	case "query", "function", "folder", "recent":
	default:
		bad("An Analytics item's Type is query, function, folder or recent.")
		return
	}
	if typ == "function" {
		props, _ := body["Properties"].(map[string]any)
		if stringOf(props["functionAlias"]) == "" {
			bad("A function has Properties.functionAlias.")
			return
		}
	}
	wantScope := "shared"
	if scopePath == "myanalyticsitems" {
		wantScope = "user"
	}
	if s := stringOf(body["Scope"]); s != "" && !strings.EqualFold(s, wantScope) {
		bad("An item under " + scopePath + " has Scope " + wantScope + ".")
		return
	}
	now := a.clock().UTC().Format("2006-01-02T15:04:05.0000000Z")
	id := stringOf(body["Id"])
	created := now
	if id != "" {
		old, ok := set[id]
		if !ok {
			writeError(w, http.StatusNotFound, "ItemNotFound", "The Analytics item "+id+" was not found.")
			return
		}
		created = stringOf(old["TimeCreated"])
	} else {
		for k, item := range set {
			if stringOf(item["Name"]) == name && strings.EqualFold(stringOf(item["Type"]), typ) {
				if !override {
					writeError(w, http.StatusConflict, "ItemAlreadyExists", "An Analytics item named "+name+" already exists.")
					return
				}
				id, created = k, stringOf(item["TimeCreated"])
			}
		}
		if id == "" {
			id = uuid.NewString()
		}
	}
	item := map[string]any{
		"Id": id, "Name": name, "Content": body["Content"], "Scope": wantScope, "Type": typ,
		"Version": "1.0", "TimeCreated": created, "TimeModified": now,
	}
	if props, ok := body["Properties"].(map[string]any); ok && len(props) > 0 {
		item["Properties"] = props
	}
	set[id] = item
	writeJSON(w, http.StatusOK, item)
}

// clock is Now, or time.Now.
func (a *ARM) clock() time.Time {
	if a.Now != nil {
		return a.Now()
	}
	return time.Now()
}
