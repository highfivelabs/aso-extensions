// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package customizations

import (
	"strings"
	"testing"

	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"

	"github.com/Azure/azure-service-operator/v2/pkg/genruntime/conditions"
	"github.com/Azure/azure-service-operator/v2/pkg/genruntime/core"

	v20250401 "github.com/highfivelabs/aso-extensions/apis/arm/resources/v20250401"
)

// The checker's cases (hN-M stands for a spec's hash): a first run, a resync
// or an operator restart after a run (the record ran this spec), a record pruned from the history
// (ASO keeps the last status), a spec change, a failed run, a retryable
// error at submission (the record still holds the generation before) and a
// run in progress.
func TestTemplateRunDecision(t *testing.T) {
	record := func(tag, state string) *v20250401.TemplateDeployment_STATUS {
		s := &v20250401.TemplateDeployment_STATUS{Tags: map[string]string{"team": "a"}}
		if tag != "" {
			s.Tags[SpecTag] = tag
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
		name   string
		status *v20250401.TemplateDeployment_STATUS
		hash   string
		want   runDecision
	}{
		{"never run", &v20250401.TemplateDeployment_STATUS{}, "h1-1", runProceed},
		{"no status", nil, "h1-1", runProceed},
		{"succeeded, same spec (resync, restart, pruned record)", record("h1-3", "Succeeded"), "h1-3", runPostpone},
		{"succeeded, spec changed", record("h1-3", "Succeeded"), "h1-4", runProceed},
		{"failed, same spec", record("h1-2", "Failed"), "h1-2", runHoldFailure},
		{"canceled, same spec", record("h1-2", "Canceled"), "h1-2", runHoldFailure},
		{"failed, spec changed", record("h1-2", "Failed"), "h1-3", runProceed},
		{"retryable error at submission: the record ran the spec before", record("h1-1", "Succeeded"), "h1-2", runProceed},
		{"a run of this spec in progress", record("h1-2", "Running"), "h1-2", runWait},
		{"no tag (a record made outside)", record("", "Succeeded"), "h1-1", runProceed},
		// An object made again with the same name over a record an earlier
		// object left (detach-on-delete, a migration): another spec runs, the
		// same spec does not.
		{"an earlier object's record, another spec", record("h0-1", "Succeeded"), "h1-1", runProceed},
		{"an earlier object's record, the same spec", record("h1-1", "Succeeded"), "h1-1", runPostpone},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := templateRunDecision(c.hash, c.status)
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

func TestExportOnPostpone(t *testing.T) {
	if !(&TemplateDeploymentExtension{}).ExportOnPostpone() {
		t.Fatal("a postponed reconcile must still write the outputs' ConfigMaps and Secrets")
	}
}

// The hash: the same for the same spec, whatever its operatorSpec; another
// for another template or another tag.
func TestSpecHash(t *testing.T) {
	spec := func(template string, tags map[string]string) *v20250401.TemplateDeployment_Spec {
		mode := v20250401.DeploymentMode("Incremental")
		return &v20250401.TemplateDeployment_Spec{AzureName: "d", Tags: tags,
			Properties: &v20250401.DeploymentProperties{Mode: &mode, Template: &apiextensionsv1.JSON{Raw: []byte(template)}}}
	}
	hash := func(s *v20250401.TemplateDeployment_Spec) string {
		h, err := SpecHash(s)
		if err != nil {
			t.Fatal(err)
		}
		return h
	}
	base := hash(spec(`{"resources":[]}`, map[string]string{"rerun": "1"}))
	if len(base) != 32 || base != hash(spec(`{"resources":[]}`, map[string]string{"rerun": "1"})) {
		t.Fatalf("hash %q: want 32 hex digits, the same each time", base)
	}
	withExport := spec(`{"resources":[]}`, map[string]string{"rerun": "1"})
	withExport.OperatorSpec = &v20250401.TemplateDeploymentOperatorSpec{ConfigMapExpressions: []*core.DestinationExpression{{Name: "o", Key: "k", Value: "self.x"}}}
	if hash(withExport) != base {
		t.Errorf("operatorSpec changed the hash: it says where outputs go, not what runs")
	}
	if hash(spec(`{"resources":[{}]}`, map[string]string{"rerun": "1"})) == base {
		t.Errorf("another template, the same hash")
	}
	if hash(spec(`{"resources":[]}`, map[string]string{"rerun": "2"})) == base {
		t.Errorf("another tag, the same hash: a tag could not run the template again")
	}
}
