// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package v20150501

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/conversion"

	"github.com/Azure/azure-service-operator/v2/pkg/genruntime"
	"github.com/Azure/azure-service-operator/v2/pkg/genruntime/conditions"
)

// +kubebuilder:object:root=true
// +kubebuilder:resource:categories={azure,insights,hfl}
// +kubebuilder:subresource:status
// +kubebuilder:printcolumn:name="Ready",type="string",JSONPath=".status.conditions[?(@.type=='Ready')].status"
// +kubebuilder:printcolumn:name="Scope",type="string",JSONPath=".spec.scope"
// +kubebuilder:printcolumn:name="Type",type="string",JSONPath=".spec.type"
// +kubebuilder:printcolumn:name="Severity",type="string",JSONPath=".status.conditions[?(@.type=='Ready')].severity"
// +kubebuilder:printcolumn:name="Reason",type="string",JSONPath=".status.conditions[?(@.type=='Ready')].reason"
// +kubebuilder:printcolumn:name="Message",type="string",JSONPath=".status.conditions[?(@.type=='Ready')].message"
// +kubebuilder:storageversion
// ComponentsAnalyticsItem is a saved Analytics query, function or folder of
// an Application Insights component, shared (everyone with access to the
// component sees it) or the user's own (the identity the operator calls
// Azure as).
// Written by hand (docs/plan.md f96): ARM keeps an item at
// .../components/{component}/{analyticsItems|myanalyticsItems}/item and
// names it by the query parameter id (which Azure assigns) or name, so no
// generated kind can model it. Reconciled on ASO's generic reconciler with
// ASO's ARM connection, with the credential ASO picks for the object.
// - ARM URI: /subscriptions/{subscriptionId}/resourceGroups/{resourceGroupName}/providers/microsoft.insights/components/{resourceName}/{scopePath}/item
// - Spec: specification/applicationinsights, stable/2015-05-01, analyticsItems_API.json (AnalyticsItems_Put)
type ComponentsAnalyticsItem struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`
	Spec              ComponentsAnalyticsItem_Spec   `json:"spec,omitempty"`
	Status            ComponentsAnalyticsItem_STATUS `json:"status,omitempty"`
}

var _ conditions.Conditioner = &ComponentsAnalyticsItem{}

// GetConditions returns the conditions of the resource
func (item *ComponentsAnalyticsItem) GetConditions() conditions.Conditions {
	return item.Status.Conditions
}

// SetConditions sets the conditions on the resource status
func (item *ComponentsAnalyticsItem) SetConditions(c conditions.Conditions) {
	item.Status.Conditions = c
}

var _ genruntime.ARMOwned = &ComponentsAnalyticsItem{}

// AzureName is the item's name: spec.azureName, or the object's name.
func (item *ComponentsAnalyticsItem) AzureName() string {
	if item.Spec.AzureName == "" {
		return item.Name
	}
	return item.Spec.AzureName
}

// Owner returns the ResourceReference of the owner (the Component).
func (item *ComponentsAnalyticsItem) Owner() *genruntime.ResourceReference {
	if item.Spec.Owner == nil {
		return nil
	}
	group, kind := genruntime.LookupOwnerGroupKind(item.Spec)
	return item.Spec.Owner.AsResourceReference(group, kind)
}

var _ conversion.Hub = &ComponentsAnalyticsItem{}

// Hub marks that this is the hub type for conversion
func (item *ComponentsAnalyticsItem) Hub() {}

// +kubebuilder:object:root=true
type ComponentsAnalyticsItemList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []ComponentsAnalyticsItem `json:"items"`
}

// +kubebuilder:validation:XValidation:rule="!has(oldSelf.azureName) || self.azureName == oldSelf.azureName",message="azureName is immutable"
// +kubebuilder:validation:XValidation:rule="self.owner == oldSelf.owner",message="owner is immutable"
// +kubebuilder:validation:XValidation:rule="self.scope == oldSelf.scope",message="scope is immutable: a shared item and a user's own are different items"
// +kubebuilder:validation:XValidation:rule="self.type == oldSelf.type",message="type is immutable"
// +kubebuilder:validation:XValidation:rule="self.type == 'function' ? has(self.functionAlias) && size(self.functionAlias) > 0 : !has(self.functionAlias)",message="functionAlias is required for a function and allowed only for one"
type ComponentsAnalyticsItem_Spec struct {
	// AzureName: the item's name in the component (Azure's Name). Defaults
	// to the object's name, written here when the object is first claimed.
	AzureName string `json:"azureName,omitempty"`

	// +kubebuilder:validation:Required
	// Owner: the Application Insights component. Owner is expected to be a
	// reference to an insights.azure.com/Component resource, or an ARM ID
	// of a component.
	Owner *genruntime.KnownResourceReference `group:"insights.azure.com" json:"owner,omitempty" kind:"Component"`

	// Scope: shared (the default: kept under the component's analyticsItems,
	// seen by everyone with access to the component) or user (under
	// myanalyticsItems: the own item of the identity the operator calls
	// Azure as, which people in the portal do not see). Immutable.
	// +kubebuilder:default=shared
	// +kubebuilder:validation:Enum=shared;user
	Scope string `json:"scope,omitempty"`

	// +kubebuilder:validation:Required
	// Type: query (a saved query), function (a saved function, called by
	// its functionAlias) or folder. Immutable.
	// +kubebuilder:validation:Enum=query;function;folder
	Type string `json:"type,omitempty"`

	// Content: the item's text (the query or function body).
	Content string `json:"content,omitempty"`

	// FunctionAlias: the name a function is called by in queries (Azure's
	// Properties.functionAlias). Required for a function, allowed only for
	// one.
	FunctionAlias string `json:"functionAlias,omitempty"`
}

// OriginalVersion returns the original API version used to create the resource.
func (spec *ComponentsAnalyticsItem_Spec) OriginalVersion() string { return GroupVersion.Version }

// SetAzureName sets the Azure name of the resource
func (spec *ComponentsAnalyticsItem_Spec) SetAzureName(azureName string) { spec.AzureName = azureName }

// ComponentsAnalyticsItem_STATUS is the item as Azure reports it.
type ComponentsAnalyticsItem_STATUS struct {
	// Conditions: The observed state of the resource
	Conditions []conditions.Condition `json:"conditions,omitempty"`

	// Id: the item's ID, which Azure assigns (also kept in the object's
	// serviceoperator.azure.com/resource-id annotation, after the
	// component's ID and the scope path).
	Id string `json:"id,omitempty"`

	// Name: the item's name.
	Name string `json:"name,omitempty"`

	// Scope: shared or user.
	Scope string `json:"scope,omitempty"`

	// Type: query, function or folder.
	Type string `json:"type,omitempty"`

	// Content: the item's text.
	Content string `json:"content,omitempty"`

	// FunctionAlias: a function's alias.
	FunctionAlias string `json:"functionAlias,omitempty"`

	// Version: the version of Azure's data model for the item.
	Version string `json:"version,omitempty"`

	// TimeCreated: when the item was made (UTC).
	TimeCreated string `json:"timeCreated,omitempty"`

	// TimeModified: when the item was last changed (UTC).
	TimeModified string `json:"timeModified,omitempty"`

	// CredentialFrom: for a user item, the credential (namespace/name of
	// the Secret, or empty for the operator's own) the item was made with:
	// a user item belongs to that identity, so another credential would
	// see none of it. The reconciler refuses to go on when it changes.
	CredentialFrom string `json:"credentialFrom,omitempty"`
}

func init() {
	SchemeBuilder.Register(&ComponentsAnalyticsItem{}, &ComponentsAnalyticsItemList{})
}
