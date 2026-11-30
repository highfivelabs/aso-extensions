// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

// Package v20150501 contains the Application Insights kinds written by
// hand: the Analytics items (saved queries and functions of a component)
// ASO's generator cannot model, since an item is named by a query
// parameter, not a path segment (docs/plan.md f96). They share
// insights.azure.hfl.dev with the generated Application Insights kinds
// (apis/arm/insights) and are versioned by the API version they speak
// (2015-05-01, analyticsItems_API.json), as the generated kinds are.
// +kubebuilder:object:generate=true
// +kubebuilder:validation:Optional
// +groupName=insights.azure.hfl.dev
// +versionName=v20150501
package v20150501

import (
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/scheme"
)

var (
	// GroupVersion is group version used to register these objects
	GroupVersion = schema.GroupVersion{Group: "insights.azure.hfl.dev", Version: "v20150501"}

	// SchemeBuilder is used to add go types to the GroupVersionKind scheme
	SchemeBuilder = &scheme.Builder{GroupVersion: GroupVersion} //nolint:staticcheck // the same builder as the other hand-written groups and ASO's api packages

	// AddToScheme adds the types in this group-version to the given scheme.
	AddToScheme = SchemeBuilder.AddToScheme
)

// APIVersion is the Application Insights API version the kinds here speak
// (specification/applicationinsights, stable/2015-05-01,
// analyticsItems_API.json).
const APIVersion = "2015-05-01"
