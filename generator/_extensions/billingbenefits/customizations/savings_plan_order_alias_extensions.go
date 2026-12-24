// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

// Kept in generator/_extensions and copied into apis/arm by
// hack/generate-arm.sh, which deletes apis/arm on every run.

package customizations

import "github.com/Azure/azure-service-operator/v2/pkg/genruntime/extensions"

var _ extensions.CreatedOnce = &SavingsPlanOrderAliasExtension{}

// CreatedOnce is true: making the object buys a savings plan, and another PUT
// could buy again (docs/plan.md f149).
func (extension *SavingsPlanOrderAliasExtension) CreatedOnce() bool { return true }
