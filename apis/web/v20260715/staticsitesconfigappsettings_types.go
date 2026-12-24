// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package v20260715

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/conversion"

	"github.com/Azure/azure-service-operator/v2/pkg/genruntime"
	"github.com/Azure/azure-service-operator/v2/pkg/genruntime/conditions"
)

const (
	// StaticSiteGroup and StaticSiteKind name this repository's static web
	// app, the owner of its settings.
	StaticSiteGroup = "web.azure.hfl.dev"
	StaticSiteKind  = "StaticSite"
)

// StaticSiteOwnerReference is the static web app the settings belong to: this
// repository's web.azure.hfl.dev StaticSite by name, or a static web app by
// its ARM ID.
// +kubebuilder:validation:XValidation:rule="has(self.name) != has(self.armId)",message="set exactly one of name and armId"
// +kubebuilder:validation:XValidation:rule="!has(self.armId) || self.armId.matches('(?i)^/subscriptions/[-0-9a-f]+/resourceGroups/[-._()a-z0-9]+/providers/Microsoft[.]Web/staticSites/[-a-z0-9]+$')",message="armId is the ID of a Microsoft.Web static site"
type StaticSiteOwnerReference struct {
	// Name is the name of the StaticSite object, in this namespace.
	// +kubebuilder:validation:MaxLength=253
	Name string `json:"name,omitempty"`

	// ARMID is the ARM ID of a static web app that is not in Kubernetes.
	// +kubebuilder:validation:MaxLength=1024
	ARMID string `json:"armId,omitempty"`
}

// AsResourceReference is the owner as ASO's resolver reads it.
func (o *StaticSiteOwnerReference) AsResourceReference() *genruntime.ResourceReference {
	if o == nil {
		return nil
	}
	if o.ARMID != "" {
		return &genruntime.ResourceReference{ARMID: o.ARMID}
	}
	return &genruntime.ResourceReference{Group: StaticSiteGroup, Kind: StaticSiteKind, Name: o.Name}
}

// +kubebuilder:object:root=true
// +kubebuilder:resource:categories={azure,web,hfl}
// +kubebuilder:subresource:status
// +kubebuilder:printcolumn:name="Ready",type="string",JSONPath=".status.conditions[?(@.type=='Ready')].status"
// +kubebuilder:printcolumn:name="Severity",type="string",JSONPath=".status.conditions[?(@.type=='Ready')].severity"
// +kubebuilder:printcolumn:name="Reason",type="string",JSONPath=".status.conditions[?(@.type=='Ready')].reason"
// +kubebuilder:printcolumn:name="Message",type="string",JSONPath=".status.conditions[?(@.type=='Ready')].message"
// +kubebuilder:storageversion

// StaticSitesConfigAppSettings is the whole set of a static web app's
// application settings, which its API reads from the environment, or those of
// one of its preview environments (Microsoft.Web staticSites/config/appsettings
// and staticSites/builds/config/appsettings). Each value is given in plain text
// or read from a key of a Kubernetes Secret or ConfigMap. The set is
// authoritative: Azure replaces the settings with exactly this list, so a
// setting added elsewhere (the portal, the CLI) is removed. Give one object per
// environment. Deleting the object leaves the last settings on the app: Azure
// has no DELETE for them, and they live as long as the environment.
type StaticSitesConfigAppSettings struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`
	Spec              StaticSitesConfigAppSettingsSpec   `json:"spec,omitempty"`
	Status            StaticSitesConfigAppSettingsStatus `json:"status,omitempty"`
}

var _ conditions.Conditioner = &StaticSitesConfigAppSettings{}

// GetConditions returns the conditions of the resource
func (s *StaticSitesConfigAppSettings) GetConditions() conditions.Conditions {
	return s.Status.Conditions
}

// SetConditions sets the conditions on the resource status
func (s *StaticSitesConfigAppSettings) SetConditions(c conditions.Conditions) {
	s.Status.Conditions = c
}

var _ genruntime.ARMOwned = &StaticSitesConfigAppSettings{}

// AzureName is the section's fixed name, appsettings.
func (s *StaticSitesConfigAppSettings) AzureName() string { return AppSettingsName }

// Owner returns the ResourceReference of the owner (the StaticSite).
func (s *StaticSitesConfigAppSettings) Owner() *genruntime.ResourceReference {
	return s.Spec.Owner.AsResourceReference()
}

var _ conversion.Hub = &StaticSitesConfigAppSettings{}

// Hub marks that this is the hub type for conversion
func (s *StaticSitesConfigAppSettings) Hub() {}

// +kubebuilder:object:root=true
type StaticSitesConfigAppSettingsList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []StaticSitesConfigAppSettings `json:"items"`
}

// +kubebuilder:validation:XValidation:rule="self.owner == oldSelf.owner",message="owner is immutable"
// +kubebuilder:validation:XValidation:rule="has(self.buildName) == has(oldSelf.buildName) && (!has(self.buildName) || self.buildName == oldSelf.buildName)",message="buildName is immutable"
type StaticSitesConfigAppSettingsSpec struct {
	// +kubebuilder:validation:Required
	// Owner is the static web app the settings belong to: a
	// web.azure.hfl.dev StaticSite by name, or a static web app by armId.
	Owner *StaticSiteOwnerReference `json:"owner,omitempty"`

	// BuildName is the preview environment the settings are for, by the name
	// Azure gives it (a pull request's number, or a branch). Leave it out for
	// the production environment.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=128
	// +kubebuilder:validation:Pattern=`^[-A-Za-z0-9_]+$`
	BuildName *string `json:"buildName,omitempty"`

	// Settings are the environment's settings, the whole set. An empty list
	// removes every setting.
	// +listType=map
	// +listMapKey=name
	// +kubebuilder:validation:MaxItems=1000
	Settings []AppSetting `json:"settings,omitempty"`
}

// OriginalVersion returns the original API version used to create the resource.
func (spec *StaticSitesConfigAppSettingsSpec) OriginalVersion() string { return GroupVersion.Version }

type StaticSitesConfigAppSettingsStatus struct {
	// Conditions: The observed state of the resource
	Conditions []conditions.Condition `json:"conditions,omitempty"`

	// Id is the section's ARM ID (.../config/appsettings).
	Id string `json:"id,omitempty"`

	// Names are the names of the settings the environment has, read from
	// Azure after the last write, sorted. Values are never shown.
	Names []string `json:"names,omitempty"`
}

func init() {
	SchemeBuilder.Register(&StaticSitesConfigAppSettings{}, &StaticSitesConfigAppSettingsList{})
}
