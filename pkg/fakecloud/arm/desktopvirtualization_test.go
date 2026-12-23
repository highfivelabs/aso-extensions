// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package arm

import (
	"net/http"
	"strings"
	"testing"
)

// A scaling plan and its pooled schedules are one thing seen two ways.
func TestScalingPlanSchedules(t *testing.T) {
	a := New(func(string) bool { return true })
	rg := "/subscriptions/" + sub1 + "/resourceGroups/avd"
	a.AddResource(rg)
	plan := rg + "/providers/Microsoft.DesktopVirtualization/scalingPlans/p"
	put := func(what, path, body string, want int) {
		t.Helper()
		code, resp := do(t, a, http.MethodPut, path, body)
		expect(t, what, code, resp, want)
	}
	put("a plan with a schedule", plan, `{"location":"westus","properties":{"schedules":[{"name":"listed","daysOfWeek":["Monday"]}]}}`, http.StatusCreated)
	if !a.HasResource(plan + "/pooledSchedules/listed") {
		t.Fatal("a listed schedule is not a resource")
	}
	put("a schedule of its own", plan+"/pooledSchedules/own", `{"properties":{"daysOfWeek":["Friday"]}}`, http.StatusCreated)
	_, got := do(t, a, http.MethodGet, plan, "")
	for _, want := range []string{`"name":"listed"`, `"name":"own"`, `"daysOfWeek":["Friday"]`} {
		if !strings.Contains(got, want) {
			t.Fatalf("the plan does not list %s: %s", want, got)
		}
	}
	put("the plan with a schedule changed", plan, `{"location":"westus","properties":{"schedules":[{"name":"listed","daysOfWeek":["Tuesday"]},{"name":"own","daysOfWeek":["Friday"]}]}}`, http.StatusOK)
	if _, got := do(t, a, http.MethodGet, plan+"/pooledSchedules/listed", ""); !strings.Contains(got, `"daysOfWeek":["Tuesday"]`) {
		t.Fatalf("the schedule did not change with the plan's list: %s", got)
	}
	put("the plan without its schedules", plan, `{"location":"westus","properties":{}}`, http.StatusOK)
	if a.HasResource(plan+"/pooledSchedules/own") || a.HasResource(plan+"/pooledSchedules/listed") {
		t.Fatal("a schedule the plan leaves out is still there")
	}
}
