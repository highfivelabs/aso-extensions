// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

// Package storage reconciles
// StorageAccountsBlobServicesContainersImmutabilityPolicy: a blob
// container's time-based retention policy
// (Microsoft.Storage/storageAccounts/blobServices/containers/immutabilityPolicies,
// API 2026-09-01). Azure requires the policy's ETag in If-Match on its DELETE
// and on the lock and extend actions, takes no PUT on a locked policy and
// never deletes one; ASO's generic ARM reconciler sends no If-Match and only
// PUTs, so the kind is written by hand on ASO's generic reconciler, as
// VaultsProtectedItem is: ASO's claim (waits for a Ready container, sets the
// owner reference), ASO's resolver, ASO's ARM connection (the credential ASO
// picks for the object) and ASO's subscription check, with the requests made
// through pkg/armraw.
//
// An unlocked policy is PUT (with If-Match once it exists) and, when the
// spec asks, locked once its settings are Azure's. A locked policy is only
// extended, when the spec's period is longer; any other change is refused
// on the Ready condition. Deleting the object of an unlocked policy deletes
// it (Azure answers with the period set to 0); that of a locked one is
// refused until the object carries reconcile-policy: detach-on-delete.
package storage

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/go-logr/logr"
	"github.com/rotisserie/eris"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/tools/record"
	ctrl "sigs.k8s.io/controller-runtime"

	"github.com/Azure/azure-service-operator/v2/pkg/common/annotations"
	"github.com/Azure/azure-service-operator/v2/pkg/genruntime"
	"github.com/Azure/azure-service-operator/v2/pkg/genruntime/conditions"
	"github.com/Azure/azure-service-operator/v2/pkg/genruntime/core"
	"github.com/Azure/azure-service-operator/v2/pkg/genruntime/retry"
	"github.com/Azure/azure-service-operator/v2/pkg/outoftree"

	st "github.com/highfivelabs/aso-extensions/apis/storage/v20260901"
	"github.com/highfivelabs/aso-extensions/pkg/armraw"
	krmpolicy "github.com/highfivelabs/aso-extensions/pkg/policy"
)

const (
	// ResourceType is the policy's ARM type.
	ResourceType = "Microsoft.Storage/storageAccounts/blobServices/containers/immutabilityPolicies"

	stateLocked   = "Locked"
	stateUnlocked = "Unlocked"
)

var (
	// ReasonLockedPolicyChangeRefused: the spec asks a locked policy for
	// what only an unlocked one can do (a shorter period, other
	// append-write settings).
	ReasonLockedPolicyChangeRefused = conditions.Reason{Name: "LockedPolicyChangeRefused", RetryClassification: retry.Slow}
	// ReasonLockedPolicyCannotBeDeleted: the object of a locked policy is
	// being deleted without detach-on-delete.
	ReasonLockedPolicyCannotBeDeleted = conditions.Reason{Name: "LockedPolicyCannotBeDeleted", RetryClassification: retry.VerySlow}
	// ReasonLockedInAzure: the policy was locked outside the object, whose
	// spec still says locked: false.
	ReasonLockedInAzure = conditions.Reason{Name: "LockedInAzure", RetryClassification: retry.VerySlow}
)

// LockedDeleteRequeue is how long a refused delete of a locked policy's
// object waits before it is tried again.
var LockedDeleteRequeue = 10 * time.Minute

var _ genruntime.Reconciler = &ImmutabilityPolicyReconciler{}

// ImmutabilityPolicyReconciler reconciles
// StorageAccountsBlobServicesContainersImmutabilityPolicy.
type ImmutabilityPolicyReconciler struct {
	outoftree.ARMOwnedResourceReconcilerCommon
	ResourceResolver  *outoftree.Resolver
	ConnectionFactory outoftree.ARMConnectionFactory
}

func NewImmutabilityPolicyReconciler(
	kubeClient outoftree.KubeClient,
	resourceResolver *outoftree.Resolver,
	positiveConditions *conditions.PositiveConditionBuilder,
	connectionFactory outoftree.ARMConnectionFactory,
) *ImmutabilityPolicyReconciler {
	return &ImmutabilityPolicyReconciler{
		ResourceResolver:  resourceResolver,
		ConnectionFactory: connectionFactory,
		ARMOwnedResourceReconcilerCommon: outoftree.ARMOwnedResourceReconcilerCommon{
			ResourceResolver: resourceResolver,
			ReconcilerCommon: outoftree.ReconcilerCommon{
				KubeClient:         kubeClient,
				PositiveConditions: positiveConditions,
			},
		},
	}
}

