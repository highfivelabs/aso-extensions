// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

// Kept in generator/_extensions and copied into apis/arm by
// hack/generate-arm.sh, which deletes apis/arm on every run.

package customizations

import "github.com/Azure/azure-service-operator/v2/pkg/genruntime/extensions"

var _ extensions.CreatedOnce = &ProviderRegistrationsDefaultRolloutExtension{}

// CreatedOnce is true: making a rollout sends the registrations out, region by
// region, and another PUT could send them out again (docs/plan.md f152).
func (extension *ProviderRegistrationsDefaultRolloutExtension) CreatedOnce() bool { return true }
