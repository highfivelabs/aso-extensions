// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

// Kept in generator/_extensions and copied into apis/arm by
// hack/generate-arm.sh, which deletes apis/arm on every run.

package customizations

import "github.com/Azure/azure-service-operator/v2/pkg/genruntime/extensions"

var _ extensions.CreatedOnce = &SupportPlanTypeExtension{}

// CreatedOnce is true: the PUT buys the plan, and nothing of it can change, so
// another PUT could only buy a plan again that was cancelled in Azure
// (docs/plan.md f166).
func (extension *SupportPlanTypeExtension) CreatedOnce() bool { return true }
