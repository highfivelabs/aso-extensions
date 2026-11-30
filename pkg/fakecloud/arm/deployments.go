// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package arm

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Template deployments (Microsoft.Resources/deployments, API 2025-04-01), as
// far as the fake models them. Every PUT is a run of the template, as in
// Azure, and the fake counts the runs of each deployment (DeploymentRuns):
//
//   - properties and properties.mode (Incremental or Complete) are required,
//     and so is exactly one of template and templateLink (400
//     InvalidRequestContent);
//   - a deployment away from a resource group (a subscription, a management
//     group, the tenant) needs a location (400 LocationRequired), and only a
//     resource group's deployment may use mode Complete (400
//     InvalidDeploymentMode);
//   - templateLink.id names a template spec version that exists (404
//     TemplateSpecNotFound), whose mainTemplate is the template run; a
//     templateLink.uri is not fetched (the run makes nothing);
//   - the run makes each resource of the template whose type and name are
//     literal (not "[...]" expressions), at the deployment's scope (a
//     resource group's resources, or a subscription's resource groups), with
//     its location, tags and properties; a resource whose parent is not
//     there fails the run: the record is kept with provisioningState Failed
//     and the PUT is refused with 400 DeploymentFailed (Azure accepts the PUT
//     and reports the failure through the long-running operation);
//   - the record keeps outputs (each of the template's outputs whose value
//     is literal), outputResources (what the run made), templateHash,
//     timestamp, a correlationId numbering the run, and not the template
//     (Azure returns no inline template);
//   - mode Complete deletes every other top-level resource in the resource
//     group (not deployments, not the group);
//   - DELETE removes the record only, never what a run made.
//
// Not modelled: the template language (expressions, parameters' use,
// copy loops, conditions, nested and linked templates), what-if and
// validation, parameters' types and Key Vault references (kept as sent),
// the history limit of 800 per scope, onErrorDeployment, a deployment's
// identity, and the error codes other than DeploymentFailed and
// LocationRequired (this fake's own).
var deploymentID = regexp.MustCompile(`(?i)^(.*)/providers/microsoft\.resources/deployments/([^/]+)$`)

var templateSpecVersionID = regexp.MustCompile(`(?i)^/subscriptions/[^/]+/resourcegroups/[^/]+/providers/microsoft\.resources/templatespecs/[^/]+/versions/[^/]+$`)

// DeploymentRuns is how many times the deployment id has run its template
// (a PUT that reached the run, whatever its outcome).
func (a *ARM) DeploymentRuns(id string) int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.deploymentRuns[strings.ToLower(id)]
}

// SetDeploymentOutput sets the output name of the deployment id's record to
// value without a run (for tests: a record that changed after its run, such
// as one whose outputs a test reads only later). It is false when id holds
// no record.
func (a *ARM) SetDeploymentOutput(id, name string, value any) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	res, ok := a.resources[strings.ToLower(id)]
	if !ok || !deploymentID.MatchString(id) {
		return false
	}
	props, _ := (*res)["properties"].(map[string]any)
	if props == nil {
		props = map[string]any{}
		(*res)["properties"] = props
	}
	outputs, _ := props["outputs"].(map[string]any)
	if outputs == nil {
		outputs = map[string]any{}
		props["outputs"] = outputs
	}
	outputs[name] = map[string]any{"type": "String", "value": value}
	return true
}

// checkDeployment runs a deployment's template, or refuses it; code is ""
// when id is no deployment or its run succeeded, and body is then the record
// to keep.
func (a *ARM) checkDeployment(id string, body map[string]any) (status int, code, message string) {
	m := deploymentID.FindStringSubmatch(id)
	if m == nil {
		return 0, "", ""
	}
	scope := m[1]
	atGroup := resourceGroupScope.MatchString(scope)
	props, _ := body["properties"].(map[string]any)
	if props == nil {
		return http.StatusBadRequest, "InvalidRequestContent", "A deployment needs properties."
	}
	mode, _ := props["mode"].(string)
	if !strings.EqualFold(mode, "Incremental") && !strings.EqualFold(mode, "Complete") {
		return http.StatusBadRequest, "InvalidRequestContent", "A deployment's mode is Incremental or Complete."
	}
	if strings.EqualFold(mode, "Complete") && !atGroup {
		return http.StatusBadRequest, "InvalidDeploymentMode", "Only a resource group's deployment may use mode Complete."
	}
	if loc, _ := body["location"].(string); loc == "" && !atGroup {
		return http.StatusBadRequest, "LocationRequired", "A deployment at " + scopeName(scope) + " needs a location."
	}
	inline, hasInline := props["template"]
	link, _ := props["templateLink"].(map[string]any)
	if hasInline == (link != nil) {
		return http.StatusBadRequest, "InvalidRequestContent", "A deployment gives exactly one of template and templateLink."
	}
	template, _ := inline.(map[string]any)
	if s, ok := inline.(string); ok {
		_ = json.Unmarshal([]byte(s), &template)
	}
	if link != nil {
		if specID, _ := link["id"].(string); specID != "" {
			spec, ok := a.resources[strings.ToLower(specID)]
			if !ok || !templateSpecVersionID.MatchString(specID) {
				return http.StatusNotFound, "TemplateSpecNotFound", "The template spec version " + specID + " was not found."
			}
			specProps, _ := (*spec)["properties"].(map[string]any)
			template, _ = specProps["mainTemplate"].(map[string]any)
		}
	}

	key := strings.ToLower(id)
	if a.deploymentRuns == nil {
		a.deploymentRuns = map[string]int{}
	}
	a.deploymentRuns[key]++
	run := a.deploymentRuns[key]

	delete(props, "template")
	props["templateHash"] = templateHash(template)
	props["correlationId"] = "00000000-0000-0000-0000-" + strconv.FormatInt(int64(run), 10)
	now := time.Now
	if a.Now != nil {
		now = a.Now
	}
	props["timestamp"] = now().UTC().Format(time.RFC3339)

	made, failure := a.runTemplate(scope, template)
	outputResources := make([]any, 0, len(made))
	for _, r := range made {
		outputResources = append(outputResources, map[string]any{"id": r})
	}
	props["outputResources"] = outputResources
	if failure != "" {
		props["provisioningState"] = "Failed"
		props["error"] = map[string]any{"code": "DeploymentFailed", "message": failure}
		a.setSystemData(key, body)
		record := resource(body)
		a.resources[key] = &record
		return http.StatusBadRequest, "DeploymentFailed", "At least one resource deployment operation failed: " + failure
	}
	if outputs := literalOutputs(template); len(outputs) > 0 {
		props["outputs"] = outputs
	}
	if strings.EqualFold(mode, "Complete") {
		a.completeMode(scope, made)
	}
	return 0, "", ""
}

