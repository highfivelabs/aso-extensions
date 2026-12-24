// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package arm

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
)

// An App Service app's (or slot's) app settings and connection strings
// (Microsoft.Web sites/config/appsettings, .../connectionstrings, the same
// under sites/slots), as the 2026-07-15 spec describes them: a PUT replaces
// the whole set, a POST .../list reads it back (locks are not applied to
// either), and there is neither a GET
// nor a DELETE (405 here; the spec has none). The app must exist. An app
// whose section was never PUT lists an empty set, as Azure's does for a new
// app. A connection string's type must be one the spec names. The section is
// kept under the app and goes when the app is deleted.
//
// Not modelled: the settings a Site's (or slot's) PUT carries in
// siteConfig.appSettings and siteConfig.connectionStrings, which Azure
// writes to the same sections; here the Site keeps its body and the
// sections are separate.
//
// A static web app's app settings (staticSites/config/appsettings, and the
// same under a build) are the same but for the read, which is a POST
// .../listAppSettings beside the section. A build is no resource here: Azure
// makes one for a pull request, so any name will do.
var webConfigPath = regexp.MustCompile(`(?i)^(/subscriptions/[^/]+/resourceGroups/[^/]+/providers/Microsoft\.Web/sites/[^/]+(?:/slots/[^/]+)?)/config/(appsettings|connectionstrings)(/list)?$`)

var (
	staticSiteConfigPath = regexp.MustCompile(`(?i)^((/subscriptions/[^/]+/resourceGroups/[^/]+/providers/Microsoft\.Web/staticSites/[^/]+)(?:/builds/[^/]+)?)/config/(appsettings)$`)
	staticSiteListPath   = regexp.MustCompile(`(?i)^((/subscriptions/[^/]+/resourceGroups/[^/]+/providers/Microsoft\.Web/staticSites/[^/]+)(?:/builds/[^/]+)?)/listAppSettings$`)
)

// webSection is a request for a section: the app it belongs to, what the
// section is under (the app, or a static web app's build), and whether the
// request reads it.
type webSection struct {
	app, scope, name string
	list             bool
}

func webSectionOf(path string) (webSection, bool) {
	if m := webConfigPath.FindStringSubmatch(path); m != nil {
		return webSection{app: m[1], scope: m[1], name: strings.ToLower(m[2]), list: m[3] != ""}, true
	}
	if m := staticSiteConfigPath.FindStringSubmatch(path); m != nil {
		return webSection{app: m[2], scope: m[1], name: "appsettings"}, true
	}
	if m := staticSiteListPath.FindStringSubmatch(path); m != nil {
		return webSection{app: m[2], scope: m[1], name: "appsettings", list: true}, true
	}
	return webSection{}, false
}

// connectionStringTypes are ConnectionStringType's values (2026-07-15).
var connectionStringTypes = map[string]bool{
	"MySql": true, "SQLServer": true, "SQLAzure": true, "Custom": true, "NotificationHub": true,
	"ServiceBus": true, "EventHub": true, "ApiHub": true, "DocDb": true, "RedisCache": true, "PostgreSQL": true,
}

// serveWebConfig serves the sections; false when path is none of them.
func (a *ARM) serveWebConfig(w http.ResponseWriter, r *http.Request, path string) bool {
	s, ok := webSectionOf(path)
	if !ok {
		return false
	}
	app, section, list := s.app, s.name, s.list
	id := s.scope + "/config/" + section
	key := strings.ToLower(id)
	if !a.exists(app) {
		writeError(w, http.StatusNotFound, "ResourceNotFound", "The resource "+app+" was not found.")
		return true
	}
	switch {
	case list && r.Method == http.MethodPost:
		props := map[string]any{}
		if res, ok := a.resources[key]; ok {
			props, _ = (*res)["properties"].(map[string]any)
		}
		writeJSON(w, http.StatusOK, webConfigBody(id, props))
	case !list && r.Method == http.MethodPut:
		var body struct {
			Properties map[string]any `json:"properties"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "InvalidRequestContent", err.Error())
			return true
		}
		if body.Properties == nil {
			body.Properties = map[string]any{}
		}
		if msg := checkWebConfig(section, body.Properties); msg != "" {
			writeError(w, http.StatusBadRequest, "BadRequest", msg)
			return true
		}
		res := resource(webConfigBody(id, body.Properties))
		a.resources[key] = &res
		writeJSON(w, http.StatusOK, res)
	default:
		writeError(w, http.StatusMethodNotAllowed, "MethodNotAllowed",
			"The requested resource does not support http method '"+r.Method+"'.")
	}
	return true
}

// checkWebConfig is "" when the section's properties are what the spec
// allows: strings for app settings, a value and a known type for each
// connection string.
func checkWebConfig(section string, props map[string]any) string {
	for name, v := range props {
		if section == "appsettings" {
			if _, ok := v.(string); !ok {
				return "The value of app setting " + name + " must be a string."
			}
			continue
		}
		cs, ok := v.(map[string]any)
		if !ok {
			return "Connection string " + name + " must be an object with a value and a type."
		}
		if _, ok := cs["value"].(string); !ok {
			return "Connection string " + name + " has no value."
		}
		if t, _ := cs["type"].(string); !connectionStringTypes[t] {
			return "Connection string " + name + " has an unknown type."
		}
	}
	return ""
}

func webConfigBody(id string, props map[string]any) map[string]any {
	return map[string]any{
		"id":         id,
		"name":       lastSegment(id),
		"type":       webConfigType(id),
		"properties": props,
	}
}

// webConfigType is the section's type, which says what it is under.
func webConfigType(id string) string {
	lower := strings.ToLower(id)
	switch {
	case strings.Contains(lower, "/slots/"):
		return "Microsoft.Web/sites/slots/config"
	case strings.Contains(lower, "/staticsites/") && strings.Contains(lower, "/builds/"):
		return "Microsoft.Web/staticSites/builds/config"
	case strings.Contains(lower, "/staticsites/"):
		return "Microsoft.Web/staticSites/config"
	}
	return "Microsoft.Web/sites/config"
}
