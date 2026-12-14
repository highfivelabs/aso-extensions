// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package recoveryservices

import (
	"context"
	"path"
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

// VaultsReplicationNetworkMapping: a Site Recovery network mapping
// (Microsoft.RecoveryServices/vaults/replicationFabrics/replicationNetworks/replicationNetworkMappings,
// API 2026-07-01). The replication network it sits under is discovered by
// Azure (an Azure fabric's is azureNetwork), not declared, so the mapping
// is owned by its fabric and names the network itself. A mapping is made
// once (PUT, long-running) and never changed in place (its fields are
// immutable; a second PUT is a create, not an update), and deleted
// (DELETE, long-running).

const (
	// NetworkMappingResourceType is the network mapping's ARM type.
	NetworkMappingResourceType = "Microsoft.RecoveryServices/vaults/replicationFabrics/replicationNetworks/replicationNetworkMappings"
	// AzureNetwork is the one replication network of an Azure fabric.
	AzureNetwork = "azureNetwork"
	fabricType   = "Microsoft.RecoveryServices/vaults/replicationFabrics"
	azureToAzure = "AzureToAzure"
)

var _ genruntime.Reconciler = &VaultsReplicationNetworkMappingReconciler{}

type VaultsReplicationNetworkMappingReconciler struct {
	armCommon
}

func NewVaultsReplicationNetworkMappingReconciler(
	kubeClient outoftree.KubeClient,
	resourceResolver *outoftree.Resolver,
	positiveConditions *conditions.PositiveConditionBuilder,
	connectionFactory outoftree.ARMConnectionFactory,
) *VaultsReplicationNetworkMappingReconciler {
	return &VaultsReplicationNetworkMappingReconciler{armCommon: newARMCommon(kubeClient, resourceResolver, positiveConditions, connectionFactory)}
}

func asMapping(obj genruntime.MetaObject) (*rsv.VaultsReplicationNetworkMapping, error) {
	m, ok := obj.(*rsv.VaultsReplicationNetworkMapping)
	if !ok {
		return nil, eris.Errorf("cannot modify resource that is not of type *VaultsReplicationNetworkMapping. Type is %T", obj)
	}
	return m, nil
}

// NetworkMappingID is a network mapping's ARM ID under a fabric.
func NetworkMappingID(fabricID, network, mapping string) string {
	return strings.TrimRight(fabricID, "/") + "/replicationNetworks/" + network + "/replicationNetworkMappings/" + mapping
}

// Claim waits for a Ready fabric and sets the owner reference, names the
// mapping (the object's name) and its network (azureNetwork) when the spec
// does not, and records the mapping's ARM ID.
func (r *VaultsReplicationNetworkMappingReconciler) Claim(ctx context.Context, log logr.Logger, _ record.EventRecorder, obj genruntime.MetaObject) error {
	m, err := asMapping(obj)
	if err != nil {
		return err
	}
	if err := r.ClaimResource(ctx, log, m); err != nil {
		return err
	}
	fabricID, err := r.ownerID(ctx, m)
	if err != nil {
		return err
	}
	if parsed, err := arm.ParseResourceID(fabricID); err != nil || !strings.EqualFold(parsed.ResourceType.String(), fabricType) {
		err = eris.Errorf("the owner %q is not a Site Recovery fabric (%s)", fabricID, fabricType)
		return conditions.NewReadyConditionImpactingError(err, conditions.ConditionSeverityError, conditions.ReasonFailed)
	}
	if m.Spec.AzureName == "" {
		m.Spec.AzureName = m.Name
	}
	if m.Spec.NetworkName == "" {
		m.Spec.NetworkName = AzureNetwork
	}
	genruntime.AddAnnotation(m, genruntime.ResourceIDAnnotation, NetworkMappingID(fabricID, m.Spec.NetworkName, m.Spec.AzureName))
	return nil
}

type networkMappingPut struct {
	Properties networkMappingPutProperties `json:"properties"`
}

type networkMappingPutProperties struct {
	RecoveryFabricName    string                 `json:"recoveryFabricName,omitempty"`
	RecoveryNetworkID     string                 `json:"recoveryNetworkId"`
	FabricSpecificDetails *networkMappingDetails `json:"fabricSpecificDetails,omitempty"`
}

type networkMappingDetails struct {
	InstanceType     string `json:"instanceType"`
	PrimaryNetworkID string `json:"primaryNetworkId,omitempty"`
}

type networkMapping struct {
	ID         string                   `json:"id,omitempty"`
	Name       string                   `json:"name,omitempty"`
	Properties networkMappingProperties `json:"properties"`
}

type networkMappingProperties struct {
	State                       string                 `json:"state,omitempty"`
	PrimaryNetworkID            string                 `json:"primaryNetworkId,omitempty"`
	PrimaryNetworkFriendlyName  string                 `json:"primaryNetworkFriendlyName,omitempty"`
	PrimaryFabricFriendlyName   string                 `json:"primaryFabricFriendlyName,omitempty"`
	RecoveryNetworkID           string                 `json:"recoveryNetworkId,omitempty"`
	RecoveryNetworkFriendlyName string                 `json:"recoveryNetworkFriendlyName,omitempty"`
	RecoveryFabricArmID         string                 `json:"recoveryFabricArmId,omitempty"`
	RecoveryFabricFriendlyName  string                 `json:"recoveryFabricFriendlyName,omitempty"`
	FabricSpecificSettings      *networkMappingDetails `json:"fabricSpecificSettings,omitempty"`
}

func (r *VaultsReplicationNetworkMappingReconciler) desired(ctx context.Context, m *rsv.VaultsReplicationNetworkMapping) (*networkMappingPut, error) {
	fabricID, err := r.resolve(ctx, m, m.Spec.RecoveryFabricReference, "recoveryFabricReference")
	if err != nil {
		return nil, err
	}
	recoveryFabric, err := arm.ParseResourceID(fabricID)
	if err != nil || !strings.EqualFold(recoveryFabric.ResourceType.String(), fabricType) {
		err = eris.Errorf("spec.recoveryFabricReference %q is not a Site Recovery fabric (%s)", fabricID, fabricType)
		return nil, conditions.NewReadyConditionImpactingError(err, conditions.ConditionSeverityError, conditions.ReasonFailed)
	}
	recoveryNetwork, err := r.resolve(ctx, m, m.Spec.RecoveryNetworkReference, "recoveryNetworkReference")
	if err != nil {
		return nil, err
	}
	instanceType := azureToAzure
	if m.Spec.InstanceType != nil {
		instanceType = *m.Spec.InstanceType
	}
	body := &networkMappingPut{Properties: networkMappingPutProperties{
		RecoveryFabricName:    recoveryFabric.Name,
		RecoveryNetworkID:     recoveryNetwork,
		FabricSpecificDetails: &networkMappingDetails{InstanceType: instanceType},
	}}
	if instanceType == azureToAzure {
		if body.Properties.FabricSpecificDetails.PrimaryNetworkID, err = r.resolve(ctx, m, m.Spec.PrimaryNetworkReference, "primaryNetworkReference"); err != nil {
			return nil, err
		}
	}
	return body, nil
}

func (r *VaultsReplicationNetworkMappingReconciler) CreateOrUpdate(
	ctx context.Context,
	log logr.Logger,
	_ record.EventRecorder,
	obj genruntime.MetaObject,
	_ annotations.ResolvedReconcilePolicies,
) (ctrl.Result, error) {
	m, err := asMapping(obj)
	if err != nil {
		return ctrl.Result{}, err
	}
	id, err := claimedID(m)
	if err != nil {
		return ctrl.Result{}, err
	}
	client, err := r.connection(ctx, m, NetworkMappingResourceType, id)
	if err != nil {
		return ctrl.Result{}, err
	}
	if pollerID, token, pending := pollerOf(m); pending {
		done, w, err := resume(ctx, client, pollerID, token)
		if err != nil {
			if terminal(err) {
				clearPoller(m)
			}
			return ctrl.Result{}, classify(err, "following the "+pollerID+" operation")
		}
		if !done {
			return ctrl.Result{RequeueAfter: w}, nil
		}
		clearPoller(m)
	}

	current := &networkMapping{}
	_, err = client.GetByID(ctx, id, rsv.APIVersion, current)
	if err == nil {
		// Made already: never PUT again (a mapping is not changed in place).
		writeMappingStatus(m, current)
		return ctrl.Result{}, nil
	}
	if !isNotFound(err) {
		return ctrl.Result{}, classify(err, "reading the network mapping")
	}
	body, err := r.desired(ctx, m)
	if err != nil {
		return ctrl.Result{}, err
	}
	log.V(0).Info("Creating the network mapping", "id", id, "recoveryNetwork", body.Properties.RecoveryNetworkID)
	resp, err := client.BeginCreateOrUpdateByID(ctx, id, rsv.APIVersion, body)
	if err != nil {
		return ctrl.Result{}, classify(err, "creating the network mapping")
	}
	if !resp.Poller.Done() {
		return wait(m, pollerCreate, resp.Poller.ResumeToken, resp.RawResponse)
	}
	if _, err := resp.Poller.Result(ctx); err != nil {
		return ctrl.Result{}, classify(err, "creating the network mapping")
	}
	return ctrl.Result{}, r.readStatus(ctx, client, m, id, false)
}

func (r *VaultsReplicationNetworkMappingReconciler) readStatus(ctx context.Context, client *outoftree.GenericClient, m *rsv.VaultsReplicationNetworkMapping, id string, observe bool) error {
	current := &networkMapping{}
	if _, err := client.GetByID(ctx, id, rsv.APIVersion, current); err != nil {
		if isNotFound(err) {
			err = eris.Errorf("network mapping %s does not exist", id)
			return conditions.NewReadyConditionImpactingError(err, conditions.ConditionSeverityWarning, conditions.ReasonAzureResourceNotFound)
		}
		return classify(err, "reading the network mapping")
	}
	writeMappingStatus(m, current)
	if !observe {
		return nil
	}
	want, err := r.desired(ctx, m)
	if err != nil {
		return err
	}
	return policy.Drifted(mappingDiff(current, want)...)
}

func mappingDiff(current *networkMapping, want *networkMappingPut) []string {
	got, desired := current.Properties, want.Properties
	var fields []string
	if !strings.EqualFold(got.RecoveryNetworkID, desired.RecoveryNetworkID) {
		fields = append(fields, "spec.recoveryNetworkReference")
	}
	if !strings.EqualFold(path.Base(got.RecoveryFabricArmID), desired.RecoveryFabricName) {
		fields = append(fields, "spec.recoveryFabricReference")
	}
	details := desired.FabricSpecificDetails
	if details.PrimaryNetworkID != "" && !strings.EqualFold(got.PrimaryNetworkID, details.PrimaryNetworkID) {
		fields = append(fields, "spec.primaryNetworkReference")
	}
	if got.FabricSpecificSettings != nil && !strings.EqualFold(got.FabricSpecificSettings.InstanceType, details.InstanceType) {
		fields = append(fields, "spec.instanceType")
	}
	return fields
}

func writeMappingStatus(m *rsv.VaultsReplicationNetworkMapping, current *networkMapping) {
	p := current.Properties
	s := &m.Status
	s.Id, s.Name = current.ID, current.Name
	s.State = p.State
	s.PrimaryNetworkId = p.PrimaryNetworkID
	s.PrimaryNetworkFriendlyName = p.PrimaryNetworkFriendlyName
	s.PrimaryFabricFriendlyName = p.PrimaryFabricFriendlyName
	s.RecoveryNetworkId = p.RecoveryNetworkID
	s.RecoveryNetworkFriendlyName = p.RecoveryNetworkFriendlyName
	s.RecoveryFabricArmId = p.RecoveryFabricArmID
	s.RecoveryFabricFriendlyName = p.RecoveryFabricFriendlyName
	s.InstanceType = ""
	if p.FabricSpecificSettings != nil {
		s.InstanceType = p.FabricSpecificSettings.InstanceType
	}
}

// Delete deletes the mapping (long-running), from the recorded ARM ID.
func (r *VaultsReplicationNetworkMappingReconciler) Delete(ctx context.Context, log logr.Logger, _ record.EventRecorder, obj genruntime.MetaObject) (ctrl.Result, error) {
	m, err := asMapping(obj)
	if err != nil {
		return ctrl.Result{}, err
	}
	id, ok := m.GetAnnotations()[genruntime.ResourceIDAnnotation]
	if !ok || id == "" {
		return ctrl.Result{}, nil
	}
	client, err := r.connection(ctx, m, NetworkMappingResourceType, id)
	if err != nil {
		return ctrl.Result{}, err
	}
	log.V(0).Info("Deleting the network mapping", "id", id)
	return deleteByID(ctx, client, m, id, rsv.APIVersion, "network mapping")
}

func (r *VaultsReplicationNetworkMappingReconciler) UpdateStatus(ctx context.Context, _ logr.Logger, _ record.EventRecorder, obj genruntime.MetaObject, _ annotations.ResolvedReconcilePolicies) error {
	return r.inspect(ctx, obj, false)
}

func (r *VaultsReplicationNetworkMappingReconciler) Observe(ctx context.Context, _ logr.Logger, obj genruntime.MetaObject) error {
	return r.inspect(ctx, obj, true)
}

func (r *VaultsReplicationNetworkMappingReconciler) inspect(ctx context.Context, obj genruntime.MetaObject, observe bool) error {
	m, err := asMapping(obj)
	if err != nil {
		return err
	}
	id, err := claimedID(m)
	if err != nil {
		return err
	}
	client, err := r.connection(ctx, m, NetworkMappingResourceType, id)
	if err != nil {
		return err
	}
	return r.readStatus(ctx, client, m, id, observe)
}
