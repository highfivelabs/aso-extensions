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

var _ extensions.RequestParameters = &VirtualMachineExtension{}

// RequestParameters gives the Referer header, without which Azure
// neither makes nor deletes a virtual machine. The value is the one in the specification's
// examples.
func (extension *VirtualMachineExtension) RequestParameters(_ genruntime.ARMMetaObject, method string) (map[string]string, map[string]string, error) {
	if method == http.MethodPut || method == http.MethodDelete {
		return nil, map[string]string{"Referer": "https://management.azure.com/"}, nil
	}
	return nil, nil, nil
}
