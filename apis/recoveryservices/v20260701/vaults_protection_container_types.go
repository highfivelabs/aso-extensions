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
// +kubebuilder:printcolumn:name="Registration",type="string",JSONPath=".status.registrationStatus"
// +kubebuilder:printcolumn:name="Severity",type="string",JSONPath=".status.conditions[?(@.type=='Ready')].severity"
// +kubebuilder:printcolumn:name="Reason",type="string",JSONPath=".status.conditions[?(@.type=='Ready')].reason"
// +kubebuilder:printcolumn:name="Message",type="string",JSONPath=".status.conditions[?(@.type=='Ready')].message"
// +kubebuilder:storageversion
// VaultsProtectionContainer is a storage account registered with a Recovery
// Services vault, so that the vault can back up its Azure file shares
// (a VaultsProtectedItem of a file share goes in it). Written by hand
// (docs/plan.md §2 "VaultsProtectionContainer"): ARM keeps it under a fabric
// that is no resource,
// .../vaults/{vault}/backupFabrics/Azure/protectionContainers/{container},
// which ASO's generator cannot own through. Its PUT registers the account
// (ProtectionContainers_Register, long-running) and its DELETE unregisters
// it.
// - ARM URI: /subscriptions/{subscriptionId}/resourceGroups/{resourceGroupName}/providers/Microsoft.RecoveryServices/vaults/{vaultName}/backupFabrics/Azure/protectionContainers/{containerName}
// - Spec: specification/recoveryservicesbackup, stable/2026-07-01, bms.json (ProtectionContainers_Register)
type VaultsProtectionContainer struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`
	Spec              VaultsProtectionContainer_Spec   `json:"spec,omitempty"`
	Status            VaultsProtectionContainer_STATUS `json:"status,omitempty"`
}

var _ conditions.Conditioner = &VaultsProtectionContainer{}

// GetConditions returns the conditions of the resource
func (c *VaultsProtectionContainer) GetConditions() conditions.Conditions {
	return c.Status.Conditions
}

// SetConditions sets the conditions on the resource status
func (c *VaultsProtectionContainer) SetConditions(cs conditions.Conditions) {
	c.Status.Conditions = cs
}

var _ genruntime.ARMOwned = &VaultsProtectionContainer{}

// AzureName is the container's name: spec.azureName, which the reconciler
// derives from the storage account when it first claims the object
// (StorageContainer;Storage;<resource group>;<account>) unless it is given.
func (c *VaultsProtectionContainer) AzureName() string { return c.Spec.AzureName }

// Owner returns the ResourceReference of the owner (the Vault).
func (c *VaultsProtectionContainer) Owner() *genruntime.ResourceReference {
	if c.Spec.Owner == nil {
		return nil
	}
	group, kind := genruntime.LookupOwnerGroupKind(c.Spec)
	return c.Spec.Owner.AsResourceReference(group, kind)
}

var _ conversion.Hub = &VaultsProtectionContainer{}

// Hub marks that this is the hub type for conversion
func (c *VaultsProtectionContainer) Hub() {}

// +kubebuilder:object:root=true
type VaultsProtectionContainerList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []VaultsProtectionContainer `json:"items"`
}

// +kubebuilder:validation:XValidation:rule="!has(oldSelf.azureName) || self.azureName == oldSelf.azureName",message="azureName is immutable"
// +kubebuilder:validation:XValidation:rule="self.owner == oldSelf.owner",message="owner is immutable"
// +kubebuilder:validation:XValidation:rule="self.sourceResourceReference == oldSelf.sourceResourceReference",message="sourceResourceReference is immutable: another storage account is another container"
// +kubebuilder:validation:XValidation:rule="!has(oldSelf.containerType) || (has(self.containerType) && self.containerType == oldSelf.containerType)",message="containerType is immutable"
// +kubebuilder:validation:XValidation:rule="!has(self.accessType) || self.accessType != 'IdentityBased' || has(self.identityInfo)",message="identityInfo is required when accessType is IdentityBased"
// +kubebuilder:validation:XValidation:rule="!has(self.identityInfo) || !has(self.identityInfo.managedIdentityReference) || !has(self.identityInfo.isSystemAssignedIdentity) || !self.identityInfo.isSystemAssignedIdentity",message="identityInfo.managedIdentityReference is for a user-assigned identity: leave it out with isSystemAssignedIdentity"
type VaultsProtectionContainer_Spec struct {
	// AzureName: the container's name in the vault. Defaults to
	// StorageContainer;Storage;<resource group>;<account>, from the storage
	// account, written here when the object is first claimed.
	// +kubebuilder:validation:MaxLength=260
	// +kubebuilder:validation:Pattern="^[^/?#]*$"
	AzureName string `json:"azureName,omitempty"`

	// +kubebuilder:validation:Required
	// Owner: the vault the storage account is registered with. Owner is
	// expected to be a reference to a recoveryservices.azure.hfl.dev/Vault
	// resource, or an ARM ID of a vault.
	Owner *genruntime.KnownResourceReference `group:"recoveryservices.azure.hfl.dev" json:"owner,omitempty" kind:"Vault"`

	// ContainerType: what is registered: StorageContainer (a storage
	// account, for its Azure file shares; the default and so far the only
	// one).
	// +kubebuilder:validation:Enum=StorageContainer
	ContainerType *string `json:"containerType,omitempty"`

	// +kubebuilder:validation:Required
	// SourceResourceReference: the storage account to register (ARM
	// properties.sourceResourceId): a storage.azure.com StorageAccount by
	// group, kind and name, or an ARM ID.
	SourceResourceReference *genruntime.ResourceReference `armReference:"SourceResourceId" json:"sourceResourceReference,omitempty"`

	// AcquireStorageAccountLock: Acquire (Azure puts a delete lock on the
	// storage account while it is registered, as its portal does) or
	// NotAcquire (the default here: a lock would keep the storage account's
	// own object from being deleted).
	// +kubebuilder:validation:Enum=Acquire;NotAcquire
	AcquireStorageAccountLock *string `json:"acquireStorageAccountLock,omitempty"`

	// AccessType: how the vault reaches the storage account: KeyBased (the
	// account's keys) or IdentityBased (a managed identity, identityInfo).
	// +kubebuilder:validation:Enum=KeyBased;IdentityBased
	AccessType *string `json:"accessType,omitempty"`

	// IdentityInfo: the vault's managed identity that reaches the account,
	// when accessType is IdentityBased.
	IdentityInfo *ContainerIdentityInfo `json:"identityInfo,omitempty"`
}

// ContainerIdentityInfo names the vault's managed identity a container is
// reached with.
type ContainerIdentityInfo struct {
	// IsSystemAssignedIdentity: true for the vault's system-assigned
	// identity; false for a user-assigned one (managedIdentityReference).
	IsSystemAssignedIdentity *bool `json:"isSystemAssignedIdentity,omitempty"`

	// ManagedIdentityReference: the user-assigned identity (ARM
	// managedIdentityResourceId): a managedidentity.azure.com
	// UserAssignedIdentity by group, kind and name, or an ARM ID.
	ManagedIdentityReference *genruntime.ResourceReference `armReference:"ManagedIdentityResourceId" json:"managedIdentityReference,omitempty"`
}

// OriginalVersion returns the original API version used to create the resource.
func (spec *VaultsProtectionContainer_Spec) OriginalVersion() string {
	return GroupVersion.Version
}

// SetAzureName sets the Azure name of the resource
func (spec *VaultsProtectionContainer_Spec) SetAzureName(azureName string) {
	spec.AzureName = azureName
}

// VaultsProtectionContainer_STATUS is the container as Azure reports it.
type VaultsProtectionContainer_STATUS struct {
	// Conditions: The observed state of the resource
	Conditions []conditions.Condition `json:"conditions,omitempty"`

	// Id: the container's ARM ID.
	Id string `json:"id,omitempty"`

	// Name: the container's name.
	Name string `json:"name,omitempty"`

	// ContainerType: StorageContainer.
	ContainerType string `json:"containerType,omitempty"`

	// BackupManagementType: AzureStorage.
	BackupManagementType string `json:"backupManagementType,omitempty"`

	// FriendlyName: the storage account's name.
	FriendlyName string `json:"friendlyName,omitempty"`

	// SourceResourceId: the storage account's ARM ID.
	SourceResourceId string `json:"sourceResourceId,omitempty"`

	// RegistrationStatus: Registered once the vault holds the account.
	RegistrationStatus string `json:"registrationStatus,omitempty"`

	// HealthStatus: the container's health, such as Healthy.
	HealthStatus string `json:"healthStatus,omitempty"`

	// ProtectedItemCount: how many file shares of the account the vault
	// backs up.
	ProtectedItemCount *int64 `json:"protectedItemCount,omitempty"`

	// AcquireStorageAccountLock: whether Azure holds a lock on the account.
	AcquireStorageAccountLock string `json:"acquireStorageAccountLock,omitempty"`

	// AccessType: KeyBased or IdentityBased.
	AccessType string `json:"accessType,omitempty"`

	// IdentityInfo: the identity the vault reaches the account with.
	IdentityInfo *ContainerIdentityInfo_STATUS `json:"identityInfo,omitempty"`
}

// ContainerIdentityInfo_STATUS is a container's identity as Azure holds it.
type ContainerIdentityInfo_STATUS struct {
	IsSystemAssignedIdentity  *bool  `json:"isSystemAssignedIdentity,omitempty"`
	ManagedIdentityResourceId string `json:"managedIdentityResourceId,omitempty"`
}

func init() {
	SchemeBuilder.Register(&VaultsProtectionContainer{}, &VaultsProtectionContainerList{})
}
