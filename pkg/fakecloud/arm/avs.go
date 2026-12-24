// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package arm

import (
	"regexp"
	"strings"
)

// Azure VMware Solution. A private cloud has one workload network, default,
// which is no resource a PUT makes; Azure makes the key of an ExpressRoute
// authorization and of an HCX site, keeps it across PUTs and returns it.
//
// Not modelled: passwords, what a cluster's hosts may be, and the error
// codes.
var (
	avsWorkloadNetwork = regexp.MustCompile(`(?i)^(.+/providers/microsoft\.avs/privateclouds/[^/]+)/workloadnetworks/default$`)
	avsAuthorization   = regexp.MustCompile(`(?i)/providers/microsoft\.avs/privateclouds/[^/]+/authorizations/[^/]+$`)
	avsHcxSite         = regexp.MustCompile(`(?i)/providers/microsoft\.avs/privateclouds/[^/]+/hcxenterprisesites/[^/]+$`)
)

// makeAVSKeys puts the key Azure makes in the body of an authorization or an
// HCX site: the one it has, or a new one.
func (a *ARM) makeAVSKeys(id string, body map[string]any) {
	var name string
	switch {
	case avsAuthorization.MatchString(id):
		name = "expressRouteAuthorizationKey"
	case avsHcxSite.MatchString(id):
		name = "activationKey"
	default:
		return
	}
	var old map[string]any
	if r, ok := a.resources[strings.ToLower(id)]; ok {
		old, _ = (*r)["properties"].(map[string]any)
	}
	props, ok := body["properties"].(map[string]any)
	if !ok {
		props = map[string]any{}
		body["properties"] = props
	}
	props[name] = keep(old, name)
}
