// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

// Kept in generator/_extensions and copied into apis/arm by
// hack/generate-arm.sh, which deletes apis/arm on every run.

package customizations

import "github.com/Azure/azure-service-operator/v2/pkg/genruntime/extensions"

var _ extensions.CreatedOnce = &JobExtension{}

// CreatedOnce is true: its PUT orders a device; Azure's spec says another PUT
// cannot update the job (docs/plan.md f140).
func (extension *JobExtension) CreatedOnce() bool { return true }