// runTemplate makes the template's literal resources at scope, and returns
// their IDs, or why the run failed.
func (a *ARM) runTemplate(scope string, template map[string]any) (made []string, failure string) {
	resources, _ := template["resources"].([]any)
	for _, item := range resources {
		r, _ := item.(map[string]any)
		typ, _ := r["type"].(string)
		name, _ := r["name"].(string)
		if typ == "" || name == "" || strings.HasPrefix(typ, "[") || strings.HasPrefix(name, "[") {
			continue
		}
		rid, ok := templateResourceID(scope, typ, name)
		if !ok {
			return made, "the resource " + typ + " " + name + " cannot be deployed at " + scopeName(scope)
		}
		if parent := parentOf(rid); parent != "" && !a.exists(parent) {
			return made, "the parent resource " + parent + " of " + rid + " was not found"
		}
		res := resource{"id": rid, "name": lastSegment(rid), "type": typeOf(rid)}
		for _, k := range []string{"location", "tags", "properties", "sku", "kind"} {
			if v, ok := r[k]; ok {
				res[k] = v
			}
		}
		props, _ := res["properties"].(map[string]any)
		if props == nil {
			props = map[string]any{}
		}
		props["provisioningState"] = "Succeeded"
		res["properties"] = props
		rkey := strings.ToLower(rid)
		a.setSystemData(rkey, res)
		a.resources[rkey] = &res
		made = append(made, rid)
	}
	return made, ""
}

// templateResourceID is the ID of a template's resource of type typ
// (Namespace/type[/child...]) and name (name[/child...]) at scope: under the
// resource group's providers, or a subscription's resource group.
func templateResourceID(scope, typ, name string) (string, bool) {
	types := strings.Split(typ, "/")
	names := strings.Split(name, "/")
	if len(types) < 2 || len(names) != len(types)-1 {
		return "", false
	}
	if strings.EqualFold(typ, "Microsoft.Resources/resourceGroups") {
		if !subscriptionScope.MatchString(scope) {
			return "", false
		}
		return scope + "/resourceGroups/" + name, true
	}
	if !resourceGroupScope.MatchString(scope) {
		return "", false
	}
	id := scope + "/providers/" + types[0]
	for i, n := range names {
		id += "/" + types[i+1] + "/" + n
	}
	return id, true
}

// completeMode deletes every top-level resource in the resource group scope
// that the run did not make (Azure's Complete mode), with what is under it.
func (a *ARM) completeMode(scope string, made []string) {
	keep := map[string]bool{}
	for _, id := range made {
		keep[strings.ToLower(id)] = true
	}
	prefix := strings.ToLower(scope) + "/providers/"
	var gone []string
	for key := range a.resources {
		if !strings.HasPrefix(key, prefix) || keep[key] {
			continue
		}
		parts := strings.Split(key[len(prefix):], "/")
		if len(parts) != 3 || strings.EqualFold(parts[0]+"/"+parts[1], "microsoft.resources/deployments") {
			continue
		}
		gone = append(gone, key)
	}
	for _, g := range gone {
		for k := range a.resources {
			if within(k, g) {
				delete(a.resources, k)
			}
		}
	}
}

// literalOutputs is the template's outputs whose value is not an expression,
// as Azure returns them ({name: {type, value}}).
func literalOutputs(template map[string]any) map[string]any {
	outputs, _ := template["outputs"].(map[string]any)
	result := map[string]any{}
	names := make([]string, 0, len(outputs))
	for n := range outputs {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		o, _ := outputs[n].(map[string]any)
		v, ok := o["value"]
		if s, isString := v.(string); !ok || (isString && strings.HasPrefix(s, "[")) {
			continue
		}
		typ, _ := o["type"].(string)
		if strings.HasPrefix(strings.ToLower(typ), "secure") {
			continue // Azure never returns a secure output
		}
		result[n] = map[string]any{"type": typ, "value": v}
	}
	return result
}

func templateHash(template map[string]any) string {
	b, _ := json.Marshal(template)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:8])
}

func scopeName(scope string) string {
	if scope == "" {
		return "the tenant"
	}
	return scope
}
