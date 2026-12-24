// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

// Kept in generator/_extensions and copied into apis/arm by
// hack/generate-arm.sh, which deletes apis/arm on every run.

package customizations

import (
	"net/http"

	"github.com/rotisserie/eris"

	"github.com/Azure/azure-service-operator/v2/pkg/genruntime"
	"github.com/Azure/azure-service-operator/v2/pkg/genruntime/extensions"

	v20170426 "github.com/highfivelabs/aso-extensions/apis/arm/customerinsights/v20170426"
)

var _ extensions.RequestParameters = &HubsViewExtension{}

// RequestParameters names the view's user, without which Azure neither reads
// nor deletes a view. "*" is what Azure takes for a view that all users share,
// which is one whose spec has no userId.
func (extension *HubsViewExtension) RequestParameters(obj genruntime.ARMMetaObject, method string) (map[string]string, map[string]string, error) {
	view, ok := obj.(*v20170426.HubsView)
	if !ok {
		return nil, nil, eris.Errorf("cannot run on unknown resource type %T, expected *v20170426.HubsView", obj)
	}
	if method == http.MethodPut {
		return nil, nil, nil
	}

	user := "*"
	if view.Spec.UserId != nil && *view.Spec.UserId != "" {
		user = *view.Spec.UserId
	}
	return map[string]string{"userId": user}, nil, nil
}
