// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package arm

import (
	"maps"
	"regexp"
)

// Azure Virtual Desktop scaling plans (Microsoft.DesktopVirtualization, API
// 2025-10-10). A plan's body lists its pooled schedules ("List of
// ScalingPlanPooledSchedule definitions"), each of which is a resource of
// its own at pooledSchedules/{name}. The fake keeps the two as one, as an
// ExpressRoute circuit's peerings (expressroute.go): a GET renders the list
// from the children, and a PUT of the plan makes the children what its list
// says: one the list leaves out goes, and one it changes changes. The spec does not say what a
// PUT without the list does; this is the reading that loses data, so the
// operator is held to it. A listed schedule is flat (its name beside its
// settings), where the resource has them under properties.
var scalingPlanType = regexp.MustCompile(`(?i)^/subscriptions/[^/]+/resourcegroups/[^/]+/providers/microsoft\.desktopvirtualization/scalingplans/[^/]+$`)

func init() {
	erChildLists[scalingPlanType] = []string{"schedules"}
	childSegment[scalingPlanType] = map[string]string{"schedules": "pooledSchedules"}
}

// flatItems is whether a parent's list holds its children without properties: a
// scaling plan's schedules and a private Traffic Manager profile's endpoints.
func flatItems(parent string) bool {
	return scalingPlanType.MatchString(parent) || privateTMProfile.MatchString(parent)
}

// listedChild is a child as its parent's list shows it.
func listedChild(parent string, child resource) map[string]any {
	if !flatItems(parent) {
		return child
	}
	props, _ := child["properties"].(map[string]any)
	out := maps.Clone(props)
	if out == nil {
		out = map[string]any{}
	}
	out["name"] = child["name"]
	return out
}

// childResource is the resource an item of its parent's list makes.
func childResource(parent string, item map[string]any) resource {
	if !flatItems(parent) {
		return maps.Clone(item)
	}
	props := maps.Clone(item)
	delete(props, "name")
	return resource{"properties": props}
}
