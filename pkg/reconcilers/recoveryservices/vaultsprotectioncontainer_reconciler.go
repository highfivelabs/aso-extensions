// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package recoveryservices

import (
	"context"
	"net/url"
	"strings"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore/arm"
	"github.com/go-logr/logr"
	"github.com/rotisserie/eris"
	"k8s.io/client-go/tools/record"
	ctrl "sigs.k8s.io/controller-runtime"

	"github.com/Azure/azure-service-operator/v2/pkg/common/annotations"
	"github.com/Azure/azure-service-operator/v2/pkg/genruntime"
	"github.com/Azure/azure-service-operator/v2/pkg/genruntime/conditions"
	"github.com/Azure/azure-service-operator/v2/pkg/outoftree"

	rsv "github.com/highfivelabs/aso-extensions/apis/recoveryservices/v20260701"
	"github.com/highfivelabs/aso-extensions/pkg/policy"
)

// VaultsProtectionContainer: a storage account registered with a Recovery
// Services vault (Microsoft.RecoveryServices/vaults/backupFabrics/protectionContainers,
// API 2026-07-01), so the vault can back up its file shares. Azure's flow
// (its REST guide for backing up Azure file shares): refresh the vault's
// view of the subscription's storage accounts (POST
// backupFabrics/Azure/refreshContainers with a filter for AzureStorage),
// then register the account (PUT of the container, long-running); a change
// of how the vault reaches the account is a re-registration (the same PUT
// with operationType Reregister); DELETE unregisters it, which Azure
// refuses while the container holds protected items.

const (
	// ContainerResourceType is the protection container's ARM type.
	ContainerResourceType = "Microsoft.RecoveryServices/vaults/backupFabrics/protectionContainers"
	storageAccountType    = "Microsoft.Storage/storageAccounts"
	storageContainerType  = "StorageContainer"
	azureStorage          = "AzureStorage"
)

// azureStorageFilter is the OData filter of the storage-account requests
// (refresh, protectable and protected items).
var azureStorageFilter = "$filter=" + url.QueryEscape("backupManagementType eq 'AzureStorage'")

var _ genruntime.Reconciler = &VaultsProtectionContainerReconciler{}

type VaultsProtectionContainerReconciler struct {
	armCommon
}

func NewVaultsProtectionContainerReconciler(
	kubeClient outoftree.KubeClient,
	resourceResolver *outoftree.Resolver,
	positiveConditions *conditions.PositiveConditionBuilder,
	connectionFactory outoftree.ARMConnectionFactory,
) *VaultsProtectionContainerReconciler {
	return &VaultsProtectionContainerReconciler{armCommon: newARMCommon(kubeClient, resourceResolver, positiveConditions, connectionFactory)}
}

func asContainer(obj genruntime.MetaObject) (*rsv.VaultsProtectionContainer, error) {
	c, ok := obj.(*rsv.VaultsProtectionContainer)
	if !ok {
		return nil, eris.Errorf("cannot modify resource that is not of type *VaultsProtectionContainer. Type is %T", obj)
	}
	return c, nil
}

// StorageContainerName is the name Azure gives a storage account's
// protection container: StorageContainer;Storage;<resource group>;<account>.
func StorageContainerName(accountID string) (string, error) {
	id, err := arm.ParseResourceID(accountID)
	if err != nil {
		return "", eris.Wrapf(err, "parsing the storage account's ARM ID %q", accountID)
	}
	if !strings.EqualFold(id.ResourceType.String(), storageAccountType) {
		return "", eris.Errorf("%q is a %s, not a storage account (%s)", accountID, id.ResourceType.String(), storageAccountType)
	}
	return "StorageContainer;Storage;" + id.ResourceGroupName + ";" + id.Name, nil
}

// ContainerID is a protection container's ARM ID under a vault.
func ContainerID(vaultID, container string) string {
	return strings.TrimRight(vaultID, "/") + "/backupFabrics/" + fabric + "/protectionContainers/" + container
}

