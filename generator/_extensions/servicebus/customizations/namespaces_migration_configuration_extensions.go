// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

// Kept in generator/_extensions and copied into apis/arm by
// hack/generate-arm.sh, which deletes apis/arm on every run.

package customizations

import "github.com/Azure/azure-service-operator/v2/pkg/genruntime/extensions"

var _ extensions.CreatedOnce = &NamespacesMigrationConfigurationExtension{}

// CreatedOnce is true: making it starts a move to a premium namespace, and
// another PUT could start one again (docs/plan.md f150).
func (extension *NamespacesMigrationConfigurationExtension) CreatedOnce() bool { return true }
