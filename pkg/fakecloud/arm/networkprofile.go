// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package arm

import (
	"net/http"
	"regexp"
	"strings"
)

// Network profiles (Microsoft.Network, API 2026-03-01; Upjet gap row 1 in
// docs/plan.md), as far as the fake models them, from the spec and Azure
// Container Instances' documentation of a container group in a virtual
// network:
//
//   - each container network interface configuration has a name, unique in
//     the profile, and at least one IP configuration (400);
//   - each IP configuration has a name, unique in its configuration, and a
//     subnet (400) that exists (404, as for any missing reference).
//
// Not modelled: the subnet's delegation to
// Microsoft.ContainerInstance/containerGroups (the fake keeps no subnet
// bodies), container network interfaces being made when a container group
// uses the profile, a profile in use refusing its delete, and the error
// codes (the fake's own).
var networkProfileType = regexp.MustCompile(`(?i)/providers/microsoft\.network/networkprofiles/[^/]+$`)

// checkNetworkProfile refuses a network profile the rules above do not
// allow; code is "" when it is allowed or id is not a profile.
func (a *ARM) checkNetworkProfile(id string, body map[string]any) (status int, code, message string) {
	if !networkProfileType.MatchString(id) {
		return 0, "", ""
	}
	bad := func(msg string) (int, string, string) {
		return http.StatusBadRequest, "InvalidNetworkProfile", msg
	}
	props, _ := body["properties"].(map[string]any)
	configs, _ := props["containerNetworkInterfaceConfigurations"].([]any)
	seen := map[string]bool{}
	for _, c := range configs {
		config, _ := c.(map[string]any)
		name := strings.ToLower(stringOf(config["name"]))
		if name == "" || seen[name] {
			return bad("Each container network interface configuration has a name, unique in the profile.")
		}
		seen[name] = true
		cp, _ := config["properties"].(map[string]any)
		ipConfigs, _ := cp["ipConfigurations"].([]any)
		if len(ipConfigs) == 0 {
			return bad("The container network interface configuration " + name + " has at least one IP configuration.")
		}
		ipSeen := map[string]bool{}
		for _, ic := range ipConfigs {
			ipConfig, _ := ic.(map[string]any)
			ipName := strings.ToLower(stringOf(ipConfig["name"]))
			if ipName == "" || ipSeen[ipName] {
				return bad("Each IP configuration of " + name + " has a name, unique in the configuration.")
			}
			ipSeen[ipName] = true
			ip, _ := ipConfig["properties"].(map[string]any)
			subnet, _ := ip["subnet"].(map[string]any)
			subnetID := stringOf(subnet["id"])
			if subnetID == "" {
				return bad("The IP configuration " + ipName + " of " + name + " names a subnet.")
			}
			if !a.exists(subnetID) {
				return http.StatusNotFound, "SubnetNotFound", "The subnet " + subnetID + " was not found."
			}
		}
	}
	return 0, "", ""
}
