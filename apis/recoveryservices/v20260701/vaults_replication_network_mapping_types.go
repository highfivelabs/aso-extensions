// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package v20260701

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/conversion"

	"github.com/Azure/azure-service-operator/v2/pkg/genruntime"
	"github.com/Azure/azure-service-operator/v2/pkg/genruntime/conditions"
)

// +kubebuilder:object:root=true
// +kubebuilder:resource:categories={azure,recoveryservices,hfl}
// +kubebuilder:subresource:status
// +kubebuilder:printcolumn:name="Ready",type="string",JSONPath=".status.conditions[?(@.type=='Ready')].status"
// +kubebuilder:printcolumn:name="State",type="string",JSONPath=".status.state"
// +kubebuilder:printcolumn:name="Severity",type="string",JSONPath=".status.conditions[?(@.type=='Ready')].severity"
// +kubebuilder:printcolumn:name="Reason",type="string",JSONPath=".status.conditions[?(@.type=='Ready')].reason"
// +kubebuilder:printcolumn:name="Message",type="string",JSONPath=".status.conditions[?(@.type=='Ready')].message"
// +kubebuilder:storageversion
// VaultsReplicationNetworkMapping maps a network of a Site Recovery fabric
// to the network its machines fail over to (for Azure to Azure: a virtual
// network in the primary region to one in the recovery region). Written by
// hand (docs/plan.md §2 "VaultsReplicationNetworkMapping"): ARM keeps it
// under a network Azure discovers, not one that is declared,
// .../replicationFabrics/{fabric}/replicationNetworks/{network}/replicationNetworkMappings/{mapping},
// which ASO's generator cannot own through. A mapping is never changed in
// place: every field is immutable, and the reconciler PUTs only a mapping
// Azure does not have (long-running) and DELETEs it (long-running).
// - ARM URI: /subscriptions/{subscriptionId}/resourceGroups/{resourceGroupName}/providers/Microsoft.RecoveryServices/vaults/{resourceName}/replicationFabrics/{fabricName}/replicationNetworks/{networkName}/replicationNetworkMappings/{networkMappingName}
// - Spec: specification/recoveryservicessiterecovery, stable/2026-07-01, service.json (ReplicationNetworkMappings_Create)
type VaultsReplicationNetworkMapping struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`
	Spec              VaultsReplicationNetworkMapping_Spec   `json:"spec,omitempty"`
	Status            VaultsReplicationNetworkMapping_STATUS `json:"status,omitempty"`
}

var _ conditions.Conditioner = &VaultsReplicationNetworkMapping{}

// GetConditions returns the conditions of the resource
func (m *VaultsReplicationNetworkMapping) GetConditions() conditions.Conditions {
	return m.Status.Conditions
}

// SetConditions sets the conditions on the resource status
func (m *VaultsReplicationNetworkMapping) SetConditions(c conditions.Conditions) {
	m.Status.Conditions = c
}

var _ genruntime.ARMOwned = &VaultsReplicationNetworkMapping{}

// AzureName is the mapping's name: spec.azureName, or the object's name.
func (m *VaultsReplicationNetworkMapping) AzureName() string { return m.Spec.AzureName }

// Owner returns the ResourceReference of the owner (the fabric).
func (m *VaultsReplicationNetworkMapping) Owner() *genruntime.ResourceReference {
	if m.Spec.Owner == nil {
		return nil
	}
	group, kind := genruntime.LookupOwnerGroupKind(m.Spec)
	return m.Spec.Owner.AsResourceReference(group, kind)
}

var _ conversion.Hub = &VaultsReplicationNetworkMapping{}

// Hub marks that this is the hub type for conversion
func (m *VaultsReplicationNetworkMapping) Hub() {}

// +kubebuilder:object:root=true
type VaultsReplicationNetworkMappingList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []VaultsReplicationNetworkMapping `json:"items"`
}

// +kubebuilder:validation:XValidation:rule="!has(oldSelf.azureName) || self.azureName == oldSelf.azureName",message="azureName is immutable"
// +kubebuilder:validation:XValidation:rule="!has(oldSelf.networkName) || self.networkName == oldSelf.networkName",message="networkName is immutable"
// +kubebuilder:validation:XValidation:rule="self.owner == oldSelf.owner",message="owner is immutable"
// +kubebuilder:validation:XValidation:rule="has(self.instanceType) == has(oldSelf.instanceType) && (!has(self.instanceType) || self.instanceType == oldSelf.instanceType)",message="instanceType is immutable: a network mapping is never changed in place"
// +kubebuilder:validation:XValidation:rule="self.recoveryFabricReference == oldSelf.recoveryFabricReference",message="recoveryFabricReference is immutable: a network mapping is never changed in place"
// +kubebuilder:validation:XValidation:rule="self.recoveryNetworkReference == oldSelf.recoveryNetworkReference",message="recoveryNetworkReference is immutable: a network mapping is never changed in place"
// +kubebuilder:validation:XValidation:rule="has(self.primaryNetworkReference) == has(oldSelf.primaryNetworkReference) && (!has(self.primaryNetworkReference) || self.primaryNetworkReference == oldSelf.primaryNetworkReference)",message="primaryNetworkReference is immutable: a network mapping is never changed in place"
// +kubebuilder:validation:XValidation:rule="(has(self.instanceType) && self.instanceType != 'AzureToAzure') || has(self.primaryNetworkReference)",message="primaryNetworkReference is required for an AzureToAzure mapping"
type VaultsReplicationNetworkMapping_Spec struct {
	// AzureName: the mapping's name. Defaults to the object's name, written
	// here when the object is first claimed.
	// +kubebuilder:validation:MaxLength=260
	// +kubebuilder:validation:Pattern="^[^/?#]*$"
	AzureName string `json:"azureName,omitempty"`

	// +kubebuilder:validation:Required
	// Owner: the primary fabric. Owner is expected to be a reference to a
	// recoveryservices.azure.hfl.dev/VaultsReplicationFabric resource, or an
	// ARM ID of a fabric.
	Owner *genruntime.KnownResourceReference `group:"recoveryservices.azure.hfl.dev" json:"owner,omitempty" kind:"VaultsReplicationFabric"`

	// NetworkName: the fabric's network the mapping is under, as Azure names
	// it (replicationNetworks/{networkName}). Defaults to azureNetwork, the
	// one network of an Azure fabric, written here when the object is first
	// claimed; a VMM fabric's networks are GUIDs Azure discovers.
	// +kubebuilder:validation:MaxLength=260
	// +kubebuilder:validation:Pattern="^[^/?#]*$"
	NetworkName string `json:"networkName,omitempty"`

	// InstanceType: the kind of mapping (ARM
	// properties.fabricSpecificDetails.instanceType): AzureToAzure (the
	// default), VmmToAzure or VmmToVmm.
	// +kubebuilder:validation:Enum=AzureToAzure;VmmToAzure;VmmToVmm
	InstanceType *string `json:"instanceType,omitempty"`

	// +kubebuilder:validation:Required
	// RecoveryFabricReference: the fabric machines fail over to (ARM
	// properties.recoveryFabricName, its name): a
	// recoveryservices.azure.hfl.dev VaultsReplicationFabric by group, kind
	// and name, or its ARM ID.
	RecoveryFabricReference *genruntime.ResourceReference `armReference:"RecoveryFabricName" json:"recoveryFabricReference,omitempty"`

	// PrimaryNetworkReference: the virtual network machines run in (ARM
	// properties.fabricSpecificDetails.primaryNetworkId), for an AzureToAzure
	// mapping: a network.azure.com VirtualNetwork by group, kind and name,
	// or an ARM ID.
	PrimaryNetworkReference *genruntime.ResourceReference `armReference:"PrimaryNetworkId" json:"primaryNetworkReference,omitempty"`

	// +kubebuilder:validation:Required
	// RecoveryNetworkReference: the virtual network machines fail over into
	// (ARM properties.recoveryNetworkId): a network.azure.com VirtualNetwork
	// by group, kind and name, or an ARM ID.
	RecoveryNetworkReference *genruntime.ResourceReference `armReference:"RecoveryNetworkId" json:"recoveryNetworkReference,omitempty"`
}

// OriginalVersion returns the original API version used to create the resource.
func (spec *VaultsReplicationNetworkMapping_Spec) OriginalVersion() string {
	return GroupVersion.Version
}

// SetAzureName sets the Azure name of the resource
func (spec *VaultsReplicationNetworkMapping_Spec) SetAzureName(azureName string) {
	spec.AzureName = azureName
}

// VaultsReplicationNetworkMapping_STATUS is the mapping as Azure reports it.
type VaultsReplicationNetworkMapping_STATUS struct {
	// Conditions: The observed state of the resource
	Conditions []conditions.Condition `json:"conditions,omitempty"`

	// Id: the mapping's ARM ID.
	Id string `json:"id,omitempty"`

	// Name: the mapping's name.
	Name string `json:"name,omitempty"`

	// State: the pairing state, such as Paired.
	State string `json:"state,omitempty"`

	// PrimaryNetworkId: the primary network.
	PrimaryNetworkId string `json:"primaryNetworkId,omitempty"`

	// PrimaryNetworkFriendlyName: the primary network's name.
	PrimaryNetworkFriendlyName string `json:"primaryNetworkFriendlyName,omitempty"`

	// PrimaryFabricFriendlyName: the primary fabric's name.
	PrimaryFabricFriendlyName string `json:"primaryFabricFriendlyName,omitempty"`

	// RecoveryNetworkId: the recovery network.
	RecoveryNetworkId string `json:"recoveryNetworkId,omitempty"`

	// RecoveryNetworkFriendlyName: the recovery network's name.
	RecoveryNetworkFriendlyName string `json:"recoveryNetworkFriendlyName,omitempty"`

	// RecoveryFabricArmId: the recovery fabric's ARM ID.
	RecoveryFabricArmId string `json:"recoveryFabricArmId,omitempty"`

	// RecoveryFabricFriendlyName: the recovery fabric's name.
	RecoveryFabricFriendlyName string `json:"recoveryFabricFriendlyName,omitempty"`

	// InstanceType: AzureToAzure, VmmToAzure or VmmToVmm.
	InstanceType string `json:"instanceType,omitempty"`
}

func init() {
	SchemeBuilder.Register(&VaultsReplicationNetworkMapping{}, &VaultsReplicationNetworkMappingList{})
}
