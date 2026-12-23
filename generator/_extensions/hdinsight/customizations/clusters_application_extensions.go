// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

// Kept in generator/_extensions and copied into apis/arm by
// hack/generate-arm.sh, which deletes apis/arm on every run.

package customizations

import "github.com/Azure/azure-service-operator/v2/pkg/genruntime/extensions"

var _ extensions.CreatedOnce = &ClustersApplicationExtension{}

// CreatedOnce is true: Azure's spec has a PUT that creates an application,
// and none that changes one (docs/plan.md f165).
func (extension *ClustersApplicationExtension) CreatedOnce() bool { return true }
