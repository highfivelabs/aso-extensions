// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

// Kept in generator/_extensions and copied into apis/arm by
// hack/generate-arm.sh, which deletes apis/arm on every run.

package customizations

import "github.com/Azure/azure-service-operator/v2/pkg/genruntime/extensions"

var _ extensions.CreatedOnce = &SqlVirtualMachinesDatabaseMigrationExtension{}

// CreatedOnce is true: a database migration starts when it is made,
// and another PUT could start it again (docs/plan.md f155).
func (extension *SqlVirtualMachinesDatabaseMigrationExtension) CreatedOnce() bool { return true }