type policyObject = st.StorageAccountsBlobServicesContainersImmutabilityPolicy

func asPolicy(obj genruntime.MetaObject) (*policyObject, error) {
	p, ok := obj.(*policyObject)
	if !ok {
		return nil, eris.Errorf("cannot modify resource that is not of type *StorageAccountsBlobServicesContainersImmutabilityPolicy. Type is %T", obj)
	}
	return p, nil
}

// PolicyID is the container's immutability policy's ARM ID.
func PolicyID(containerID string) string {
	return strings.TrimRight(containerID, "/") + "/immutabilityPolicies/" + st.ImmutabilityPolicyName
}

// Claim waits for a Ready container and sets the owner reference (ASO's
// ClaimResource), and records the policy's ARM ID.
func (r *ImmutabilityPolicyReconciler) Claim(ctx context.Context, log logr.Logger, _ record.EventRecorder, obj genruntime.MetaObject) error {
	p, err := asPolicy(obj)
	if err != nil {
		return err
	}
	if err := r.ClaimResource(ctx, log, p); err != nil {
		return err
	}
	containerID, err := r.containerID(ctx, p)
	if err != nil {
		return err
	}
	genruntime.AddAnnotation(p, genruntime.ResourceIDAnnotation, PolicyID(containerID))
	return nil
}

func (r *ImmutabilityPolicyReconciler) containerID(ctx context.Context, p *policyObject) (string, error) {
	owner, err := r.ResourceResolver.ResolveOwner(ctx, p)
	if err != nil {
		return "", outoftree.ClassifyResolverError(err)
	}
	if !owner.FoundKubernetesOwner() {
		if owner.ARMID == "" {
			return "", eris.New("spec.owner is required")
		}
		return owner.ARMID, nil
	}
	id, ok := genruntime.GetResourceID(owner.Owner)
	if !ok || id == "" {
		err := eris.Errorf("owning container %q has no ARM ID (%s) yet", owner.Owner.GetName(), genruntime.ResourceIDAnnotation)
		return "", conditions.NewReadyConditionImpactingError(err, conditions.ConditionSeverityWarning, conditions.ReasonWaitingForOwner)
	}
	return id, nil
}

// policyID is the policy's ARM ID, derived from the resolved owner on every
// call (as ASO's ARM reconciler derives its PUT target), never taken from
// the object's resource-id annotation, which its writer may change: an
// annotation that names another policy is refused.
func (r *ImmutabilityPolicyReconciler) policyID(ctx context.Context, p *policyObject) (string, error) {
	containerID, err := r.containerID(ctx, p)
	if err != nil {
		return "", err
	}
	id := PolicyID(containerID)
	if recorded, ok := resourceID(p); ok && recorded != "" && !strings.EqualFold(recorded, id) {
		err := eris.Errorf("the object's %s annotation %q is not its owner's immutability policy %q", genruntime.ResourceIDAnnotation, recorded, id)
		return "", conditions.NewReadyConditionImpactingError(err, conditions.ConditionSeverityError, conditions.ReasonFailed)
	}
	return id, nil
}

func (r *ImmutabilityPolicyReconciler) client(ctx context.Context, p *policyObject, id string) (*armraw.Client, error) {
	conn, err := r.ConnectionFactory(ctx, armraw.ConnectionObject{ARMOwnedMetaObject: p, Type: ResourceType, APIVersion: st.APIVersion, AzureNameValue: st.ImmutabilityPolicyName})
	if err != nil {
		return nil, err
	}
	if err := armraw.CheckSubscription(conn.SubscriptionID(), id); err != nil {
		return nil, err
	}
	return armraw.For(conn.Client())
}

// policy is an immutability policy as Azure sends and returns it.
type policy struct {
	ID         string           `json:"id,omitempty"`
	Etag       string           `json:"etag,omitempty"`
	Properties policyProperties `json:"properties"`
}

