// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

// Kept in generator/_extensions and copied into apis/arm by
// hack/generate-arm.sh, which deletes apis/arm on every run.

package customizations

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/go-logr/logr"
	"github.com/rotisserie/eris"

	"github.com/Azure/azure-service-operator/v2/pkg/genruntime"
	"github.com/Azure/azure-service-operator/v2/pkg/genruntime/conditions"
	"github.com/Azure/azure-service-operator/v2/pkg/genruntime/core"
	"github.com/Azure/azure-service-operator/v2/pkg/genruntime/extensions"
	"github.com/Azure/azure-service-operator/v2/pkg/genruntime/retry"
	"github.com/Azure/azure-service-operator/v2/pkg/outoftree"

	v20250401 "github.com/highfivelabs/aso-extensions/apis/arm/resources/v20250401"
	"github.com/highfivelabs/aso-extensions/apis/arm/resources/v20250401/arm"
)

// The guardrails of a template deployment (docs/plan.md f99). A deployment's
// PUT runs its template; ASO's reconciler PUTs on every reconcile, including
// every resync and every retry. These extensions make a deployment run its
// template once per generation of its spec:
//
//   - ModifyARMResource tags the deployment record with a hash of the spec
//     the PUT runs (SpecTag; the Kubernetes spec without operatorSpec, which
//     says where outputs go, not what runs). Azure keeps the tag on the
//     record. A hash rather than the generation, because an object made
//     again with the same name (generation 1 again) over a record an earlier
//     object left (detach-on-delete, a cluster migration, a restore) is then
//     right both ways: the same spec does not run again, another spec runs.
//   - PreReconcileCheck reads the record (ASO has just read it again) and
//     sends no PUT when it holds a finished run of the current spec:
//     succeeded (postponed: the resync, an operator restart and a record
//     pruned from the history, for which ASO keeps the last status, do not
//     run it again) or failed (held on the Ready condition, fatal, until the
//     spec changes). To run the same template again, change the spec: a
//     tag, for example. The record, not the Ready condition, is what it
//     reads: ASO replaces the whole status with the record before the check.
//   - ExportOnPostpone (patch 0063) has ASO write the operatorSpec ConfigMaps
//     and Secrets on a postponed reconcile too, from the record just read, so
//     a write that failed after the run is retried without running again.
//   - ClassifyError makes a failed run fatal (DeploymentFailed, and a
//     template Azure refuses at validation), so ASO's backoff does not retry
//     it. Errors at submission that a retry can fix (throttling, a conflict,
//     another operation in progress, a server error) stay retryable, and
//     leave the record's tag at the spec before, so the check lets
//     the retry go ahead.
//
// The refusals that need no code (mode Complete, onErrorDeployment, a
// location away from a resource group) are CEL rules on the CRD
// (generator/kind-cel-rules.txt).

var (
	_ extensions.ARMResourceModifier        = &TemplateDeploymentExtension{}
	_ extensions.PreReconciliationChecker   = &TemplateDeploymentExtension{}
	_ extensions.ErrorClassifier            = &TemplateDeploymentExtension{}
	_ extensions.PostponedReconcileExporter = &TemplateDeploymentExtension{}
)

// SpecTag is the tag on a deployment record that holds the hash of the spec
// its last run ran (SpecHash). A tag of the same name in the spec is
// replaced.
const SpecTag = "aso-extensions-spec"

// SpecHash is the hash of what a deployment's PUT runs: its spec without
// operatorSpec, as JSON (Go writes map keys sorted, struct fields in order,
// and leaves out empty optional fields), SHA-256, the first 32 hex digits.
func SpecHash(spec *v20250401.TemplateDeployment_Spec) (string, error) {
	run := *spec
	run.OperatorSpec = nil
	b, err := json.Marshal(&run)
	if err != nil {
		return "", eris.Wrap(err, "hashing the deployment's spec")
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])[:32], nil
}

// ExportOnPostpone writes the outputs' ConfigMaps and Secrets on a
// postponed reconcile (patch 0063).
func (extension *TemplateDeploymentExtension) ExportOnPostpone() bool {
	return true
}

// heldFailure starts the Ready message of a failed run the checker holds.
const heldFailure = "the template's run failed and is not run again until the spec changes"

