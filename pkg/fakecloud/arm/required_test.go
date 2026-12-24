// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package arm

import (
	"net/http"
	"testing"
)

// An operation without a parameter it needs is refused, and the others of the
// same resource are not.
func TestRequiredParameters(t *testing.T) {
	a := New(func(string) bool { return true })
	rg := "/subscriptions/" + sub1 + "/resourceGroups/data"
	a.AddResource(rg)
	hub := rg + "/providers/Microsoft.CustomerInsights/hubs/h"
	a.AddResource(hub)
	view := hub + "/views/v"
	code, resp := do(t, a, http.MethodPut, view, `{"properties":{}}`)
	expect(t, "put a view", code, resp, http.StatusCreated)
	code, resp = do(t, a, http.MethodGet, view, ``)
	expect(t, "get a view of nobody", code, resp, http.StatusBadRequest)
	code, resp = do(t, a, http.MethodDelete, view, ``)
	expect(t, "delete a view of nobody", code, resp, http.StatusBadRequest)
	code, resp = do(t, a, http.MethodPut, rg+"/providers/Microsoft.VMwareCloudSimple/virtualMachines/m", `{}`)
	expect(t, "put a machine without Referer", code, resp, http.StatusBadRequest)
}
