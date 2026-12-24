// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

// Kept in generator/_extensions and copied into apis/arm by
// hack/generate-arm.sh, which deletes apis/arm on every run.

package customizations

import (
	"github.com/Azure/azure-service-operator/v2/pkg/genruntime"
	"github.com/Azure/azure-service-operator/v2/pkg/genruntime/extensions"
)

var _ extensions.RequestParameters = &WorkspacesSqlPoolsMaintenanceWindowExtension{}

// RequestParameters names the window again: Azure's GET and PUT
// require the name as a query parameter, though the path has it.
func (extension *WorkspacesSqlPoolsMaintenanceWindowExtension) RequestParameters(genruntime.ARMMetaObject, string) (map[string]string, map[string]string, error) {
	return map[string]string{"maintenanceWindowName": "current"}, nil, nil
}
