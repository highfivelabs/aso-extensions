// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package arm

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
)

// Site Recovery network mappings
// (Microsoft.RecoveryServices/vaults/replicationFabrics/replicationNetworks/replicationNetworkMappings,
// API 2026-07-01), as far as the fake models them, after the spec
// (specification/recoveryservicessiterecovery, stable/2026-07-01,
// service.json and its examples) and Site Recovery's documentation of
// network mapping for Azure-to-Azure disaster recovery:
//
//   - The replication network is no resource: Azure discovers a fabric's
//     networks. An Azure fabric has one, azureNetwork; a mapping under any
//     other network of an Azure fabric is refused (404). Another fabric's
//     networks are not modelled (any name is taken).
//   - PUT: the fabric must exist (404); recoveryNetworkId must be a
//     virtual network that exists (400, 404); recoveryFabricName must name
//     another fabric of the same vault (404, 400); an AzureToAzure mapping
//     (fabricSpecificDetails.instanceType) names a primaryNetworkId that
//     exists (400, 404), and each network is in its fabric's region when
//     both say (400); a fabric maps a primary network to one recovery
//     fabric's network once (409). A mapping is never PUT again: a second
//     PUT is refused (409), so a reconciler that changes a mapping in place
//     shows. It is long-running (202 with an Azure-AsyncOperation at the
//     vault's replicationOperationStatus); the mapping is stored at once,
//     Paired, with the names and IDs Azure computes.
//   - DELETE is long-running (202); a fabric with mappings cannot be
//     deleted (400).
//
// Not modelled: PATCH (ReplicationNetworkMappings_Update), the VMM
// scenarios' networks, the networks list (replicationNetworks), the
// vault-wide mapping list, and Azure's exact error codes.
var (
	asrNetworkMapping = regexp.MustCompile(`(?i)^((/subscriptions/[^/]+/resourcegroups/[^/]+/providers/microsoft\.recoveryservices/vaults/[^/]+)/replicationfabrics/[^/]+)/replicationnetworks/([^/]+)/replicationnetworkmappings/[^/]+$`)
	asrFabricID       = regexp.MustCompile(`(?i)^(/subscriptions/[^/]+/resourcegroups/[^/]+/providers/microsoft\.recoveryservices/vaults/[^/]+)/replicationfabrics/[^/]+$`)
	virtualNetworkID  = regexp.MustCompile(`(?i)^/subscriptions/[^/]+/resourcegroups/[^/]+/providers/microsoft\.network/virtualnetworks/[^/]+$`)
)

// serveNetworkMapping answers what the fake models of network mappings; it
// reports whether path was one of those requests.
func (a *ARM) serveNetworkMapping(w http.ResponseWriter, r *http.Request, path string) bool {
	switch {
	case asrNetworkMapping.MatchString(path) && r.Method == http.MethodPut:
		a.putNetworkMapping(w, r, path, asrNetworkMapping.FindStringSubmatch(path))
	case asrNetworkMapping.MatchString(path) && r.Method == http.MethodDelete:
		key := strings.ToLower(path)
		if _, ok := a.resources[key]; !ok {
			w.WriteHeader(http.StatusNoContent)
			return true
		}
		delete(a.resources, key)
		a.replicationAccepted(w, r, asrNetworkMapping.FindStringSubmatch(path)[2])
	case asrFabricID.MatchString(path) && r.Method == http.MethodDelete:
		prefix := strings.ToLower(path) + "/replicationnetworks/"
		for k := range a.resources {
			if strings.HasPrefix(k, prefix) && asrNetworkMapping.MatchString(k) {
				writeError(w, http.StatusBadRequest, "FabricHasNetworkMappings", "The fabric "+path+" has network mappings; delete them first.")
				return true
			}
		}
		return false
	default:
		return false
	}
	return true
}

// replicationAccepted answers 202 with an operation at the vault's
// replicationOperationStatus, in progress for one poll.
func (a *ARM) replicationAccepted(w http.ResponseWriter, r *http.Request, vault string) {
	op := a.newBackupOperation()
	w.Header().Set("Azure-AsyncOperation", baseURL(r)+vault+"/replicationOperationStatus/"+op+"?api-version="+r.URL.Query().Get("api-version"))
	w.Header().Set("Retry-After", "1")
	w.WriteHeader(http.StatusAccepted)
}

func (a *ARM) fabricLocation(fabricID string) (location string, azure bool) {
	res, ok := a.resources[strings.ToLower(fabricID)]
	if !ok {
		return "", false
	}
	p, _ := (*res)["properties"].(map[string]any)
	c, _ := p["customDetails"].(map[string]any)
	t, _ := c["instanceType"].(string)
	location, _ = c["location"].(string)
	return location, strings.EqualFold(t, "Azure")
}

func (a *ARM) locationOf(id string) string {
	if res, ok := a.resources[strings.ToLower(id)]; ok {
		l, _ := (*res)["location"].(string)
		return l
	}
	return ""
}

