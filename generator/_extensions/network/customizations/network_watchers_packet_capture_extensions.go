// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

// Kept in generator/_extensions and copied into apis/arm by
// hack/generate-arm.sh, which deletes apis/arm on every run.

package customizations

import (
	"context"

	"github.com/go-logr/logr"
	"github.com/rotisserie/eris"

	"github.com/Azure/azure-service-operator/v2/pkg/genruntime"
	"github.com/Azure/azure-service-operator/v2/pkg/genruntime/extensions"
	"github.com/Azure/azure-service-operator/v2/pkg/outoftree"

	v20260301 "github.com/highfivelabs/aso-extensions/apis/arm/network/v20260301"
)

var _ extensions.PreReconciliationChecker = &NetworkWatchersPacketCaptureExtension{}

// PreReconcileCheck PUTs a packet capture once (docs/plan.md f98). Its PUT
// starts the capture, and Azure takes no change to it; ASO's reconciler
// would PUT again on every resync, and what Azure does with a second PUT of
// a capture that exists, or has stopped, is not stated. So once the capture
// is in Azure and was made (provisioningState Succeeded), the reconcile is
// postponed: nothing is sent, the Ready condition stays as it was, and a
// stopped capture stays as it is until the object is deleted. When the
// capture is gone from Azure (deleted outside Kubernetes) it is PUT, and
// so made and started, again. Every spec property is write-once (a CEL
// rule per property, generator/write-once.txt), so a change is refused
// before it gets here.
func (extension *NetworkWatchersPacketCaptureExtension) PreReconcileCheck(
	ctx context.Context,
	obj genruntime.MetaObject,
	resolver *outoftree.Resolver,
	armClient *outoftree.GenericClient,
	log logr.Logger,
	next extensions.PreReconcileCheckFunc,
) (extensions.PreReconcileCheckResult, error) {
	capture, ok := obj.(*v20260301.NetworkWatchersPacketCapture)
	if !ok {
		return extensions.PreReconcileCheckResult{}, eris.Errorf(
			"cannot run NetworkWatchersPacketCaptureExtension.PreReconcileCheck() with unexpected resource type %T", obj)
	}

	id, hasID := genruntime.GetResourceID(capture)
	if !hasID {
		return next(ctx, obj, resolver, armClient, log)
	}

	// The status was refreshed from Azure before this check, but a capture
	// gone from Azure leaves the last status in place: ask Azure.
	exists, _, err := armClient.CheckExistenceWithGetByID(ctx, id, capture.GetAPIVersion())
	if err != nil {
		return extensions.PreReconcileCheckResult{}, eris.Wrapf(err, "checking whether packet capture %s exists", id)
	}

	if exists && capture.Status.ProvisioningState != nil &&
		*capture.Status.ProvisioningState == v20260301.ProvisioningState_STATUS_Succeeded {
		log.V(1).Info("Packet capture exists; not PUT again", "id", id)
		return extensions.PostponeReconcile(), nil
	}

	return next(ctx, obj, resolver, armClient, log)
}
