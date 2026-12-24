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

var _ extensions.RequestParameters = &DedicatedCloudNodeExtension{}

// RequestParameters gives the Referer header, without which Azure
// makes no node. The value is the one in the specification's
// examples.
func (extension *DedicatedCloudNodeExtension) RequestParameters(_ genruntime.ARMMetaObject, method string) (map[string]string, map[string]string, error) {
	if method == http.MethodPut {
		return nil, map[string]string{"Referer": "https://management.azure.com/"}, nil
	}
	return nil, nil, nil
}
