// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package recoveryservices

import (
	"context"
	"net/url"
	"regexp"
	"strings"
	"time"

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

// VaultsProtectedFileShare: backup of an Azure file share
// (AzureFileShareProtectedItem under a storage account's protection
// container, API 2026-07-01). Azure names the item itself
// (azurefileshare;<id>), so before its first PUT the reconciler finds the
// name, as Azure's REST guide for backing up Azure file shares does: an
// item the vault already protects is found in the vault's protected items;
// otherwise it asks the container to look for new shares (POST
// .../protectionContainers/{c}/inquire, long-running) and reads the share
// from the vault's protectable items (backupProtectableItems, by its name
// and storage account). The name is recorded in spec.azureName (and the ID
// in the resource ID annotation) and committed before the PUT, so it never
// moves. The container must be registered first (a VaultsProtectionContainer).

const (
	fileShareItemType = "AzureFileShareProtectedItem"
)

// fileShareID is a file share's ARM ID: the account's ID and the share.
var fileShareID = regexp.MustCompile(`(?i)^(/subscriptions/[^/]+/resourcegroups/[^/]+/providers/microsoft\.storage/storageaccounts/[^/]+)/fileservices/default/shares/([^/]+)$`)

// discoveryWait is how long to wait before looking again for a share Azure
// has not listed yet.
var discoveryWait = 30 * time.Second

var _ genruntime.Reconciler = &VaultsProtectedFileShareReconciler{}

type VaultsProtectedFileShareReconciler struct {
	armCommon
}

func NewVaultsProtectedFileShareReconciler(
	kubeClient outoftree.KubeClient,
	resourceResolver *outoftree.Resolver,
	positiveConditions *conditions.PositiveConditionBuilder,
	connectionFactory outoftree.ARMConnectionFactory,
) *VaultsProtectedFileShareReconciler {
	return &VaultsProtectedFileShareReconciler{armCommon: newARMCommon(kubeClient, resourceResolver, positiveConditions, connectionFactory)}
}

func asFileShare(obj genruntime.MetaObject) (*rsv.VaultsProtectedFileShare, error) {
	s, ok := obj.(*rsv.VaultsProtectedFileShare)
	if !ok {
		return nil, eris.Errorf("cannot modify resource that is not of type *VaultsProtectedFileShare. Type is %T", obj)
	}
	return s, nil
}

// SplitFileShareID is a file share's storage account ID and share name.
func SplitFileShareID(id string) (accountID, share string, err error) {
	m := fileShareID.FindStringSubmatch(id)
	if m == nil {
		return "", "", eris.Errorf("%q is not an Azure file share (.../storageAccounts/{account}/fileServices/default/shares/{share})", id)
	}
	return m[1], m[2], nil
}

// Claim waits for a Ready vault and sets the owner reference, names the
// container from the share's storage account when the spec does not, and
// records the item's ARM ID when its name is known (given, or found
// already).
func (r *VaultsProtectedFileShareReconciler) Claim(ctx context.Context, log logr.Logger, _ record.EventRecorder, obj genruntime.MetaObject) error {
	s, err := asFileShare(obj)
	if err != nil {
		return err
	}
	if err := r.ClaimResource(ctx, log, s); err != nil {
		return err
	}
	vaultID, err := r.ownerID(ctx, s)
	if err != nil {
		return err
	}
	shareID, err := r.resolve(ctx, s, s.Spec.SourceResourceReference, "sourceResourceReference")
	if err != nil {
		return err
	}
	accountID, _, err := SplitFileShareID(shareID)
	if err != nil {
		return conditions.NewReadyConditionImpactingError(err, conditions.ConditionSeverityError, conditions.ReasonFailed)
	}
	if s.Spec.ContainerName == "" {
		if s.Spec.ContainerName, err = StorageContainerName(accountID); err != nil {
			return conditions.NewReadyConditionImpactingError(err, conditions.ConditionSeverityError, conditions.ReasonFailed)
		}
	}
	if s.Spec.AzureName != "" {
		genruntime.AddAnnotation(s, genruntime.ResourceIDAnnotation, ItemID(vaultID, s.Spec.ContainerName, s.Spec.AzureName))
	}
	return nil
}

// fileShareItem is the part of a protected or protectable file share read
// here.
type fileShareItem struct {
	ID         string                  `json:"id,omitempty"`
	Name       string                  `json:"name,omitempty"`
	Properties fileShareItemProperties `json:"properties"`
}

type fileShareItemProperties struct {
	ProtectedItemType       string `json:"protectedItemType,omitempty"`
	ProtectableItemType     string `json:"protectableItemType,omitempty"`
	SourceResourceID        string `json:"sourceResourceId,omitempty"`
	ParentContainerFabricID string `json:"parentContainerFabricId,omitempty"`
	PolicyID                string `json:"policyId,omitempty"`
	ProtectionState         string `json:"protectionState,omitempty"`
	ContainerName           string `json:"containerName,omitempty"`
	BackupManagementType    string `json:"backupManagementType,omitempty"`
	WorkloadType            string `json:"workloadType,omitempty"`
	FriendlyName            string `json:"friendlyName,omitempty"`
	ProtectionStatus        string `json:"protectionStatus,omitempty"`
	LastBackupStatus        string `json:"lastBackupStatus,omitempty"`
	LastBackupTime          string `json:"lastBackupTime,omitempty"`
}

type itemPage struct {
	Value    []fileShareItem `json:"value"`
	NextLink string          `json:"nextLink,omitempty"`
}

// listItems reads a vault's backupProtectedItems or backupProtectableItems
// for storage accounts, every page (a page's nextLink carries a
// $skipToken, sent again on the same path).
func listItems(ctx context.Context, client *outoftree.GenericClient, vaultID, collection string) ([]fileShareItem, error) {
	var out []fileShareItem
	skip := ""
	for range 100 {
		path := strings.TrimRight(vaultID, "/") + "/" + collection + "?" + azureStorageFilter
		if skip != "" {
			path += "&$skipToken=" + url.QueryEscape(skip)
		}
		page := &itemPage{}
		if _, err := client.GetByID(ctx, path, rsv.APIVersion, page); err != nil {
			return nil, err
		}
		out = append(out, page.Value...)
		if page.NextLink == "" {
			return out, nil
		}
		u, err := url.Parse(page.NextLink)
		if err != nil {
			return nil, eris.Wrapf(err, "parsing the next page's link %q", page.NextLink)
		}
		skip = u.Query().Get("$skipToken")
		if skip == "" {
			return out, nil
		}
	}
	return out, nil
}

// findShare is the item of the share in the account among items: by the
// share's name (friendlyName) and its account (sourceResourceId, or the
// protectable item's parentContainerFabricId).
func findShare(items []fileShareItem, accountID, share string) string {
	for _, it := range items {
		p := it.Properties
		account := p.SourceResourceID
		if account == "" {
			account = p.ParentContainerFabricID
		}
		if strings.EqualFold(p.FriendlyName, share) && strings.EqualFold(account, accountID) {
			return it.Name
		}
	}
	return ""
}

// discover finds the share's item name, or asks Azure to look (an inquiry
// of the container, long-running). It returns the name, or a result to
// return.
func (r *VaultsProtectedFileShareReconciler) discover(ctx context.Context, log logr.Logger, client *outoftree.GenericClient, s *rsv.VaultsProtectedFileShare, vaultID, accountID, share string, inquired bool) (string, *ctrl.Result, error) {
	protected, err := listItems(ctx, client, vaultID, "backupProtectedItems")
	if err != nil {
		return "", nil, classify(err, "listing the vault's protected items")
	}
	if name := findShare(protected, accountID, share); name != "" {
		return name, nil, nil
	}
	if inquired {
		protectable, err := listItems(ctx, client, vaultID, "backupProtectableItems")
		if err != nil {
			return "", nil, classify(err, "listing the vault's protectable items")
		}
		if name := findShare(protectable, accountID, share); name != "" {
			return name, nil, nil
		}
		err = eris.Errorf("the vault does not list the file share %q of %s as protectable yet", share, accountID)
		return "", &ctrl.Result{RequeueAfter: discoveryWait}, conditions.NewReadyConditionImpactingError(err, conditions.ConditionSeverityWarning, conditions.ReasonAzureResourceNotFound)
	}
	containerID := ContainerID(vaultID, s.Spec.ContainerName)
	c := &container{}
	if _, err := client.GetByID(ctx, containerID, rsv.APIVersion, c); err != nil || !strings.EqualFold(c.Properties.RegistrationStatus, "Registered") {
		if err != nil && !isNotFound(err) {
			return "", nil, classify(err, "reading the protection container")
		}
		err = eris.Errorf("the storage account's protection container %s is not registered yet (a VaultsProtectionContainer registers it)", containerID)
		return "", nil, conditions.NewReadyConditionImpactingError(err, conditions.ConditionSeverityWarning, conditions.ReasonWaitingForOwner)
	}
	log.V(0).Info("Asking the container for its file shares", "container", containerID)
	resp, err := client.BeginPostActionByID(ctx, containerID, "inquire?"+url.Values{"$filter": {"workloadType eq 'AzureFileShare'"}}.Encode(), rsv.APIVersion)
	if err != nil {
		return "", nil, classify(err, "asking the container for its file shares")
	}
	if !resp.Poller.Done() {
		res, err := wait(s, pollerInquire, resp.Poller.ResumeToken, resp.RawResponse)
		return "", &res, err
	}
	return r.discover(ctx, log, client, s, vaultID, accountID, share, true)
}

type fileSharePut struct {
	Properties fileSharePutProperties `json:"properties"`
}

type fileSharePutProperties struct {
	ProtectedItemType string `json:"protectedItemType"`
	SourceResourceID  string `json:"sourceResourceId"`
	PolicyID          string `json:"policyId,omitempty"`
	ProtectionState   string `json:"protectionState,omitempty"`
}

func fileShareMatches(current *fileShareItem, body *fileSharePut) bool {
	return len(fileShareDiff(current, body)) == 0
}

func fileShareDiff(current *fileShareItem, body *fileSharePut) []string {
	c, d := current.Properties, body.Properties
	return protectedFields(c.SourceResourceID, d.SourceResourceID, c.PolicyID, d.PolicyID, c.ProtectionState, d.ProtectionState)
}

func (r *VaultsProtectedFileShareReconciler) desiredShare(ctx context.Context, s *rsv.VaultsProtectedFileShare) (*fileSharePut, error) {
	shareID, err := r.resolve(ctx, s, s.Spec.SourceResourceReference, "sourceResourceReference")
	if err != nil {
		return nil, err
	}
	accountID, _, err := SplitFileShareID(shareID)
	if err != nil {
		return nil, conditions.NewReadyConditionImpactingError(err, conditions.ConditionSeverityError, conditions.ReasonFailed)
	}
	return r.fileShareBody(ctx, s, accountID)
}

func (r *VaultsProtectedFileShareReconciler) CreateOrUpdate(
	ctx context.Context,
	log logr.Logger,
	_ record.EventRecorder,
	obj genruntime.MetaObject,
	_ annotations.ResolvedReconcilePolicies,
) (ctrl.Result, error) {
	s, err := asFileShare(obj)
	if err != nil {
		return ctrl.Result{}, err
	}
	vaultID, err := r.ownerOrRecorded(ctx, s)
	if err != nil {
		return ctrl.Result{}, err
	}
	shareID, err := r.resolve(ctx, s, s.Spec.SourceResourceReference, "sourceResourceReference")
	if err != nil {
		return ctrl.Result{}, err
	}
	accountID, share, err := SplitFileShareID(shareID)
	if err != nil {
		return ctrl.Result{}, conditions.NewReadyConditionImpactingError(err, conditions.ConditionSeverityError, conditions.ReasonFailed)
	}
	client, err := r.connection(ctx, s, ResourceType, vaultID)
	if err != nil {
		return ctrl.Result{}, err
	}
	log = log.WithValues("share", share)

	inquired := false
	if pollerID, token, pending := pollerOf(s); pending {
		done, w, err := resume(ctx, client, pollerID, token)
		if err != nil {
			if terminal(err) {
				clearPoller(s)
			}
			return ctrl.Result{}, classify(err, "following the "+pollerID+" operation")
		}
		if !done {
			return ctrl.Result{RequeueAfter: w}, nil
		}
		clearPoller(s)
		inquired = pollerID == pollerInquire
	}

	if s.Spec.AzureName == "" {
		name, res, err := r.discover(ctx, log, client, s, vaultID, accountID, share, inquired)
		if err != nil || res != nil {
			if res == nil {
				res = &ctrl.Result{}
			}
			return *res, err
		}
		// Recorded and committed before the PUT, so the item never moves.
		s.Spec.AzureName = name
		genruntime.AddAnnotation(s, genruntime.ResourceIDAnnotation, ItemID(vaultID, s.Spec.ContainerName, name))
		log.V(0).Info("Found the file share's protected item name", "item", name)
		return ctrl.Result{RequeueAfter: time.Second}, nil
	}
	id := s.GetAnnotations()[genruntime.ResourceIDAnnotation]
	if id == "" {
		// A name given in the spec after the claim: record its ID first.
		genruntime.AddAnnotation(s, genruntime.ResourceIDAnnotation, ItemID(vaultID, s.Spec.ContainerName, s.Spec.AzureName))
		return ctrl.Result{RequeueAfter: time.Second}, nil
	}

	body, err := r.fileShareBody(ctx, s, accountID)
	if err != nil {
		return ctrl.Result{}, err
	}
	current := &fileShareItem{}
	_, err = client.GetByID(ctx, id, rsv.APIVersion, current)
	exists := err == nil
	if err != nil && !isNotFound(err) {
		return ctrl.Result{}, classify(err, "reading the protected file share")
	}
	if exists && fileShareMatches(current, body) {
		writeFileShareStatus(s, current)
		return ctrl.Result{}, nil
	}
	log.V(0).Info("Setting the protected file share", "id", id, "policy", body.Properties.PolicyID, "state", body.Properties.ProtectionState)
	resp, err := client.BeginCreateOrUpdateByID(ctx, id, rsv.APIVersion, body)
	if err != nil {
		return ctrl.Result{}, classify(err, "setting the protected file share")
	}
	if !resp.Poller.Done() {
		return wait(s, pollerCreate, resp.Poller.ResumeToken, resp.RawResponse)
	}
	if _, err := resp.Poller.Result(ctx); err != nil {
		return ctrl.Result{}, classify(err, "setting the protected file share")
	}
	return ctrl.Result{}, r.readStatus(ctx, client, s, id, false)
}

// ownerOrRecorded is the vault's ARM ID: from the recorded item ID when
// there is one (so it works with the vault object gone), else the owner's.
func (r *VaultsProtectedFileShareReconciler) ownerOrRecorded(ctx context.Context, s *rsv.VaultsProtectedFileShare) (string, error) {
	if id := s.GetAnnotations()[genruntime.ResourceIDAnnotation]; id != "" {
		if i := strings.Index(strings.ToLower(id), "/backupfabrics/"); i > 0 {
			return id[:i], nil
		}
	}
	return r.ownerID(ctx, s)
}

func (r *VaultsProtectedFileShareReconciler) fileShareBody(ctx context.Context, s *rsv.VaultsProtectedFileShare, accountID string) (*fileSharePut, error) {
	var err error
	body := &fileSharePut{Properties: fileSharePutProperties{ProtectedItemType: fileShareItemType, SourceResourceID: accountID}}
	if s.Spec.PolicyReference != nil {
		if body.Properties.PolicyID, err = r.resolve(ctx, s, s.Spec.PolicyReference, "policyReference"); err != nil {
			return nil, err
		}
	}
	if s.Spec.ProtectionState != nil {
		body.Properties.ProtectionState = *s.Spec.ProtectionState
	}
	return body, nil
}

func (r *VaultsProtectedFileShareReconciler) readStatus(ctx context.Context, client *outoftree.GenericClient, s *rsv.VaultsProtectedFileShare, id string, observe bool) error {
	current := &fileShareItem{}
	if _, err := client.GetByID(ctx, id, rsv.APIVersion, current); err != nil {
		if isNotFound(err) {
			err = eris.Errorf("protected file share %s does not exist", id)
			return conditions.NewReadyConditionImpactingError(err, conditions.ConditionSeverityWarning, conditions.ReasonAzureResourceNotFound)
		}
		return classify(err, "reading the protected file share")
	}
	writeFileShareStatus(s, current)
	if !observe {
		return nil
	}
	want, err := r.desiredShare(ctx, s)
	if err != nil {
		return err
	}
	return policy.Drifted(fileShareDiff(current, want)...)
}

func writeFileShareStatus(s *rsv.VaultsProtectedFileShare, current *fileShareItem) {
	p := current.Properties
	st := &s.Status
	st.Id, st.Name = current.ID, current.Name
	st.ContainerName = p.ContainerName
	st.ProtectedItemType = p.ProtectedItemType
	st.BackupManagementType = p.BackupManagementType
	st.WorkloadType = p.WorkloadType
	st.FriendlyName = p.FriendlyName
	st.SourceResourceId = p.SourceResourceID
	st.PolicyId = p.PolicyID
	st.ProtectionState = p.ProtectionState
	st.ProtectionStatus = p.ProtectionStatus
	st.LastBackupStatus = p.LastBackupStatus
	st.LastBackupTime = p.LastBackupTime
}

// Delete stops protection and deletes the share's backup data (Azure's
// DELETE; with the vault's soft delete on, Azure keeps it soft-deleted for
// its retention days), from the recorded ARM ID. An object whose item was
// never named was never created.
func (r *VaultsProtectedFileShareReconciler) Delete(ctx context.Context, log logr.Logger, _ record.EventRecorder, obj genruntime.MetaObject) (ctrl.Result, error) {
	s, err := asFileShare(obj)
	if err != nil {
		return ctrl.Result{}, err
	}
	id, ok := s.GetAnnotations()[genruntime.ResourceIDAnnotation]
	if !ok || id == "" {
		return ctrl.Result{}, nil
	}
	client, err := r.connection(ctx, s, ResourceType, id)
	if err != nil {
		return ctrl.Result{}, err
	}
	log.V(0).Info("Deleting the protected file share", "id", id)
	return deleteByID(ctx, client, s, id, rsv.APIVersion, "protected file share")
}

// UpdateStatus reads the item; before its name is found there is nothing
// to read.
func (r *VaultsProtectedFileShareReconciler) UpdateStatus(ctx context.Context, _ logr.Logger, _ record.EventRecorder, obj genruntime.MetaObject, _ annotations.ResolvedReconcilePolicies) error {
	return r.inspect(ctx, obj, false)
}

func (r *VaultsProtectedFileShareReconciler) Observe(ctx context.Context, _ logr.Logger, obj genruntime.MetaObject) error {
	return r.inspect(ctx, obj, true)
}

func (r *VaultsProtectedFileShareReconciler) inspect(ctx context.Context, obj genruntime.MetaObject, observe bool) error {
	s, err := asFileShare(obj)
	if err != nil {
		return err
	}
	id, ok := s.GetAnnotations()[genruntime.ResourceIDAnnotation]
	if !ok || id == "" {
		if !observe {
			return nil
		}
		return r.observeShareByName(ctx, s)
	}
	client, err := r.connection(ctx, s, ResourceType, id)
	if err != nil {
		return err
	}
	return r.readStatus(ctx, client, s, id, observe)
}

func (r *VaultsProtectedFileShareReconciler) observeShareByName(ctx context.Context, s *rsv.VaultsProtectedFileShare) error {
	vaultID, err := r.ownerOrRecorded(ctx, s)
	if err != nil {
		return err
	}
	shareID, err := r.resolve(ctx, s, s.Spec.SourceResourceReference, "sourceResourceReference")
	if err != nil {
		return err
	}
	accountID, share, err := SplitFileShareID(shareID)
	if err != nil {
		return err
	}
	client, err := r.connection(ctx, s, ResourceType, vaultID)
	if err != nil {
		return err
	}
	items, err := listItems(ctx, client, vaultID, "backupProtectedItems")
	if err != nil {
		return classify(err, "listing the vault's protected items")
	}
	name := findShare(items, accountID, share)
	if name == "" {
		return policy.NotFound("the vault does not protect file share %q", share)
	}
	return r.readStatus(ctx, client, s, ItemID(vaultID, s.Spec.ContainerName, name), true)
}