// Claim waits for a Ready vault and sets the owner reference, names the
// container from the storage account when the spec does not (recorded in
// the spec, so it never moves), and records the container's ARM ID.
func (r *VaultsProtectionContainerReconciler) Claim(ctx context.Context, log logr.Logger, _ record.EventRecorder, obj genruntime.MetaObject) error {
	c, err := asContainer(obj)
	if err != nil {
		return err
	}
	if err := r.ClaimResource(ctx, log, c); err != nil {
		return err
	}
	vaultID, err := r.ownerID(ctx, c)
	if err != nil {
		return err
	}
	accountID, err := r.resolve(ctx, c, c.Spec.SourceResourceReference, "sourceResourceReference")
	if err != nil {
		return err
	}
	name, err := StorageContainerName(accountID)
	if err != nil {
		return conditions.NewReadyConditionImpactingError(err, conditions.ConditionSeverityError, conditions.ReasonFailed)
	}
	if c.Spec.AzureName == "" {
		c.Spec.AzureName = name
		log.V(1).Info("Named the protection container from its storage account", "container", name)
	}
	genruntime.AddAnnotation(c, genruntime.ResourceIDAnnotation, ContainerID(vaultID, c.Spec.AzureName))
	return nil
}

// container is the part of a protection container read and sent here.
type container struct {
	ID         string              `json:"id,omitempty"`
	Name       string              `json:"name,omitempty"`
	Properties containerProperties `json:"properties"`
}

type containerProperties struct {
	ContainerType             string             `json:"containerType"`
	BackupManagementType      string             `json:"backupManagementType,omitempty"`
	FriendlyName              string             `json:"friendlyName,omitempty"`
	SourceResourceID          string             `json:"sourceResourceId,omitempty"`
	AcquireStorageAccountLock string             `json:"acquireStorageAccountLock,omitempty"`
	AccessType                string             `json:"accessType,omitempty"`
	IdentityInfo              *containerIdentity `json:"identityInfo,omitempty"`
	OperationType             string             `json:"operationType,omitempty"`
	RegistrationStatus        string             `json:"registrationStatus,omitempty"`
	HealthStatus              string             `json:"healthStatus,omitempty"`
	ProtectedItemCount        *int64             `json:"protectedItemCount,omitempty"`
}

type containerIdentity struct {
	IsSystemAssignedIdentity  *bool  `json:"isSystemAssignedIdentity,omitempty"`
	ManagedIdentityResourceID string `json:"managedIdentityResourceId,omitempty"`
}

// desired is the registration's body: the storage account, the lock
// (NotAcquire unless asked) and how the vault reaches the account.
func (r *VaultsProtectionContainerReconciler) desired(ctx context.Context, c *rsv.VaultsProtectionContainer) (*container, error) {
	accountID, err := r.resolve(ctx, c, c.Spec.SourceResourceReference, "sourceResourceReference")
	if err != nil {
		return nil, err
	}
	parsed, err := arm.ParseResourceID(accountID)
	if err != nil {
		return nil, conditions.NewReadyConditionImpactingError(eris.Wrapf(err, "parsing %q", accountID), conditions.ConditionSeverityError, conditions.ReasonFailed)
	}
	p := containerProperties{
		ContainerType:             storageContainerType,
		BackupManagementType:      azureStorage,
		FriendlyName:              parsed.Name,
		SourceResourceID:          accountID,
		AcquireStorageAccountLock: "NotAcquire",
	}
	if c.Spec.AcquireStorageAccountLock != nil {
		p.AcquireStorageAccountLock = *c.Spec.AcquireStorageAccountLock
	}
	if c.Spec.AccessType != nil {
		p.AccessType = *c.Spec.AccessType
	}
	if i := c.Spec.IdentityInfo; i != nil {
		p.IdentityInfo = &containerIdentity{IsSystemAssignedIdentity: i.IsSystemAssignedIdentity}
		if i.ManagedIdentityReference != nil {
			if p.IdentityInfo.ManagedIdentityResourceID, err = r.resolve(ctx, c, i.ManagedIdentityReference, "identityInfo.managedIdentityReference"); err != nil {
				return nil, err
			}
		}
	}
	return &container{Properties: p}, nil
}

