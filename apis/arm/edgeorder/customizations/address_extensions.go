// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

// Kept in generator/_extensions and copied into apis/arm by
// hack/generate-arm.sh, which deletes apis/arm on every run.

package customizations

import "github.com/Azure/azure-service-operator/v2/pkg/genruntime/extensions"

var _ extensions.CreatedOnce = &AddressExtension{}

// CreatedOnce is true: its PUT makes an address; Azure's spec says another PUT cannot update it
// (docs/plan.md f137).
func (extension *AddressExtension) CreatedOnce() bool { return true }
