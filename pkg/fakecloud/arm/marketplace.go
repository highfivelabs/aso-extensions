// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package arm

import (
	"net/http"
	"regexp"
	"strings"
)

// The terms of an Azure Marketplace image
// (Microsoft.MarketplaceOrdering/offerTypes/publishers/offers/plans/agreements,
// API 2021-01-01), as far as the fake models them, after the spec
// (specification/marketplaceordering, stable/2021-01-01, Agreements.json and
// its examples):
//
//   - GET returns the terms of any plan, accepted or not: a subscription has
//     them before anyone PUTs. The fake has a plan for every name.
//   - PUT takes the terms back with accepted; the signature must be the current
//     one (400), and publisher, product and plan the path's (400).
//   - There is no DELETE.
//
// What Azure answers to a wrong signature is not in the spec: the fake's 400
// is a guess.
var marketplaceTerms = regexp.MustCompile(`(?i)^/subscriptions/[^/]+/providers/microsoft\.marketplaceordering/offertypes/virtualmachine/publishers/([^/]+)/offers/([^/]+)/plans/([^/]+)/agreements/current$`)

// marketplaceSignature is the signature of every plan's terms.
const marketplaceSignature = "FAKETERMSSIGNATURE"

// addMarketplaceTerms puts a plan's terms in the store when id is a plan's
// and nobody has asked for them yet.
func (a *ARM) addMarketplaceTerms(id string) {
	m := marketplaceTerms.FindStringSubmatch(id)
	if m == nil {
		return
	}
	key := strings.ToLower(id)
	if _, ok := a.resources[key]; ok {
		return
	}
	a.resources[key] = &resource{"id": id, "name": m[3], "type": typeOf(id), "properties": map[string]any{
		"publisher": m[1], "product": m[2], "plan": m[3],
		"licenseTextLink":      "https://terms.example/license",
		"privacyPolicyLink":    "https://terms.example/privacy",
		"marketplaceTermsLink": "https://terms.example/marketplace",
		"retrieveDatetime":     "2026-01-01T00:00:00Z",
		"signature":            marketplaceSignature,
		"accepted":             false,
	}}
}

// checkMarketplaceTerms refuses a PUT that does not take back the current
// terms.
func checkMarketplaceTerms(id string, body map[string]any) (status int, code, message string) {
	m := marketplaceTerms.FindStringSubmatch(id)
	if m == nil {
		return 0, "", ""
	}
	props, _ := body["properties"].(map[string]any)
	for i, field := range []string{"publisher", "product", "plan"} {
		if got, _ := props[field].(string); !strings.EqualFold(got, m[i+1]) {
			return http.StatusBadRequest, "BadRequest", "The " + field + " is not the one in the path of " + id + "."
		}
	}
	if props["signature"] != marketplaceSignature {
		return http.StatusBadRequest, "BadRequest", "The signature is not that of the current terms of " + id + "."
	}
	return 0, "", ""
}