// containerMatches is whether Azure's container is registered as body asks.
// The lock and access are compared only when Azure reports them (a
// registration it made before they existed reports neither).
func containerMatches(current, body *container) bool {
	return len(containerDiff(current, body)) == 0
}

func containerDiff(current, body *container) []string {
	c, d := current.Properties, body.Properties
	var fields []string
	if !strings.EqualFold(c.RegistrationStatus, "Registered") {
		fields = append(fields, "status.registrationStatus")
	}
	if !strings.EqualFold(c.SourceResourceID, d.SourceResourceID) {
		fields = append(fields, "spec.sourceResourceReference")
	}
	if c.AcquireStorageAccountLock != "" && !strings.EqualFold(c.AcquireStorageAccountLock, d.AcquireStorageAccountLock) {
		fields = append(fields, "spec.acquireStorageAccountLock")
	}
	if d.AccessType != "" && !strings.EqualFold(c.AccessType, d.AccessType) {
		fields = append(fields, "spec.accessType")
	}
	if d.IdentityInfo != nil {
		got := c.IdentityInfo
		if got == nil {
			got = &containerIdentity{}
		}
		if boolOf(got.IsSystemAssignedIdentity) != boolOf(d.IdentityInfo.IsSystemAssignedIdentity) ||
			!strings.EqualFold(got.ManagedIdentityResourceID, d.IdentityInfo.ManagedIdentityResourceID) {
			fields = append(fields, "spec.identityInfo")
		}
	}
	return fields
}

func (r *VaultsProtectionContainerReconciler) CreateOrUpdate(
	ctx context.Context,
	log logr.Logger,
	_ record.EventRecorder,
	obj genruntime.MetaObject,
	_ annotations.ResolvedReconcilePolicies,
) (ctrl.Result, error) {
	c, err := asContainer(obj)
	if err != nil {
		return ctrl.Result{}, err
	}
	id, err := claimedID(c)
	if err != nil {
		return ctrl.Result{}, err
	}
	client, err := r.connection(ctx, c, ContainerResourceType, id)
	if err != nil {
		return ctrl.Result{}, err
	}

	refreshed := false
	if pollerID, token, pending := pollerOf(c); pending {
		done, w, err := resume(ctx, client, pollerID, token)
		if err != nil {
			if terminal(err) {
				clearPoller(c)
			}
			return ctrl.Result{}, classify(err, "following the "+pollerID+" operation")
		}
		if !done {
			return ctrl.Result{RequeueAfter: w}, nil
		}
		clearPoller(c)
		refreshed = pollerID == pollerRefresh
	}

	body, err := r.desired(ctx, c)
	if err != nil {
		return ctrl.Result{}, err
	}
	current := &container{}
	_, err = client.GetByID(ctx, id, rsv.APIVersion, current)
	exists := err == nil
	if err != nil && !isNotFound(err) {
		return ctrl.Result{}, classify(err, "reading the protection container")
	}
	if exists && containerMatches(current, body) {
		writeContainerStatus(c, current)
		return ctrl.Result{}, nil
	}
	if exists && strings.EqualFold(current.Properties.RegistrationStatus, "Registered") {
		// A change of a registered container is a re-registration.
		body.Properties.OperationType = "Reregister"
	}

	if !exists && !refreshed {
		// Azure's flow for a new storage account: refresh the vault's view
		// of the subscription's storage accounts first.
		fabricID := id[:strings.Index(strings.ToLower(id), "/protectioncontainers/")]
		log.V(0).Info("Refreshing the vault's storage containers", "fabric", fabricID)
		resp, err := client.BeginPostActionByID(ctx, fabricID, "refreshContainers?"+azureStorageFilter, rsv.APIVersion)
		if err != nil {
			return ctrl.Result{}, classify(err, "refreshing the vault's storage containers")
		}
		if !resp.Poller.Done() {
			return wait(c, pollerRefresh, resp.Poller.ResumeToken, resp.RawResponse)
		}
	}

	log.V(0).Info("Registering the storage account", "id", id, "operation", body.Properties.OperationType)
	resp, err := client.BeginCreateOrUpdateByID(ctx, id, rsv.APIVersion, body)
	if err != nil {
		return ctrl.Result{}, classify(err, "registering the storage account")
	}
	if !resp.Poller.Done() {
		return wait(c, pollerCreate, resp.Poller.ResumeToken, resp.RawResponse)
	}
	if _, err := resp.Poller.Result(ctx); err != nil {
		return ctrl.Result{}, classify(err, "registering the storage account")
	}
	return ctrl.Result{}, r.readStatus(ctx, client, c, id, false)
}