type policyProperties struct {
	ImmutabilityPeriodSinceCreationInDays int    `json:"immutabilityPeriodSinceCreationInDays"`
	State                                 string `json:"state,omitempty"`
	AllowProtectedAppendWrites            bool   `json:"allowProtectedAppendWrites"`
	AllowProtectedAppendWritesAll         bool   `json:"allowProtectedAppendWritesAll"`
}

// writable is what a PUT and an extend send.
type writable struct {
	Properties writableProperties `json:"properties"`
}

type writableProperties struct {
	ImmutabilityPeriodSinceCreationInDays int  `json:"immutabilityPeriodSinceCreationInDays"`
	AllowProtectedAppendWrites            bool `json:"allowProtectedAppendWrites"`
	AllowProtectedAppendWritesAll         bool `json:"allowProtectedAppendWritesAll"`
}

// etagOf is the policy's ETag: the ETag header, or the body's etag.
func etagOf(resp *armraw.Response, p *policy) string {
	if e := resp.Header.Get("ETag"); e != "" {
		return e
	}
	return p.Etag
}

func (r *ImmutabilityPolicyReconciler) call(ctx context.Context, c *armraw.Client, method, path, etag string, body any) (*policy, error) {
	req := armraw.Request{Method: method, Path: path, APIVersion: st.APIVersion, Body: body}
	if etag != "" {
		req.Header = armraw.IfMatch(etag)
	}
	resp, err := c.Do(ctx, req)
	if err != nil {
		return nil, err
	}
	out := &policy{}
	if err := resp.Into(out); err != nil {
		return nil, eris.Wrap(err, "reading the immutability policy")
	}
	out.Etag = etagOf(resp, out)
	return out, nil
}