func (a *ARM) putNetworkMapping(w http.ResponseWriter, r *http.Request, id string, m []string) {
	fabric, vault, network := m[1], m[2], m[3]
	if !a.exists(fabric) {
		writeError(w, http.StatusNotFound, "ParentResourceNotFound", "The fabric "+fabric+" was not found.")
		return
	}
	primaryLocation, azure := a.fabricLocation(fabric)
	if azure && !strings.EqualFold(network, "azureNetwork") {
		writeError(w, http.StatusNotFound, "NetworkNotFound", "An Azure fabric has one replication network, azureNetwork, not "+network+".")
		return
	}
	key := strings.ToLower(id)
	if _, ok := a.resources[key]; ok {
		writeError(w, http.StatusConflict, "NetworkMappingAlreadyExists", "The network mapping "+id+" exists; a mapping is not made twice (delete it first).")
		return
	}
	body := map[string]any{}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "InvalidRequestContent", err.Error())
		return
	}
	props, _ := body["properties"].(map[string]any)
	str := func(m map[string]any, k string) string { s, _ := m[k].(string); return s }
	recoveryNetwork := str(props, "recoveryNetworkId")
	if !virtualNetworkID.MatchString(recoveryNetwork) {
		writeError(w, http.StatusBadRequest, "InvalidRecoveryNetwork", "recoveryNetworkId "+recoveryNetwork+" is not a virtual network.")
		return
	}
	if !a.exists(recoveryNetwork) {
		writeError(w, http.StatusNotFound, "ResourceNotFound", "The recovery network "+recoveryNetwork+" was not found.")
		return
	}
	recoveryFabricName := str(props, "recoveryFabricName")
	recoveryFabric := vault + "/replicationFabrics/" + recoveryFabricName
	if recoveryFabricName == "" || !a.exists(recoveryFabric) {
		writeError(w, http.StatusNotFound, "FabricNotFound", "The recovery fabric "+recoveryFabricName+" is not a fabric of the vault.")
		return
	}
	if strings.EqualFold(recoveryFabric, fabric) {
		writeError(w, http.StatusBadRequest, "SameSourceAndRecoveryFabric", "A network mapping's recovery fabric is another fabric than its own.")
		return
	}
	recoveryLocation, _ := a.fabricLocation(recoveryFabric)
	details, _ := props["fabricSpecificDetails"].(map[string]any)
	instanceType := str(details, "instanceType")
	primaryNetwork := str(details, "primaryNetworkId")
	settings := map[string]any{"instanceType": instanceType}
	if strings.EqualFold(instanceType, "AzureToAzure") {
		if !virtualNetworkID.MatchString(primaryNetwork) {
			writeError(w, http.StatusBadRequest, "InvalidPrimaryNetwork", "An AzureToAzure mapping names its primary virtual network (fabricSpecificDetails.primaryNetworkId), not "+primaryNetwork+".")
			return
		}
		if !a.exists(primaryNetwork) {
			writeError(w, http.StatusNotFound, "ResourceNotFound", "The primary network "+primaryNetwork+" was not found.")
			return
		}
		for _, c := range []struct{ net, fabricLoc, what string }{{primaryNetwork, primaryLocation, "primary"}, {recoveryNetwork, recoveryLocation, "recovery"}} {
			if l := a.locationOf(c.net); l != "" && c.fabricLoc != "" && !strings.EqualFold(normalRegion(l), normalRegion(c.fabricLoc)) {
				writeError(w, http.StatusBadRequest, "NetworkNotInFabricRegion", "The "+c.what+" network "+c.net+" is in "+l+", not in its fabric's region "+c.fabricLoc+".")
				return
			}
		}
		settings["primaryFabricLocation"] = primaryLocation
		settings["recoveryFabricLocation"] = recoveryLocation
		prefix := strings.ToLower(fabric) + "/replicationnetworks/"
		for k, res := range a.resources {
			if !strings.HasPrefix(k, prefix) || !asrNetworkMapping.MatchString(k) {
				continue
			}
			p, _ := (*res)["properties"].(map[string]any)
			if strings.EqualFold(str(p, "primaryNetworkId"), primaryNetwork) && strings.EqualFold(str(p, "recoveryFabricArmId"), recoveryFabric) {
				writeError(w, http.StatusConflict, "NetworkAlreadyMapped", "The network "+primaryNetwork+" is mapped to "+recoveryFabricName+" already ("+k+").")
				return
			}
		}
	}
	stored := map[string]any{
		"state":                       "Paired",
		"primaryNetworkId":            primaryNetwork,
		"primaryNetworkFriendlyName":  lastSegment(primaryNetwork),
		"primaryFabricFriendlyName":   lastSegment(fabric),
		"recoveryNetworkId":           recoveryNetwork,
		"recoveryNetworkFriendlyName": lastSegment(recoveryNetwork),
		"recoveryFabricArmId":         recoveryFabric,
		"recoveryFabricFriendlyName":  recoveryFabricName,
		"fabricSpecificSettings":      settings,
	}
	item := resource{"id": id, "name": lastSegment(id), "type": typeOf(id), "properties": stored}
	a.setSystemData(key, item)
	a.resources[key] = &item
	a.replicationAccepted(w, r, vault)
}

// normalRegion is a region's name without spaces, in lower case ("East US"
// is eastus).
func normalRegion(l string) string { return strings.ToLower(strings.ReplaceAll(l, " ", "")) }