func (r *VaultsProtectionContainerReconciler) readStatus(ctx context.Context, client *outoftree.GenericClient, c *rsv.VaultsProtectionContainer, id string, observe bool) error {
	current := &container{}
	if _, err := client.GetByID(ctx, id, rsv.APIVersion, current); err != nil {
		if isNotFound(err) {
			err = eris.Errorf("protection container %s does not exist", id)
			return conditions.NewReadyConditionImpactingError(err, conditions.ConditionSeverityWarning, conditions.ReasonAzureResourceNotFound)
		}
		return classify(err, "reading the protection container")
	}
	writeContainerStatus(c, current)
	if !observe {
		return nil
	}
	want, err := r.desired(ctx, c)
	if err != nil {
		return err
	}
	return policy.Drifted(containerDiff(current, want)...)
}

func writeContainerStatus(c *rsv.VaultsProtectionContainer, current *container) {
	p := current.Properties
	s := &c.Status
	s.Id, s.Name = current.ID, current.Name
	s.ContainerType = p.ContainerType
	s.BackupManagementType = p.BackupManagementType
	s.FriendlyName = p.FriendlyName
	s.SourceResourceId = p.SourceResourceID
	s.RegistrationStatus = p.RegistrationStatus
	s.HealthStatus = p.HealthStatus
	s.ProtectedItemCount = p.ProtectedItemCount
	s.AcquireStorageAccountLock = p.AcquireStorageAccountLock
	s.AccessType = p.AccessType
	s.IdentityInfo = nil
	if i := p.IdentityInfo; i != nil {
		s.IdentityInfo = &rsv.ContainerIdentityInfo_STATUS{IsSystemAssignedIdentity: i.IsSystemAssignedIdentity, ManagedIdentityResourceId: i.ManagedIdentityResourceID}
	}
}

// Delete unregisters the storage account (Azure's DELETE), from the ARM ID
// recorded at the claim. Azure refuses while the container holds protected
// items (soft-deleted ones too, for the vault's retention days); the
// refusal is a warning, retried.
func (r *VaultsProtectionContainerReconciler) Delete(ctx context.Context, log logr.Logger, _ record.EventRecorder, obj genruntime.MetaObject) (ctrl.Result, error) {
	c, err := asContainer(obj)
	if err != nil {
		return ctrl.Result{}, err
	}
	id, ok := c.GetAnnotations()[genruntime.ResourceIDAnnotation]
	if !ok || id == "" {
		return ctrl.Result{}, nil
	}
	client, err := r.connection(ctx, c, ContainerResourceType, id)
	if err != nil {
		return ctrl.Result{}, err
	}
	log.V(0).Info("Unregistering the storage account", "id", id)
	return deleteByID(ctx, client, c, id, rsv.APIVersion, "protection container")
}

func (r *VaultsProtectionContainerReconciler) UpdateStatus(ctx context.Context, _ logr.Logger, _ record.EventRecorder, obj genruntime.MetaObject, _ annotations.ResolvedReconcilePolicies) error {
	return r.inspect(ctx, obj, false)
}

func (r *VaultsProtectionContainerReconciler) Observe(ctx context.Context, _ logr.Logger, obj genruntime.MetaObject) error {
	return r.inspect(ctx, obj, true)
}

func (r *VaultsProtectionContainerReconciler) inspect(ctx context.Context, obj genruntime.MetaObject, observe bool) error {
	c, err := asContainer(obj)
	if err != nil {
		return err
	}
	id, err := claimedID(c)
	if err != nil {
		return err
	}
	client, err := r.connection(ctx, c, ContainerResourceType, id)
	if err != nil {
		return err
	}
	return r.readStatus(ctx, client, c, id, observe)
}
