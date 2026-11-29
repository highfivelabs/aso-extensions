// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package customizations

import (
	"strings"
	"testing"

	"github.com/Azure/azure-service-operator/v2/pkg/genruntime/conditions"

	v20250401 "github.com/highfivelabs/aso-extensions/apis/arm/resources/v20250401"
)

// The checker's cases: a first run, a resync or an operator restart after a
// run (the record ran this generation), a record pruned from the history
// (ASO keeps the last status), a spec change, a failed run, a retryable
// error at submission (the record still holds the generation before) and a
// run in progress.
func TestTemplateRunDecision(t *testing.T) {
	record := func(tag, state string) *v20250401.TemplateDeployment_STATUS {
		s := &v20250401.TemplateDeployment_STATUS{Tags: map[string]string{"team": "a"}}
		if tag != "" {
			s.Tags[GenerationTag] = tag
		}
		if state != "" {
			ps := v20250401.ProvisioningState_STATUS(state)
			code, message := "DeploymentFailed", "a resource failed"
			s.Properties = &v20250401.DeploymentPropertiesExtended_STATUS{ProvisioningState: &ps,
				Error: &v20250401.ErrorResponse_STATUS{Code: &code, Message: &message}}
		}
		return s
	}
	cases := []struct {
		name       string
		status     *v20250401.TemplateDeployment_STATUS
		generation int64
		want       runDecision
	}{
		{"never run", &v20250401.TemplateDeployment_STATUS{}, 1, runProceed},
		{"no status", nil, 1, runProceed},
		{"succeeded, same generation (resync, restart, pruned record)", record("3", "Succeeded"), 3, runPostpone},
		{"succeeded, spec changed", record("3", "Succeeded"), 4, runProceed},
		{"failed, same generation", record("2", "Failed"), 2, runHoldFailure},
		{"canceled, same generation", record("2", "Canceled"), 2, runHoldFailure},
		{"failed, spec changed", record("2", "Failed"), 3, runProceed},
		{"retryable error at submission: the record ran the generation before", record("1", "Succeeded"), 2, runProceed},
		{"a run of this generation in progress", record("2", "Running"), 2, runWait},
		{"no tag (a record made outside)", record("", "Succeeded"), 1, runProceed},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := templateRunDecision(c.generation, c.status)
			if got != c.want {
				t.Fatalf("decision %v, want %v", got, c.want)
			}
			if (got == runHoldFailure) != (err != nil) {
				t.Fatalf("error %v with decision %v", err, got)
			}
			if err != nil {
				impacting, ok := conditions.AsReadyConditionImpactingError(err)
				if !ok || impacting.Severity != conditions.ConditionSeverityError || impacting.Reason != "DeploymentFailed" ||
					!strings.Contains(impacting.Cause().Error(), heldFailure) || !strings.Contains(impacting.Cause().Error(), "a resource failed") {
					t.Fatalf("error %#v: want a fatal Ready error with the run's code and message", err)
				}
			}
		})
	}
}

func TestIsFailedRun(t *testing.T) {
	for code, want := range map[string]bool{
		"DeploymentFailed": true, "InvalidTemplate": true, "InvalidTemplateDeployment": true,
		"InvalidDeploymentParameterValue": true,
		"DeploymentActive":                false, "TooManyRequests": false, "Conflict": false, "AnotherOperationInProgress": false,
	} {
		if got := isFailedRun(code); got != want {
			t.Errorf("isFailedRun(%q) = %v, want %v", code, got, want)
		}
	}
}
