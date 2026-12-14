// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

// Package recoveryservices reconciles VaultsProtectedItem: backup turned on
// for an Azure virtual machine in a Recovery Services vault
// (Microsoft.RecoveryServices/vaults/backupFabrics/protectionContainers/protectedItems,
// API 2026-07-01). ASO's generator cannot own it (the fixed backupFabrics/Azure
// segment is no resource, so ASO's owner chain cannot build its ARM ID), so it
// is written by hand on ASO's generic reconciler: it honours ASO's
// annotations (reconcile-policy, credential-from) and conditions, claims as
// ASO does (waits for a Ready vault, then sets the owner reference), and
// calls Resource Manager through ASO's own ARM client and connection factory
// with the credential ASO picks for the object. PUT and DELETE are
// long-running; a pending operation is kept in ASO's poller annotations and
// followed on the next reconcile, as ASO's ARM reconciler does.
//
// Azure's documented flow for a virtual machine is: refresh the vault's view
// of the subscription's machines (POST backupFabrics/Azure/refreshContainers),
// then PUT the protected item; Azure registers the machine's protection
// container itself. The reconciler refreshes once before it first PUTs an
// item Azure does not have.
package recoveryservices

import (
	"context"
	"sort"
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

const (
	// ResourceType is the protected item's ARM type.
	ResourceType = "Microsoft.RecoveryServices/vaults/backupFabrics/protectionContainers/protectedItems"
	// virtualMachineType is the ARM type of what a protected item backs up.
	virtualMachineType = "Microsoft.Compute/virtualMachines"
	// fabric is the only backup fabric of Azure resources.
	fabric = "Azure"
)

var _ genruntime.Reconciler = &VaultsProtectedItemReconciler{}

type VaultsProtectedItemReconciler struct {
	armCommon
}

func NewVaultsProtectedItemReconciler(
	kubeClient outoftree.KubeClient,
	resourceResolver *outoftree.Resolver,
	positiveConditions *conditions.PositiveConditionBuilder,
	connectionFactory outoftree.ARMConnectionFactory,
) *VaultsProtectedItemReconciler {
	return &VaultsProtectedItemReconciler{armCommon: newARMCommon(kubeClient, resourceResolver, positiveConditions, connectionFactory)}
}

func asItem(obj genruntime.MetaObject) (*rsv.VaultsProtectedItem, error) {
	item, ok := obj.(*rsv.VaultsProtectedItem)
	if !ok {
		return nil, eris.Errorf("cannot modify resource that is not of type *VaultsProtectedItem. Type is %T", obj)
	}
	return item, nil
}

// DefaultNames are the container and item names Azure gives a virtual
// machine's backup (the spec's examples, and what Azure's own tools use):
// iaasvmcontainer;iaasvmcontainerv2;<resource group>;<vm> and
// vm;iaasvmcontainerv2;<resource group>;<vm>.
func DefaultNames(vmID string) (container, item string, err error) {
	id, err := arm.ParseResourceID(vmID)
	if err != nil {
		return "", "", eris.Wrapf(err, "parsing the virtual machine's ARM ID %q", vmID)
	}
	if !strings.EqualFold(id.ResourceType.String(), virtualMachineType) {
		return "", "", eris.Errorf("%q is a %s, not a virtual machine (%s): only virtual machines are backed up by this kind so far", vmID, id.ResourceType.String(), virtualMachineType)
	}
	suffix := "iaasvmcontainerv2;" + id.ResourceGroupName + ";" + id.Name
	return "iaasvmcontainer;" + suffix, "vm;" + suffix, nil
}

// ItemID is the protected item's ARM ID under a vault.
func ItemID(vaultID, container, item string) string {
	return strings.TrimRight(vaultID, "/") + "/backupFabrics/" + fabric + "/protectionContainers/" + container + "/protectedItems/" + item
}

// Claim waits for a Ready vault and sets the owner reference (ASO's
// ClaimResource), names the container and item from the virtual machine
// when the spec does not (the claim's commit records them in the spec, so
// they never move), and records the item's ARM ID.
func (r *VaultsProtectedItemReconciler) Claim(ctx context.Context, log logr.Logger, _ record.EventRecorder, obj genruntime.MetaObject) error {
	item, err := asItem(obj)
	if err != nil {
		return err
	}
	if err := r.ClaimResource(ctx, log, item); err != nil {
		return err
	}
	vaultID, err := r.ownerID(ctx, item)
	if err != nil {
		return err
	}
	if item.Spec.AzureName == "" || item.Spec.ContainerName == "" {
		vmID, err := r.resolve(ctx, item, item.Spec.SourceResourceReference, "sourceResourceReference")
		if err != nil {
			return err
		}
		container, name, err := DefaultNames(vmID)
		if err != nil {
			return conditions.NewReadyConditionImpactingError(err, conditions.ConditionSeverityError, conditions.ReasonFailed)
		}
		if item.Spec.ContainerName == "" {
			item.Spec.ContainerName = container
		}
		if item.Spec.AzureName == "" {
			item.Spec.AzureName = name
		}
		log.V(1).Info("Named the protected item from its virtual machine", "container", item.Spec.ContainerName, "item", item.Spec.AzureName)
	}
	genruntime.AddAnnotation(item, genruntime.ResourceIDAnnotation, ItemID(vaultID, item.Spec.ContainerName, item.Spec.AzureName))
	return nil
}

// protectedItem is the part of a protected item read here.
type protectedItem struct {
	ID         string                  `json:"id,omitempty"`
	Name       string                  `json:"name,omitempty"`
	Properties protectedItemProperties `json:"properties"`
}

type protectedItemProperties struct {
	ProtectedItemType    string              `json:"protectedItemType,omitempty"`
	SourceResourceID     string              `json:"sourceResourceId,omitempty"`
	PolicyID             string              `json:"policyId,omitempty"`
	ProtectionState      string              `json:"protectionState,omitempty"`
	ExtendedProperties   *extendedProperties `json:"extendedProperties,omitempty"`
	ContainerName        string              `json:"containerName,omitempty"`
	BackupManagementType string              `json:"backupManagementType,omitempty"`
	WorkloadType         string              `json:"workloadType,omitempty"`
	FriendlyName         string              `json:"friendlyName,omitempty"`
	ProtectionStatus     string              `json:"protectionStatus,omitempty"`
	HealthStatus         string              `json:"healthStatus,omitempty"`
	LastBackupStatus     string              `json:"lastBackupStatus,omitempty"`
	LastBackupTime       string              `json:"lastBackupTime,omitempty"`
}

type extendedProperties struct {
	DiskExclusionProperties *diskExclusion `json:"diskExclusionProperties,omitempty"`
}

type diskExclusion struct {
	DiskLunList     []int `json:"diskLunList,omitempty"`
	IsInclusionList *bool `json:"isInclusionList,omitempty"`
}

// putBody is what a PUT sends: the writable properties only.
type putBody struct {
	Properties putProperties `json:"properties"`
}

type putProperties struct {
	ProtectedItemType  string              `json:"protectedItemType"`
	SourceResourceID   string              `json:"sourceResourceId"`
	PolicyID           string              `json:"policyId,omitempty"`
	ProtectionState    string              `json:"protectionState,omitempty"`
	ExtendedProperties *extendedProperties `json:"extendedProperties,omitempty"`
}

func (r *VaultsProtectedItemReconciler) desired(ctx context.Context, item *rsv.VaultsProtectedItem) (*putBody, error) {
	vmID, err := r.resolve(ctx, item, item.Spec.SourceResourceReference, "sourceResourceReference")
	if err != nil {
		return nil, err
	}
	body := &putBody{Properties: putProperties{ProtectedItemType: virtualMachineType, SourceResourceID: vmID}}
	if item.Spec.PolicyReference != nil {
		if body.Properties.PolicyID, err = r.resolve(ctx, item, item.Spec.PolicyReference, "policyReference"); err != nil {
			return nil, err
		}
	}
	if item.Spec.ProtectionState != nil {
		body.Properties.ProtectionState = *item.Spec.ProtectionState
	}
	if d := item.Spec.DiskExclusionProperties; d != nil {
		body.Properties.ExtendedProperties = &extendedProperties{DiskExclusionProperties: &diskExclusion{
			DiskLunList:     append([]int(nil), d.DiskLunList...),
			IsInclusionList: d.IsInclusionList,
		}}
	}
	return body, nil
}

// matches is whether Azure's item already is what body asks for. A state
// left out means protection on: Protected, or IRPending until the first
// backup, or ProtectionError (a failing backup, which a PUT would not
// mend). Disks are compared only when the spec chooses them.
func matches(current *protectedItem, body *putBody) bool {
	return len(protectedItemDiff(current, body)) == 0
}

func protectedItemDiff(current *protectedItem, body *putBody) []string {
	c, d := current.Properties, body.Properties
	fields := protectedFields(c.SourceResourceID, d.SourceResourceID, c.PolicyID, d.PolicyID, c.ProtectionState, d.ProtectionState)
	if d.ExtendedProperties != nil {
		want := d.ExtendedProperties.DiskExclusionProperties
		var got *diskExclusion
		if c.ExtendedProperties != nil {
			got = c.ExtendedProperties.DiskExclusionProperties
		}
		if got == nil {
			got = &diskExclusion{}
		}
		if boolOf(want.IsInclusionList) != boolOf(got.IsInclusionList) || !sameInts(want.DiskLunList, got.DiskLunList) {
			fields = append(fields, "spec.diskExclusionProperties")
		}
	}
	return fields
}

func protectedFields(source, wantSource, policy, wantPolicy, state, wantState string) []string {
	var fields []string
	if !strings.EqualFold(source, wantSource) {
		fields = append(fields, "spec.sourceResourceReference")
	}
	if wantPolicy != "" && !strings.EqualFold(policy, wantPolicy) {
		fields = append(fields, "spec.policyReference")
	}
	matches := strings.EqualFold(state, wantState)
	if wantState == "" || wantState == "Protected" {
		matches = state == "Protected" || state == "IRPending" || state == "ProtectionError"
	}
	if !matches {
		fields = append(fields, "spec.protectionState")
	}
	return fields
}

func (r *VaultsProtectedItemReconciler) CreateOrUpdate(
	ctx context.Context,
	log logr.Logger,
	_ record.EventRecorder,
	obj genruntime.MetaObject,
	_ annotations.ResolvedReconcilePolicies,
) (ctrl.Result, error) {
	item, err := asItem(obj)
	if err != nil {
		return ctrl.Result{}, err
	}
	id, ok := item.GetAnnotations()[genruntime.ResourceIDAnnotation]
	if !ok || id == "" {
		return ctrl.Result{}, eris.New("the protected item has no ARM ID; it was not claimed")
	}
	log = log.WithValues("azureName", item.AzureName())
	client, err := r.connection(ctx, item, ResourceType, id)
	if err != nil {
		return ctrl.Result{}, err
	}

	// A pending operation first: follow it until it is done.
	refreshed := false
	if pollerID, token, pending := pollerOf(item); pending {
		done, wait, err := resume(ctx, client, pollerID, token)
		if err != nil {
			if terminal(err) {
				clearPoller(item)
			}
			return ctrl.Result{}, classify(err, "following the "+pollerID+" operation")
		}
		if !done {
			return ctrl.Result{RequeueAfter: wait}, nil
		}
		clearPoller(item)
		refreshed = pollerID == pollerRefresh
	}

	body, err := r.desired(ctx, item)
	if err != nil {
		return ctrl.Result{}, err
	}
	current := &protectedItem{}
	_, err = client.GetByID(ctx, id, rsv.APIVersion, current)
	exists := err == nil
	if err != nil && !isNotFound(err) {
		return ctrl.Result{}, classify(err, "reading the protected item")
	}
	if exists && matches(current, body) {
		writeStatus(item, current)
		return ctrl.Result{}, nil
	}

	if !exists && !refreshed {
		// Azure's flow for a new item: refresh the vault's view of the
		// subscription's virtual machines first.
		fabricID := id[:strings.Index(strings.ToLower(id), "/backupfabrics/")] + "/backupFabrics/" + fabric
		log.V(0).Info("Refreshing the vault's protection containers", "fabric", fabricID)
		resp, err := client.BeginPostActionByID(ctx, fabricID, "refreshContainers", rsv.APIVersion)
		if err != nil {
			return ctrl.Result{}, classify(err, "refreshing the vault's protection containers")
		}
		if !resp.Poller.Done() {
			return wait(item, pollerRefresh, resp.Poller.ResumeToken, resp.RawResponse)
		}
	}

	log.V(0).Info("Setting the protected item", "id", id, "policy", body.Properties.PolicyID, "state", body.Properties.ProtectionState)
	resp, err := client.BeginCreateOrUpdateByID(ctx, id, rsv.APIVersion, body)
	if err != nil {
		return ctrl.Result{}, classify(err, "setting the protected item")
	}
	if !resp.Poller.Done() {
		return wait(item, pollerCreate, resp.Poller.ResumeToken, resp.RawResponse)
	}
	if _, err := resp.Poller.Result(ctx); err != nil {
		return ctrl.Result{}, classify(err, "setting the protected item")
	}
	return ctrl.Result{}, r.readStatus(ctx, client, item, id, false)
}

func (r *VaultsProtectedItemReconciler) readStatus(ctx context.Context, client *outoftree.GenericClient, item *rsv.VaultsProtectedItem, id string, observe bool) error {
	current := &protectedItem{}
	if _, err := client.GetByID(ctx, id, rsv.APIVersion, current); err != nil {
		if isNotFound(err) {
			err = eris.Errorf("protected item %s does not exist", id)
			return conditions.NewReadyConditionImpactingError(err, conditions.ConditionSeverityWarning, conditions.ReasonAzureResourceNotFound)
		}
		return classify(err, "reading the protected item")
	}
	writeStatus(item, current)
	if !observe {
		return nil
	}
	want, err := r.desired(ctx, item)
	if err != nil {
		return err
	}
	return policy.Drifted(protectedItemDiff(current, want)...)
}

func writeStatus(item *rsv.VaultsProtectedItem, current *protectedItem) {
	p := current.Properties
	s := &item.Status
	s.Id, s.Name = current.ID, current.Name
	s.ContainerName = p.ContainerName
	s.ProtectedItemType = p.ProtectedItemType
	s.BackupManagementType = p.BackupManagementType
	s.WorkloadType = p.WorkloadType
	s.FriendlyName = p.FriendlyName
	s.SourceResourceId = p.SourceResourceID
	s.PolicyId = p.PolicyID
	s.ProtectionState = p.ProtectionState
	s.ProtectionStatus = p.ProtectionStatus
	s.HealthStatus = p.HealthStatus
	s.LastBackupStatus = p.LastBackupStatus
	s.LastBackupTime = p.LastBackupTime
	s.DiskExclusionProperties = nil
	if p.ExtendedProperties != nil && p.ExtendedProperties.DiskExclusionProperties != nil {
		d := p.ExtendedProperties.DiskExclusionProperties
		s.DiskExclusionProperties = &rsv.DiskExclusionProperties{DiskLunList: append([]int(nil), d.DiskLunList...), IsInclusionList: d.IsInclusionList}
	}
}

// Delete stops protection and deletes the backup data (Azure's DELETE;
// with the vault's soft delete on, Azure keeps the data in a soft-deleted
// state for its retention days), from the ARM ID recorded at the claim, so
// it works when the vault object is gone. An item Azure no longer has is
// deleted already.
func (r *VaultsProtectedItemReconciler) Delete(ctx context.Context, log logr.Logger, _ record.EventRecorder, obj genruntime.MetaObject) (ctrl.Result, error) {
	item, err := asItem(obj)
	if err != nil {
		return ctrl.Result{}, err
	}
	id, ok := item.GetAnnotations()[genruntime.ResourceIDAnnotation]
	if !ok || id == "" {
		// Never claimed, so never created.
		return ctrl.Result{}, nil
	}
	client, err := r.connection(ctx, item, ResourceType, id)
	if err != nil {
		return ctrl.Result{}, err
	}
	log.V(0).Info("Deleting the protected item", "id", id)
	return deleteByID(ctx, client, item, id, rsv.APIVersion, "protected item")
}

func sameInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	x, y := append([]int(nil), a...), append([]int(nil), b...)
	sort.Ints(x)
	sort.Ints(y)
	for i := range x {
		if x[i] != y[i] {
			return false
		}
	}
	return true
}

func (r *VaultsProtectedItemReconciler) UpdateStatus(ctx context.Context, _ logr.Logger, _ record.EventRecorder, obj genruntime.MetaObject, _ annotations.ResolvedReconcilePolicies) error {
	return r.inspect(ctx, obj, false)
}

func (r *VaultsProtectedItemReconciler) Observe(ctx context.Context, _ logr.Logger, obj genruntime.MetaObject) error {
	return r.inspect(ctx, obj, true)
}

func (r *VaultsProtectedItemReconciler) inspect(ctx context.Context, obj genruntime.MetaObject, observe bool) error {
	item, err := asItem(obj)
	if err != nil {
		return err
	}
	id, err := claimedID(item)
	if err != nil {
		return err
	}
	client, err := r.connection(ctx, item, ResourceType, id)
	if err != nil {
		return err
	}
	return r.readStatus(ctx, client, item, id, observe)
}
