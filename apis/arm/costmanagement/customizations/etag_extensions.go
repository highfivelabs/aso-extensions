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

	arm "github.com/highfivelabs/aso-extensions/apis/arm/costmanagement/v20260601/arm"
)

var (
	_ extensions.ARMResourceModifier = &ViewExtension{}
	_ extensions.ARMResourceModifier = &ExportExtension{}
)

// ModifyARMResource puts a view's current eTag in its PUT: "Update operation
// requires latest eTag to be set in the request" (Views, Create Or Update).
func (extension *ViewExtension) ModifyARMResource(
	ctx context.Context,
	armClient *outoftree.GenericClient,
	armObj genruntime.ARMResource,
	obj genruntime.ARMMetaObject,
	kubeClient outoftree.KubeClient,
	resolver *outoftree.Resolver,
	log logr.Logger,
) (genruntime.ARMResource, error) {
	spec, ok := armObj.Spec().(*arm.View_Spec)
	if !ok {
		return nil, eris.Errorf("cannot run on unknown resource type %T", armObj.Spec())
	}
	if spec.ETag == nil {
		tag, err := latestETag(ctx, armClient, obj, kubeClient)
		if err != nil {
			return nil, err
		}
		spec.ETag = tag
	}
	return armObj, nil
}

// ModifyARMResource puts an export's current eTag in its PUT: "Update
// operation requires latest eTag to be set in the request" (Exports, Create
// Or Update).
func (extension *ExportExtension) ModifyARMResource(
	ctx context.Context,
	armClient *outoftree.GenericClient,
	armObj genruntime.ARMResource,
	obj genruntime.ARMMetaObject,
	kubeClient outoftree.KubeClient,
	resolver *outoftree.Resolver,
	log logr.Logger,
) (genruntime.ARMResource, error) {
	spec, ok := armObj.Spec().(*arm.Export_Spec)
	if !ok {
		return nil, eris.Errorf("cannot run on unknown resource type %T", armObj.Spec())
	}
	if spec.ETag == nil {
		tag, err := latestETag(ctx, armClient, obj, kubeClient)
		if err != nil {
			return nil, err
		}
		spec.ETag = tag
	}
	return armObj, nil
}

// latestETag is the eTag Azure holds for obj, or nil when it is not there
// yet (a create needs none). An eTag the user gives in the spec is sent as
// it is: they asked for the PUT to be refused when it is out of date.
func latestETag(
	ctx context.Context,
	armClient *outoftree.GenericClient,
	obj genruntime.ARMMetaObject,
	kubeClient outoftree.KubeClient,
) (*string, error) {
	resourceID, hasResourceID := genruntime.GetResourceID(obj)
	if !hasResourceID {
		return nil, nil
	}
	apiVersion, err := genruntime.GetAPIVersion(obj, kubeClient.Scheme())
	if err != nil {
		return nil, eris.Wrapf(err, "getting the API version of %s", obj.GetName())
	}
	var current struct {
		ETag *string `json:"eTag"`
	}
	if _, err = armClient.GetByID(ctx, resourceID, apiVersion, &current); err != nil {
		var responseError *azcore.ResponseError
		if eris.As(err, &responseError) && responseError.StatusCode == http.StatusNotFound {
			return nil, nil
		}
		return nil, eris.Wrapf(err, "getting the eTag of %q", resourceID)
	}
	return current.ETag, nil
}