// read is the policy Azure holds, or nil when it has none (or only what a
// DELETE leaves: an unlocked policy of 0 days).
func (r *ImmutabilityPolicyReconciler) read(ctx context.Context, c *armraw.Client, id string) (*policy, error) {
	p, err := r.call(ctx, c, http.MethodGet, id, "", nil)
	if err != nil {
		if armraw.IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	if p.Properties.ImmutabilityPeriodSinceCreationInDays == 0 && !strings.EqualFold(p.Properties.State, stateLocked) {
		return nil, nil
	}
	return p, nil
}

func locked(p *policy) bool { return p != nil && strings.EqualFold(p.Properties.State, stateLocked) }

func settingsMatch(p *policy, spec *st.StorageAccountsBlobServicesContainersImmutabilityPolicy_Spec) bool {
	return p.Properties.ImmutabilityPeriodSinceCreationInDays == spec.ImmutabilityPeriodSinceCreationInDays &&
		p.Properties.AllowProtectedAppendWrites == spec.AllowProtectedAppendWrites &&
		p.Properties.AllowProtectedAppendWritesAll == spec.AllowProtectedAppendWritesAll
}

func (r *ImmutabilityPolicyReconciler) CreateOrUpdate(
	ctx context.Context,
	log logr.Logger,
	recorder record.EventRecorder,
	obj genruntime.MetaObject,
	_ annotations.ResolvedReconcilePolicies,
) (ctrl.Result, error) {
	p, err := asPolicy(obj)
	if err != nil {
		return ctrl.Result{}, err
	}
	id, err := r.policyID(ctx, p)
	if err != nil {
		return ctrl.Result{}, err
	}
	c, err := r.client(ctx, p, id)
	if err != nil {
		return ctrl.Result{}, err
	}
	current, err := r.read(ctx, c, id)
	if err != nil {
		return ctrl.Result{}, armraw.Classify(err, "reading the immutability policy")
	}
	spec := &p.Spec

	if !locked(current) {
		if current == nil || !settingsMatch(current, spec) {
			etag := ""
			if current != nil {
				etag = current.Etag
			}
			log.V(0).Info("Setting the immutability policy", "id", id, "days", spec.ImmutabilityPeriodSinceCreationInDays)
			body := writable{Properties: writableProperties{
				ImmutabilityPeriodSinceCreationInDays: spec.ImmutabilityPeriodSinceCreationInDays,
				AllowProtectedAppendWrites:            spec.AllowProtectedAppendWrites,
				AllowProtectedAppendWritesAll:         spec.AllowProtectedAppendWritesAll,
			}}
			if current, err = r.call(ctx, c, http.MethodPut, id, etag, body); err != nil {
				return ctrl.Result{}, armraw.Classify(err, "setting the immutability policy")
			}
		}
		if spec.Locked && settingsMatch(current, spec) {
			log.V(0).Info("Locking the immutability policy (irreversible)", "id", id)
			recorder.Eventf(p, corev1.EventTypeNormal, "Locking", "Locking the immutability policy %s; a locked policy cannot be unlocked, shortened or deleted", id)
			if current, err = r.call(ctx, c, http.MethodPost, id+"/lock", current.Etag, nil); err != nil {
				return ctrl.Result{}, armraw.Classify(err, "locking the immutability policy")
			}
		}
		writeStatus(p, current)
		return ctrl.Result{}, nil
	}

	// Locked: only a longer period can be asked for (extend).
	writeStatus(p, current)
	have := current.Properties
	if spec.ImmutabilityPeriodSinceCreationInDays < have.ImmutabilityPeriodSinceCreationInDays ||
		spec.AllowProtectedAppendWrites != have.AllowProtectedAppendWrites ||
		spec.AllowProtectedAppendWritesAll != have.AllowProtectedAppendWritesAll {
		err := eris.Errorf("the immutability policy is locked (%d days, allowProtectedAppendWrites %t, allowProtectedAppendWritesAll %t): a locked policy can only be extended to a longer period",
			have.ImmutabilityPeriodSinceCreationInDays, have.AllowProtectedAppendWrites, have.AllowProtectedAppendWritesAll)
		return ctrl.Result{}, conditions.NewReadyConditionImpactingError(err, conditions.ConditionSeverityError, ReasonLockedPolicyChangeRefused)
	}
	if spec.ImmutabilityPeriodSinceCreationInDays > have.ImmutabilityPeriodSinceCreationInDays {
		log.V(0).Info("Extending the locked immutability policy", "id", id, "from", have.ImmutabilityPeriodSinceCreationInDays, "to", spec.ImmutabilityPeriodSinceCreationInDays)
		body := writable{Properties: writableProperties{
			ImmutabilityPeriodSinceCreationInDays: spec.ImmutabilityPeriodSinceCreationInDays,
			AllowProtectedAppendWrites:            have.AllowProtectedAppendWrites,
			AllowProtectedAppendWritesAll:         have.AllowProtectedAppendWritesAll,
		}}
		if current, err = r.call(ctx, c, http.MethodPost, id+"/extend", current.Etag, body); err != nil {
			return ctrl.Result{}, armraw.Classify(err, "extending the immutability policy")
		}
		writeStatus(p, current)
	}
	if !spec.Locked {
		err := eris.New("the immutability policy is locked in Azure, though spec.locked is false: set spec.locked to true (a locked policy cannot be unlocked)")
		return ctrl.Result{}, conditions.NewReadyConditionImpactingError(err, conditions.ConditionSeverityWarning, ReasonLockedInAzure)
	}
	return ctrl.Result{}, nil
}

func writeStatus(p *policyObject, current *policy) {
	s := &p.Status
	s.Id, s.Etag = current.ID, current.Etag
	s.State = current.Properties.State
	if s.State == "" {
		s.State = stateUnlocked
	}
	s.ImmutabilityPeriodSinceCreationInDays = current.Properties.ImmutabilityPeriodSinceCreationInDays
	s.AllowProtectedAppendWrites = current.Properties.AllowProtectedAppendWrites
	s.AllowProtectedAppendWritesAll = current.Properties.AllowProtectedAppendWritesAll
}

// Delete deletes an unlocked policy (If-Match its ETag) and refuses a
// locked one, which Azure never deletes: the object stays, Ready false,
// until it carries reconcile-policy: detach-on-delete (which ASO's generic
// reconciler applies before calling Delete). A policy, or a container,
// Azure no longer has is deleted already.
func (r *ImmutabilityPolicyReconciler) Delete(ctx context.Context, log logr.Logger, _ record.EventRecorder, obj genruntime.MetaObject) (ctrl.Result, error) {
	p, err := asPolicy(obj)
	if err != nil {
		return ctrl.Result{}, err
	}
	if recorded, ok := resourceID(p); !ok || recorded == "" {
		return ctrl.Result{}, nil // never claimed, so never made
	}
	if _, err := r.ResourceResolver.ResolveOwner(ctx, p); err != nil {
		var notFound *core.ReferenceNotFound
		if eris.As(err, &notFound) {
			// The container's object is gone: ASO deletes the container, and
			// the policy with it in Azure; nothing is sent from here.
			log.V(0).Info("The owning container's object is gone; leaving the policy to the container's delete")
			return ctrl.Result{}, nil
		}
	}
	id, err := r.policyID(ctx, p)
	if err != nil {
		return ctrl.Result{}, err
	}
	c, err := r.client(ctx, p, id)
	if err != nil {
		return ctrl.Result{}, err
	}
	current, err := r.read(ctx, c, id)
	if err != nil {
		return ctrl.Result{}, armraw.Classify(err, "reading the immutability policy")
	}
	if current == nil {
		return ctrl.Result{}, nil
	}
	if locked(current) {
		writeStatus(p, current)
		err := eris.Errorf("the immutability policy %s is locked and Azure cannot delete it; set the annotation serviceoperator.azure.com/reconcile-policy: detach-on-delete to remove the object and keep the policy (it takes effect at the next retry, or at once on a change of the spec)", id)
		conditions.SetCondition(p, conditions.Condition{
			Type: conditions.ConditionTypeReady, Status: metav1.ConditionFalse, Severity: conditions.ConditionSeverityError,
			Reason: ReasonLockedPolicyCannotBeDeleted.Name, Message: err.Error(), ObservedGeneration: p.GetGeneration(),
			LastTransitionTime: metav1.Now(),
		})
		log.V(0).Info("Refusing to delete a locked immutability policy", "id", id)
		return ctrl.Result{RequeueAfter: LockedDeleteRequeue}, nil
	}
	log.V(0).Info("Deleting the immutability policy", "id", id)
	if _, err := r.call(ctx, c, http.MethodDelete, id, current.Etag, nil); err != nil {
		if armraw.IsNotFound(err) {
			return ctrl.Result{}, nil
		}
		return ctrl.Result{}, armraw.Classify(err, "deleting the immutability policy")
	}
	return ctrl.Result{}, nil
}

// UpdateStatus reads the policy into the status (reconcile-policy skip).
func (r *ImmutabilityPolicyReconciler) UpdateStatus(ctx context.Context, _ logr.Logger, _ record.EventRecorder, obj genruntime.MetaObject, _ annotations.ResolvedReconcilePolicies) error {
	return r.inspect(ctx, obj, false)
}

func (r *ImmutabilityPolicyReconciler) Observe(ctx context.Context, _ logr.Logger, obj genruntime.MetaObject) error {
	return r.inspect(ctx, obj, true)
}

func (r *ImmutabilityPolicyReconciler) inspect(ctx context.Context, obj genruntime.MetaObject, observe bool) error {
	p, err := asPolicy(obj)
	if err != nil {
		return err
	}
	id, err := r.policyID(ctx, p)
	if err != nil {
		return err
	}
	c, err := r.client(ctx, p, id)
	if err != nil {
		return err
	}
	current, err := r.read(ctx, c, id)
	if err != nil {
		return armraw.Classify(err, "reading the immutability policy")
	}
	if current == nil {
		err := eris.Errorf("immutability policy %s does not exist", id)
		return conditions.NewReadyConditionImpactingError(err, conditions.ConditionSeverityWarning, conditions.ReasonAzureResourceNotFound)
	}
	writeStatus(p, current)
	if !observe {
		return nil
	}
	var fields []string
	if current.Properties.ImmutabilityPeriodSinceCreationInDays != p.Spec.ImmutabilityPeriodSinceCreationInDays {
		fields = append(fields, "spec.immutabilityPeriodSinceCreationInDays")
	}
	if current.Properties.AllowProtectedAppendWrites != p.Spec.AllowProtectedAppendWrites {
		fields = append(fields, "spec.allowProtectedAppendWrites")
	}
	if current.Properties.AllowProtectedAppendWritesAll != p.Spec.AllowProtectedAppendWritesAll {
		fields = append(fields, "spec.allowProtectedAppendWritesAll")
	}
	if locked(current) != p.Spec.Locked {
		fields = append(fields, "spec.locked")
	}
	return krmpolicy.Drifted(fields...)
}

// resourceID is the ID recorded in the object's resource-id annotation.
func resourceID(obj genruntime.MetaObject) (string, bool) {
	id, ok := obj.GetAnnotations()[genruntime.ResourceIDAnnotation]
	return id, ok
}