// ModifyARMResource tags the PUT with the object's generation.
func (extension *TemplateDeploymentExtension) ModifyARMResource(
	_ context.Context,
	_ *outoftree.GenericClient,
	armObj genruntime.ARMResource,
	obj genruntime.ARMMetaObject,
	_ outoftree.KubeClient,
	_ *outoftree.Resolver,
	_ logr.Logger,
) (genruntime.ARMResource, error) {
	spec, ok := armObj.Spec().(*arm.TemplateDeployment_Spec)
	if !ok {
		return nil, eris.Errorf("cannot run on unknown ARM spec type %T", armObj.Spec())
	}
	deployment, ok := obj.(*v20250401.TemplateDeployment)
	if !ok {
		return nil, eris.Errorf("cannot run on unknown resource type %T", obj)
	}
	hash, err := SpecHash(&deployment.Spec)
	if err != nil {
		return nil, err
	}
	if spec.Tags == nil {
		spec.Tags = map[string]string{}
	}
	spec.Tags[SpecTag] = hash
	return armObj, nil
}

// PreReconcileCheck postpones (no PUT) or holds the failure of a run that
// already happened for this generation; otherwise it lets the PUT go ahead.
func (extension *TemplateDeploymentExtension) PreReconcileCheck(
	_ context.Context,
	obj genruntime.MetaObject,
	_ *outoftree.Resolver,
	_ *outoftree.GenericClient,
	log logr.Logger,
	_ extensions.PreReconcileCheckFunc,
) (extensions.PreReconcileCheckResult, error) {
	deployment, ok := obj.(*v20250401.TemplateDeployment)
	if !ok {
		return extensions.PreReconcileCheckResult{}, eris.Errorf("cannot run on unknown resource type %T", obj)
	}
	hash, err := SpecHash(&deployment.Spec)
	if err != nil {
		return extensions.PreReconcileCheckResult{}, err
	}
	decision, err := templateRunDecision(hash, &deployment.Status)
	switch decision {
	case runPostpone:
		log.V(1).Info("Template already run for this spec; not running it again", "spec", hash)
		return extensions.PostponeReconcile(), nil
	case runHoldFailure:
		return extensions.PreReconcileCheckResult{}, err
	case runWait:
		return extensions.BlockReconcile(fmt.Sprintf("a run of this spec (%s) is still in progress", hash)), nil
	default:
		return extensions.ProceedWithReconcile(), nil
	}
}

type runDecision int

const (
	runProceed runDecision = iota
	runPostpone
	runHoldFailure
	runWait
)

// templateRunDecision is what PreReconcileCheck does for an object whose
// spec hashes to hash and whose deployment record is status.
func templateRunDecision(hash string, status *v20250401.TemplateDeployment_STATUS) (runDecision, error) {
	if status == nil || status.Tags[SpecTag] != hash {
		return runProceed, nil
	}
	state := ""
	if status.Properties != nil && status.Properties.ProvisioningState != nil {
		state = string(*status.Properties.ProvisioningState)
	}
	switch strings.ToLower(state) {
	case "succeeded":
		return runPostpone, nil
	case "failed", "canceled":
		reason := "DeploymentFailed"
		detail := "the run " + strings.ToLower(state)
		if status.Properties.Error != nil {
			if c := status.Properties.Error.Code; c != nil && *c != "" {
				reason = *c
			}
			if m := status.Properties.Error.Message; m != nil && *m != "" {
				detail = *m
			}
		}
		cause := eris.Errorf("%s (spec %s, %s): %s", heldFailure, hash, reason, detail)
		return runHoldFailure, conditions.NewReadyConditionImpactingError(
			cause,
			conditions.ConditionSeverityError,
			conditions.Reason{Name: reason, RetryClassification: retry.None})
	case "":
		return runProceed, nil
	default:
		// Accepted, Running and the like: a run of this spec that ASO
		// is not polling (its poller lost); wait for it to finish.
		return runWait, nil
	}
}

// ClassifyError makes a template's failed run, and a template Azure refuses,
// fatal: retrying would run it again, or fail again.
func (extension *TemplateDeploymentExtension) ClassifyError(
	cloudError *outoftree.CloudError,
	_ string,
	_ logr.Logger,
	next extensions.ErrorClassifierFunc,
) (core.CloudErrorDetails, error) {
	details, err := next(cloudError)
	if err != nil {
		return core.CloudErrorDetails{}, err
	}
	if isFailedRun(details.Code) {
		details.Classification = core.ErrorFatal
	}
	return details, nil
}

// isFailedRun is whether an error code says the template ran and failed
// (DeploymentFailed: a resource in the run failed), or cannot run as written
// (InvalidTemplate, InvalidTemplateDeployment and
// InvalidDeploymentParameterValue: Azure's validation, before the run).
// DeploymentActive is not one: another run of the same name is in progress,
// and a retry may work.
func isFailedRun(code string) bool {
	switch strings.ToLower(code) {
	case "deploymentfailed", "invalidtemplate", "invalidtemplatedeployment", "invaliddeploymentparametervalue":
		return true
	}
	return false
}
