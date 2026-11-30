// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package v20260901

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/conversion"

	"github.com/Azure/azure-service-operator/v2/pkg/genruntime"
	"github.com/Azure/azure-service-operator/v2/pkg/genruntime/conditions"
)

// ImmutabilityPolicyName is the only name a container's immutability policy
// has.
const ImmutabilityPolicyName = "default"

// +kubebuilder:object:root=true
// +kubebuilder:resource:categories={azure,storage,hfl}
// +kubebuilder:subresource:status
// +kubebuilder:printcolumn:name="Ready",type="string",JSONPath=".status.conditions[?(@.type=='Ready')].status"
// +kubebuilder:printcolumn:name="State",type="string",JSONPath=".status.state"
// +kubebuilder:printcolumn:name="Days",type="integer",JSONPath=".status.immutabilityPeriodSinceCreationInDays"
// +kubebuilder:printcolumn:name="Severity",type="string",JSONPath=".status.conditions[?(@.type=='Ready')].severity"
// +kubebuilder:printcolumn:name="Reason",type="string",JSONPath=".status.conditions[?(@.type=='Ready')].reason"
// +kubebuilder:printcolumn:name="Message",type="string",JSONPath=".status.conditions[?(@.type=='Ready')].message"
// +kubebuilder:storageversion
// StorageAccountsBlobServicesContainersImmutabilityPolicy is a blob
// container's time-based retention policy (WORM): blobs cannot be changed or
// deleted until they are older than the period.
// Written by hand (docs/plan.md f96): Azure requires the policy's ETag in
// If-Match on its DELETE and on the lock and extend actions (POST), which
// ASO's generic reconciler never sends; a locked policy takes no PUT and
// cannot be deleted. Reconciled on ASO's generic reconciler with ASO's ARM
// connection, with the credential ASO picks for the object.
//
// Locking (spec.locked) is irreversible: a locked policy can only be
// extended (a longer period), never shortened, unlocked or deleted, and a
// container holding blobs under it, and so its storage account, cannot be
// deleted until they have all expired. Deleting the object of a locked
// policy is refused until it carries
// serviceoperator.azure.com/reconcile-policy: detach-on-delete.
// - ARM URI: /subscriptions/{subscriptionId}/resourceGroups/{resourceGroupName}/providers/Microsoft.Storage/storageAccounts/{accountName}/blobServices/default/containers/{containerName}/immutabilityPolicies/default
// - Spec: specification/storage, stable/2026-09-01 (BlobContainers_CreateOrUpdateImmutabilityPolicy)
type StorageAccountsBlobServicesContainersImmutabilityPolicy struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`
	Spec              StorageAccountsBlobServicesContainersImmutabilityPolicy_Spec   `json:"spec,omitempty"`
	Status            StorageAccountsBlobServicesContainersImmutabilityPolicy_STATUS `json:"status,omitempty"`
}

var _ conditions.Conditioner = &StorageAccountsBlobServicesContainersImmutabilityPolicy{}

// GetConditions returns the conditions of the resource
func (p *StorageAccountsBlobServicesContainersImmutabilityPolicy) GetConditions() conditions.Conditions {
	return p.Status.Conditions
}

// SetConditions sets the conditions on the resource status
func (p *StorageAccountsBlobServicesContainersImmutabilityPolicy) SetConditions(c conditions.Conditions) {
	p.Status.Conditions = c
}

var _ genruntime.ARMOwned = &StorageAccountsBlobServicesContainersImmutabilityPolicy{}

// AzureName is always "default".
func (p *StorageAccountsBlobServicesContainersImmutabilityPolicy) AzureName() string {
	return ImmutabilityPolicyName
}

// Owner returns the ResourceReference of the owner (the container).
func (p *StorageAccountsBlobServicesContainersImmutabilityPolicy) Owner() *genruntime.ResourceReference {
	if p.Spec.Owner == nil {
		return nil
	}
	group, kind := genruntime.LookupOwnerGroupKind(p.Spec)
	return p.Spec.Owner.AsResourceReference(group, kind)
}

var _ conversion.Hub = &StorageAccountsBlobServicesContainersImmutabilityPolicy{}

// Hub marks that this is the hub type for conversion
func (p *StorageAccountsBlobServicesContainersImmutabilityPolicy) Hub() {}

// +kubebuilder:object:root=true
type StorageAccountsBlobServicesContainersImmutabilityPolicyList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []StorageAccountsBlobServicesContainersImmutabilityPolicy `json:"items"`
}

// +kubebuilder:validation:XValidation:rule="self.owner == oldSelf.owner",message="owner is immutable"
// +kubebuilder:validation:XValidation:rule="!(self.allowProtectedAppendWrites && self.allowProtectedAppendWritesAll)",message="allowProtectedAppendWrites and allowProtectedAppendWritesAll are mutually exclusive"
// +kubebuilder:validation:XValidation:rule="!oldSelf.locked || self.locked",message="a locked immutability policy cannot be unlocked"
// +kubebuilder:validation:XValidation:rule="!oldSelf.locked || (self.immutabilityPeriodSinceCreationInDays >= oldSelf.immutabilityPeriodSinceCreationInDays && self.allowProtectedAppendWrites == oldSelf.allowProtectedAppendWrites && self.allowProtectedAppendWritesAll == oldSelf.allowProtectedAppendWritesAll)",message="a locked immutability policy can only be extended: its period cannot shorten and its append-write settings cannot change"
type StorageAccountsBlobServicesContainersImmutabilityPolicy_Spec struct {
	// +kubebuilder:validation:Required
	// Owner: the blob container. Owner is expected to be a reference to a
	// storage.azure.com/StorageAccountsBlobServicesContainer resource, or
	// an ARM ID of a container.
	Owner *genruntime.KnownResourceReference `group:"storage.azure.com" json:"owner,omitempty" kind:"StorageAccountsBlobServicesContainer"`

	// +kubebuilder:validation:Required
	// +kubebuilder:validation:Minimum=1
	// ImmutabilityPeriodSinceCreationInDays: how long, in days from its
	// creation, a blob cannot be changed or deleted. Once locked it can
	// only grow (Azure's extend).
	ImmutabilityPeriodSinceCreationInDays int `json:"immutabilityPeriodSinceCreationInDays"`

	// AllowProtectedAppendWrites: new blocks may be appended to append
	// blobs (existing ones stay protected). Cannot change once locked.
	// +kubebuilder:default=false
	AllowProtectedAppendWrites bool `json:"allowProtectedAppendWrites"`

	// AllowProtectedAppendWritesAll: new blocks may be appended to append
	// and block blobs. Mutually exclusive with allowProtectedAppendWrites.
	// Cannot change once locked.
	// +kubebuilder:default=false
	AllowProtectedAppendWritesAll bool `json:"allowProtectedAppendWritesAll"`

	// Locked: lock the policy (Azure's lock action). IRREVERSIBLE: a locked
	// policy can never be unlocked, shortened or deleted, only extended,
	// and its container and storage account cannot be deleted while blobs
	// under it have not expired. Test with locked false first.
	// +kubebuilder:default=false
	Locked bool `json:"locked"`
}

// OriginalVersion returns the original API version used to create the resource.
func (spec *StorageAccountsBlobServicesContainersImmutabilityPolicy_Spec) OriginalVersion() string {
	return GroupVersion.Version
}

// SetAzureName does nothing: the policy's name is always "default".
func (spec *StorageAccountsBlobServicesContainersImmutabilityPolicy_Spec) SetAzureName(string) {}

// StorageAccountsBlobServicesContainersImmutabilityPolicy_STATUS is the
// policy as Azure reports it.
type StorageAccountsBlobServicesContainersImmutabilityPolicy_STATUS struct {
	// Conditions: The observed state of the resource
	Conditions []conditions.Condition `json:"conditions,omitempty"`

	// Id: the policy's ARM ID.
	Id string `json:"id,omitempty"`

	// State: Unlocked or Locked.
	State string `json:"state,omitempty"`

	// Etag: the policy's ETag, as Azure last reported it.
	Etag string `json:"etag,omitempty"`

	// ImmutabilityPeriodSinceCreationInDays: the period Azure holds.
	ImmutabilityPeriodSinceCreationInDays int `json:"immutabilityPeriodSinceCreationInDays,omitempty"`

	// AllowProtectedAppendWrites: as Azure holds it.
	AllowProtectedAppendWrites bool `json:"allowProtectedAppendWrites,omitempty"`

	// AllowProtectedAppendWritesAll: as Azure holds it.
	AllowProtectedAppendWritesAll bool `json:"allowProtectedAppendWritesAll,omitempty"`
}

func init() {
	SchemeBuilder.Register(&StorageAccountsBlobServicesContainersImmutabilityPolicy{}, &StorageAccountsBlobServicesContainersImmutabilityPolicyList{})
}
