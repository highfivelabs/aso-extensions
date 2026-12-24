// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

// Kept in generator/_extensions and copied into apis/arm by
// hack/generate-arm.sh, which deletes apis/arm on every run.

package customizations

import "github.com/Azure/azure-service-operator/v2/pkg/genruntime/extensions"

var _ extensions.CreatedOnce = &FlexibleServersBackupsV2Extension{}

// CreatedOnce is true: making it backs the server up now. Azure drops the
// backup when its retention ends, and another PUT would then store a newer
// backup under the old name (docs/plan.md f151).
func (extension *FlexibleServersBackupsV2Extension) CreatedOnce() bool { return true }
