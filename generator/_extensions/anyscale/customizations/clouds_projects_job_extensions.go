// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

// Kept in generator/_extensions and copied into apis/arm by
// hack/generate-arm.sh, which deletes apis/arm on every run.

package customizations

import "github.com/Azure/azure-service-operator/v2/pkg/genruntime/extensions"

var _ extensions.SentWhenChanged = &CloudsProjectsJobExtension{}

// SentWhenChanged is true: a PUT runs the job
// (docs/plan.md f173).
func (extension *CloudsProjectsJobExtension) SentWhenChanged() bool { return true }
