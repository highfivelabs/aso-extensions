// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

// Kept in generator/_extensions and copied into apis/arm by
// hack/generate-arm.sh, which deletes apis/arm on every run.

package customizations

import (
	"net/http"

	"github.com/Azure/azure-service-operator/v2/pkg/genruntime"
	"github.com/Azure/azure-service-operator/v2/pkg/genruntime/extensions"
)

var (
	_ extensions.RequestParameters = &ServiceTenantExtension{}
	_ extensions.RequestParameters = &ServicePortalconfigExtension{}
)

// RequestParameters gives the If-Match header, which Azure requires on the
// PUT: "*", for a change whatever the entity's state is.
func (extension *ServiceTenantExtension) RequestParameters(_ genruntime.ARMMetaObject, method string) (map[string]string, map[string]string, error) {
	if method != http.MethodPut {
		return nil, nil, nil
	}
	return nil, map[string]string{"If-Match": "*"}, nil
}

// RequestParameters gives the If-Match header, which Azure requires on the
// PUT: "*", for a change whatever the entity's state is.
func (extension *ServicePortalconfigExtension) RequestParameters(_ genruntime.ARMMetaObject, method string) (map[string]string, map[string]string, error) {
	if method != http.MethodPut {
		return nil, nil, nil
	}
	return nil, map[string]string{"If-Match": "*"}, nil
}
