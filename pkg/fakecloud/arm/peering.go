// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package arm

import (
	"regexp"
	"strings"
)

// Azure Peering Service. Azure makes the key of an ASN or a prefix a provider
// registers on a peering, keeps it across PUTs and returns it; the provider
// gives it to its customer.
//
// Not modelled: the validation of a prefix, sessions, and the error codes.
var peeringRegistered = regexp.MustCompile(`(?i)/providers/microsoft\.peering/peerings/[^/]+/registered(asns|prefixes)/[^/]+$`)

// makePeeringKeys puts the key Azure makes in the body of a registered ASN or
// prefix: the one it has, or a new one.
func (a *ARM) makePeeringKeys(id string, body map[string]any) {
	if !peeringRegistered.MatchString(id) {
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
	props["peeringServicePrefixKey"] = keep(old, "peeringServicePrefixKey")
}
