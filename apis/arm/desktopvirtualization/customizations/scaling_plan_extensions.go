// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

// Kept in generator/_extensions and copied into apis/arm by
// hack/generate-arm.sh, which deletes apis/arm on every run.

package customizations

import (
	"context"
	"net/http"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/go-logr/logr"
	"github.com/rotisserie/eris"

	"github.com/Azure/azure-service-operator/v2/pkg/genruntime"
	"github.com/Azure/azure-service-operator/v2/pkg/genruntime/extensions"
	"github.com/Azure/azure-service-operator/v2/pkg/outoftree"

	arm "github.com/highfivelabs/aso-extensions/apis/arm/desktopvirtualization/v20251010/arm"
)

var _ extensions.ARMResourceModifier = &ScalingPlanExtension{}

// ModifyARMResource keeps a scaling plan's pooled schedules on its PUT. The
// plan's body lists them (properties.schedules), and each is a resource of
// its own, declared only as a ScalingPlansPooledSchedule: the plan's spec has
// no list ($resourceLifecycleOwnedByParent, desktopvirtualization.yaml), so
// its PUT carries the ones Azure has and takes none away.
func (extension *ScalingPlanExtension) ModifyARMResource(
	ctx context.Context,
	armClient *outoftree.GenericClient,
	armObj genruntime.ARMResource,
	obj genruntime.ARMMetaObject,
	kubeClient outoftree.KubeClient,
	resolver *outoftree.Resolver,
	log logr.Logger,
) (genruntime.ARMResource, error) {
	spec, ok := armObj.Spec().(*arm.ScalingPlan_Spec)
	if !ok {
		return nil, eris.Errorf("cannot run on unknown resource type %T", armObj.Spec())
	}
	resourceID, hasResourceID := genruntime.GetResourceID(obj)
	if !hasResourceID {
		return armObj, nil // not claimed yet
	}
	apiVersion, err := genruntime.GetAPIVersion(obj, kubeClient.Scheme())
	if err != nil {
		return nil, eris.Wrapf(err, "getting the API version of %s", obj.GetName())
	}
	var current struct {
		Properties struct {
			Schedules []arm.ScalingSchedule `json:"schedules"`
		} `json:"properties"`
	}
	if _, err = armClient.GetByID(ctx, resourceID, apiVersion, &current); err != nil {
		var responseError *azcore.ResponseError
		if eris.As(err, &responseError) && responseError.StatusCode == http.StatusNotFound {
			return armObj, nil
		}
		return nil, eris.Wrapf(err, "getting the schedules of %q", resourceID)
	}
	if len(current.Properties.Schedules) == 0 {
		return armObj, nil
	}
	if spec.Properties == nil {
		spec.Properties = &arm.ScalingPlanProperties{}
	}
	spec.Properties.Schedules = current.Properties.Schedules
	log.V(1).Info("Keeping the scaling plan's pooled schedules", "count", len(current.Properties.Schedules))
	return armObj, nil
}
