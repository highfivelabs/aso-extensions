// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

// Package v20260901 contains the Azure Storage kinds written by hand: a
// blob container's immutability policy, whose writes and delete carry the
// policy's ETag in If-Match and whose lock and extend are POST actions,
// which ASO's generic reconciler does not send (docs/plan.md f96). They
// share storage.azure.hfl.dev/v20260901 with the generated Storage kinds of
// that API version (apis/arm/storage/v20260901), so they read alike.
// +kubebuilder:object:generate=true
// +kubebuilder:validation:Optional
// +groupName=storage.azure.hfl.dev
// +versionName=v20260901
package v20260901

import (
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/scheme"
)

var (
	// GroupVersion is group version used to register these objects
	GroupVersion = schema.GroupVersion{Group: "storage.azure.hfl.dev", Version: "v20260901"}

	// SchemeBuilder is used to add go types to the GroupVersionKind scheme
	SchemeBuilder = &scheme.Builder{GroupVersion: GroupVersion} //nolint:staticcheck // the same builder as the other hand-written groups and ASO's api packages

	// AddToScheme adds the types in this group-version to the given scheme.
	AddToScheme = SchemeBuilder.AddToScheme
)

// APIVersion is the Storage API version the kinds here speak
// (specification/storage, stable/2026-09-01).
const APIVersion = "2026-09-01"
