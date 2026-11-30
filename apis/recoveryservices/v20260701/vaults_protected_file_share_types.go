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
// +kubebuilder:printcolumn:name="Protection",type="string",JSONPath=".status.protectionState"
// +kubebuilder:printcolumn:name="Severity",type="string",JSONPath=".status.conditions[?(@.type=='Ready')].severity"
// +kubebuilder:printcolumn:name="Reason",type="string",JSONPath=".status.conditions[?(@.type=='Ready')].reason"
// +kubebuilder:printcolumn:name="Message",type="string",JSONPath=".status.conditions[?(@.type=='Ready')].message"
// +kubebuilder:storageversion
// VaultsProtectedFileShare is an Azure file share a Recovery Services vault
// backs up (an AzureFileShareProtectedItem), in the protection container of
// its storage account (a VaultsProtectionContainer). Written by hand
// (docs/plan.md §2 "VaultsProtectedFileShare"): ARM keeps it under a fabric
// that is no resource,
// .../vaults/{vault}/backupFabrics/Azure/protectionContainers/{container}/protectedItems/{item},
// and Azure names the item itself (azurefileshare;<id>), so the reconciler
// finds the name (an inquiry of the container, then the vault's protectable
// items) before its first PUT and records it in spec.azureName.
// - ARM URI: /subscriptions/{subscriptionId}/resourceGroups/{resourceGroupName}/providers/Microsoft.RecoveryServices/vaults/{vaultName}/backupFabrics/Azure/protectionContainers/{containerName}/protectedItems/{protectedItemName}
// - Spec: specification/recoveryservicesbackup, stable/2026-07-01, bms.json (ProtectedItems_CreateOrUpdate, AzureFileshareProtectedItem)
type VaultsProtectedFileShare struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`
	Spec              VaultsProtectedFileShare_Spec   `json:"spec,omitempty"`
	Status            VaultsProtectedFileShare_STATUS `json:"status,omitempty"`
}

var _ conditions.Conditioner = &VaultsProtectedFileShare{}

// GetConditions returns the conditions of the resource
func (s *VaultsProtectedFileShare) GetConditions() conditions.Conditions {
	return s.Status.Conditions
}

// SetConditions sets the conditions on the resource status
func (s *VaultsProtectedFileShare) SetConditions(c conditions.Conditions) {
	s.Status.Conditions = c
}

var _ genruntime.ARMOwned = &VaultsProtectedFileShare{}

// AzureName is the protected item's name: spec.azureName, which Azure
// assigns (azurefileshare;<id>) and the reconciler records before its first
// PUT.
func (s *VaultsProtectedFileShare) AzureName() string { return s.Spec.AzureName }

// Owner returns the ResourceReference of the owner (the Vault).
func (s *VaultsProtectedFileShare) Owner() *genruntime.ResourceReference {
	if s.Spec.Owner == nil {
		return nil
	}
	group, kind := genruntime.LookupOwnerGroupKind(s.Spec)
	return s.Spec.Owner.AsResourceReference(group, kind)
}

var _ conversion.Hub = &VaultsProtectedFileShare{}

// Hub marks that this is the hub type for conversion
func (s *VaultsProtectedFileShare) Hub() {}

// +kubebuilder:object:root=true
type VaultsProtectedFileShareList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []VaultsProtectedFileShare `json:"items"`
}

// +kubebuilder:validation:XValidation:rule="!has(oldSelf.azureName) || self.azureName == oldSelf.azureName",message="azureName is immutable"
// +kubebuilder:validation:XValidation:rule="!has(oldSelf.containerName) || self.containerName == oldSelf.containerName",message="containerName is immutable"
// +kubebuilder:validation:XValidation:rule="self.owner == oldSelf.owner",message="owner is immutable"
// +kubebuilder:validation:XValidation:rule="self.sourceResourceReference == oldSelf.sourceResourceReference",message="sourceResourceReference is immutable: another file share is another protected item"
// +kubebuilder:validation:XValidation:rule="has(self.policyReference) || (has(self.protectionState) && self.protectionState == 'ProtectionStopped')",message="policyReference is required unless protectionState is ProtectionStopped"
type VaultsProtectedFileShare_Spec struct {
	// AzureName: the protected item's name in the container, which Azure
	// assigns (azurefileshare;<id>). Left empty, the reconciler finds it and
	// writes it here before its first PUT.
	// +kubebuilder:validation:MaxLength=260
	// +kubebuilder:validation:Pattern="^[^/?#]*$"
	AzureName string `json:"azureName,omitempty"`

	// ContainerName: the protection container of the share's storage
	// account (a VaultsProtectionContainer). Defaults to
	// StorageContainer;Storage;<resource group>;<account>, from the share,
	// written here when the object is first claimed.
	// +kubebuilder:validation:MaxLength=260
	// +kubebuilder:validation:Pattern="^[^/?#]*$"
	ContainerName string `json:"containerName,omitempty"`

	// +kubebuilder:validation:Required
	// Owner: the vault that backs the share up. Owner is expected to be a
	// reference to a recoveryservices.azure.hfl.dev/Vault resource, or an
	// ARM ID of a vault.
	Owner *genruntime.KnownResourceReference `group:"recoveryservices.azure.hfl.dev" json:"owner,omitempty" kind:"Vault"`

	// +kubebuilder:validation:Required
	// SourceResourceReference: the file share to back up: a
	// storage.azure.com StorageAccountsFileServicesShare by group, kind and
	// name, or its ARM ID
	// (.../storageAccounts/{account}/fileServices/default/shares/{share}).
	// Azure is sent its storage account (properties.sourceResourceId) and
	// finds the share by name.
	SourceResourceReference *genruntime.ResourceReference `armReference:"SourceResourceId" json:"sourceResourceReference,omitempty"`

	// PolicyReference: the backup policy (ARM properties.policyId), a
	// recoveryservices.azure.hfl.dev VaultsBackupPolicy of the same vault for
	// Azure file shares, or an ARM ID. Required unless protectionState is
	// ProtectionStopped.
	PolicyReference *genruntime.ResourceReference `armReference:"PolicyId" json:"policyReference,omitempty"`

	// ProtectionState: Protected (the default: back up on the policy's
	// schedule), BackupsSuspended (keep the recovery points, take no new
	// backups) or ProtectionStopped (stop protection and retain the data).
	// +kubebuilder:validation:Enum=Protected;BackupsSuspended;ProtectionStopped
	ProtectionState *string `json:"protectionState,omitempty"`
}

// OriginalVersion returns the original API version used to create the resource.
func (spec *VaultsProtectedFileShare_Spec) OriginalVersion() string {
	return GroupVersion.Version
}

// SetAzureName sets the Azure name of the resource
func (spec *VaultsProtectedFileShare_Spec) SetAzureName(azureName string) {
	spec.AzureName = azureName
}

// VaultsProtectedFileShare_STATUS is the protected file share as Azure
// reports it.
type VaultsProtectedFileShare_STATUS struct {
	// Conditions: The observed state of the resource
	Conditions []conditions.Condition `json:"conditions,omitempty"`

	// Id: the protected item's ARM ID.
	Id string `json:"id,omitempty"`

	// Name: the protected item's name (azurefileshare;<id>).
	Name string `json:"name,omitempty"`

	// ContainerName: the container, as Azure names it in the item.
	ContainerName string `json:"containerName,omitempty"`

	// ProtectedItemType: AzureFileShareProtectedItem.
	ProtectedItemType string `json:"protectedItemType,omitempty"`

	// BackupManagementType: AzureStorage.
	BackupManagementType string `json:"backupManagementType,omitempty"`

	// WorkloadType: AzureFileShare.
	WorkloadType string `json:"workloadType,omitempty"`

	// FriendlyName: the share's name.
	FriendlyName string `json:"friendlyName,omitempty"`

	// SourceResourceId: the ARM ID of the share's storage account.
	SourceResourceId string `json:"sourceResourceId,omitempty"`

	// PolicyId: the ARM ID of the backup policy.
	PolicyId string `json:"policyId,omitempty"`

	// ProtectionState: Protected, IRPending (before the first backup),
	// ProtectionStopped, BackupsSuspended, ProtectionError, ProtectionPaused.
	ProtectionState string `json:"protectionState,omitempty"`

	// ProtectionStatus: the item's protection health, such as Healthy.
	ProtectionStatus string `json:"protectionStatus,omitempty"`

	// LastBackupStatus: the result of the last backup.
	LastBackupStatus string `json:"lastBackupStatus,omitempty"`

	// LastBackupTime: when the last backup ran.
	LastBackupTime string `json:"lastBackupTime,omitempty"`
}

func init() {
	SchemeBuilder.Register(&VaultsProtectedFileShare{}, &VaultsProtectedFileShareList{})
}
