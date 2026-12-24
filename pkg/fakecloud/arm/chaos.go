// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package arm

import (
	"net/http"
	"regexp"
)

// chaosTarget is a Chaos Studio target. Azure's spec requires its
// properties, which are empty for a service-direct one; that Azure refuses a
// PUT without them is the reading that would break a user, not one seen live.
var chaosTarget = regexp.MustCompile(`(?i)/providers/microsoft\.chaos/targets/[^/]+$`)

func checkChaos(id string, body map[string]any) (status int, code, message string) {
	if _, ok := body["properties"].(map[string]any); chaosTarget.MatchString(id) && !ok {
		return http.StatusBadRequest, "BadRequest", "A target needs its properties, even empty."
	}
	return 0, "", ""
}
