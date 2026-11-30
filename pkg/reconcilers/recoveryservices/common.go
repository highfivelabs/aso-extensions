// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package recoveryservices

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/arm"
	"github.com/rotisserie/eris"
	ctrl "sigs.k8s.io/controller-runtime"

	"github.com/Azure/azure-service-operator/v2/pkg/genruntime"
	"github.com/Azure/azure-service-operator/v2/pkg/genruntime/conditions"
	"github.com/Azure/azure-service-operator/v2/pkg/genruntime/core"
	"github.com/Azure/azure-service-operator/v2/pkg/outoftree"

	rsv "github.com/highfivelabs/aso-extensions/apis/recoveryservices/v20260701"
)

// What the hand-written Recovery Services kinds share: they sit under a
// path segment that is no resource (backupFabrics/Azure, or a replication
// network Azure discovers), so each builds its ARM ID itself, and each
// follows Azure's long-running PUT, POST and DELETE with ASO's ARM client,
// keeping a pending operation in ASO's poller annotations.

const (
	// ASO's poller annotations (internal/reconcilers), so a pending
	// operation reads the same on our objects as on ASO's.
	pollerResumeTokenAnnotation = "serviceoperator.azure.com/poller-resume-token"
	pollerResumeIDAnnotation    = "serviceoperator.azure.com/poller-resume-id"

	// What a pending operation is (the poller's ID annotation).
	pollerRefresh = "RecoveryServices.RefreshContainers"
	pollerInquire = "RecoveryServices.InquireContainer"
	pollerCreate  = "GenericClient.CreateOrUpdateByID"
	pollerDelete  = "GenericClient.DeleteByID"
)

// PollInterval is how long to wait before following a pending operation
// when Azure does not say (Retry-After). Tests shorten it.
var PollInterval = 10 * time.Second

// armCommon is the part of a hand-written Recovery Services reconciler that
// reaches Kubernetes and Resource Manager the way ASO's own reconciler does.
type armCommon struct {
	outoftree.ARMOwnedResourceReconcilerCommon
	ResourceResolver  *outoftree.Resolver
	ConnectionFactory outoftree.ARMConnectionFactory
}

func newARMCommon(
	kubeClient outoftree.KubeClient,
	resourceResolver *outoftree.Resolver,
	positiveConditions *conditions.PositiveConditionBuilder,
	connectionFactory outoftree.ARMConnectionFactory,
) armCommon {
	return armCommon{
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

// ownerID is the owner's ARM ID: the ID ASO records on the owning object,
// or the owner's ARM ID.
func (r *armCommon) ownerID(ctx context.Context, obj genruntime.ARMOwnedMetaObject) (string, error) {
	owner, err := r.ResourceResolver.ResolveOwner(ctx, obj)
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
		err := eris.Errorf("owner %q has no ARM ID (%s) yet", owner.Owner.GetName(), genruntime.ResourceIDAnnotation)
		return "", conditions.NewReadyConditionImpactingError(err, conditions.ConditionSeverityWarning, conditions.ReasonWaitingForOwner)
	}
	return id, nil
}

// resolve is the ARM ID a reference names, through ASO's resolver: an ARM ID
// as given, or the ID ASO records on the named object.
func (r *armCommon) resolve(ctx context.Context, obj genruntime.MetaObject, ref *genruntime.ResourceReference, field string) (string, error) {
	if ref == nil {
		return "", conditions.NewReadyConditionImpactingError(eris.Errorf("spec.%s is required", field), conditions.ConditionSeverityError, conditions.ReasonFailed)
	}
	id, err := r.ResourceResolver.ResolveReferenceToARMID(ctx, ref.AsNamespacedRef(obj.GetNamespace()))
	if err != nil {
		return "", outoftree.ClassifyResolverError(eris.Wrapf(err, "resolving spec.%s", field))
	}
	return id, nil
}

// connection is ASO's ARM connection for the object (the credential ASO
// picks for it), after ASO's check that id is in the credential's
// subscription.
func (r *armCommon) connection(ctx context.Context, obj ownedObject, armType, id string) (*outoftree.GenericClient, error) {
	conn, err := r.ConnectionFactory(ctx, connectionObject{ownedObject: obj, armType: armType})
	if err != nil {
		return nil, err
	}
	if err := checkSubscription(conn.SubscriptionID(), id); err != nil {
		return nil, err
	}
	return conn.Client(), nil
}

// claimedID is the ARM ID the claim recorded.
func claimedID(obj genruntime.MetaObject) (string, error) {
	id, ok := obj.GetAnnotations()[genruntime.ResourceIDAnnotation]
	if !ok || id == "" {
		return "", eris.Errorf("%s has no ARM ID; it was not claimed", obj.GetName())
	}
	return id, nil
}

// checkSubscription is ASO's (internal/reconcilers/arm): an ID in another
// subscription than the credential's is refused, so a namespace's credential
// cannot be pointed elsewhere by an ARM ID owner.
func checkSubscription(subscriptionID, id string) error {
	parsed, err := arm.ParseResourceID(id)
	if err != nil {
		err = eris.Wrapf(err, "parsing resource ID %q", id)
		return conditions.NewReadyConditionImpactingError(err, conditions.ConditionSeverityError, conditions.ReasonFailed)
	}
	if !genruntime.CheckARMIDMatchesSubscription(subscriptionID, parsed) {
		err = eris.Errorf("SubscriptionID %q for %q resource does not match with Client Credential: %q", parsed.SubscriptionID, id, subscriptionID)
		return conditions.NewReadyConditionImpactingError(err, conditions.ConditionSeverityError, conditions.ReasonSubscriptionMismatch)
	}
	return nil
}

// wait records a pending operation in the poller annotations (the generic
// reconciler commits them) and asks to be called again.
func wait(obj genruntime.MetaObject, pollerID string, resumeToken func() (string, error), raw *http.Response) (ctrl.Result, error) {
	token, err := resumeToken()
	if err != nil {
		return ctrl.Result{}, eris.Wrap(err, "keeping the pending operation")
	}
	genruntime.AddAnnotation(obj, pollerResumeTokenAnnotation, token)
	genruntime.AddAnnotation(obj, pollerResumeIDAnnotation, pollerID)
	return ctrl.Result{RequeueAfter: retryAfter(raw)}, nil
}

func pollerOf(obj genruntime.MetaObject) (id, token string, ok bool) {
	a := obj.GetAnnotations()
	token, hasToken := a[pollerResumeTokenAnnotation]
	id, hasID := a[pollerResumeIDAnnotation]
	return id, token, hasToken && hasID
}

func clearPoller(obj genruntime.MetaObject) {
	genruntime.RemoveAnnotation(obj, pollerResumeTokenAnnotation)
	genruntime.RemoveAnnotation(obj, pollerResumeIDAnnotation)
}

// resume follows a pending operation one step with ASO's poller (Resume
// polls once and, when done, reads the result).
func resume(ctx context.Context, client *outoftree.GenericClient, pollerID, token string) (done bool, wait time.Duration, err error) {
	switch pollerID {
	case pollerRefresh, pollerInquire:
		p := client.ResumeActionPoller(pollerID)
		if err := p.Resume(ctx, client, token); err != nil {
			return false, 0, err
		}
		return p.Poller.Done(), retryAfter(p.RawResponse), nil
	case pollerCreate:
		p := client.ResumeCreatePoller(pollerID)
		if err := p.Resume(ctx, client, token); err != nil {
			return false, 0, err
		}
		return p.Poller.Done(), retryAfter(p.RawResponse), nil
	case pollerDelete:
		p := client.ResumeDeletePoller(pollerID)
		if err := p.Resume(ctx, client, token); err != nil {
			return false, 0, err
		}
		return p.Poller.Done(), retryAfter(p.RawResponse), nil
	default:
		return false, 0, eris.Errorf("unknown pending operation %q", pollerID)
	}
}

// retryAfter is Azure's Retry-After (seconds), within a minute, or
// PollInterval.
func retryAfter(resp *http.Response) time.Duration {
	if resp != nil {
		if s, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && s > 0 {
			return min(time.Duration(s)*time.Second, time.Minute)
		}
	}
	return PollInterval
}

// deleteByID deletes id, following a pending operation first: a delete is
// followed to its end; another operation still running is followed until
// it ends too, since Azure refuses a DELETE while an operation on the
// resource runs. Something Azure no longer has is deleted already.
func deleteByID(ctx context.Context, client *outoftree.GenericClient, obj genruntime.MetaObject, id, apiVersion, what string) (ctrl.Result, error) {
	if pollerID, token, pending := pollerOf(obj); pending {
		done, w, err := resume(ctx, client, pollerID, token)
		if err != nil {
			if terminal(err) {
				clearPoller(obj)
			}
			if pollerID == pollerDelete && isNotFound(err) {
				return ctrl.Result{}, nil
			}
			if pollerID == pollerDelete || !terminal(err) {
				return ctrl.Result{}, classify(err, "following the "+pollerID+" operation")
			}
			// Another operation that failed leaves nothing running: delete.
		} else {
			if !done {
				return ctrl.Result{RequeueAfter: w}, nil
			}
			clearPoller(obj)
			if pollerID == pollerDelete {
				return ctrl.Result{}, nil
			}
		}
	}
	resp, err := client.BeginDeleteByID(ctx, id, apiVersion)
	if err != nil {
		if isNotFound(err) {
			return ctrl.Result{}, nil
		}
		return ctrl.Result{}, classify(err, "deleting the "+what)
	}
	if resp.Poller.Done() {
		return ctrl.Result{}, nil
	}
	return wait(obj, pollerDelete, resp.Poller.ResumeToken, resp.RawResponse)
}

// terminal is whether following an operation failed for good (Azure
// answered with the operation's failure or a refusal), so the pending
// operation is forgotten; a transport error, a throttle (429) or a server
// error (5xx) keeps it, to be followed again.
func terminal(err error) bool {
	var re *azcore.ResponseError
	if !errors.As(err, &re) {
		return false
	}
	return re.StatusCode < 500 && re.StatusCode != http.StatusTooManyRequests
}

func isNotFound(err error) bool {
	var re *azcore.ResponseError
	return errors.As(err, &re) && re.StatusCode == http.StatusNotFound
}

// retryableCodes are ARM error codes that a later attempt may get past, as
// ASO's error classification (internal/reconcilers/arm) treats them: an
// operation already running, a conflict, a right not granted yet.
var retryableCodes = []string{"Conflict", "AnotherOperationInProgress", "OperationInProgress", "AuthorizationFailed", "ScopeLocked", "InProgress", "RetryableError", "ContainerHasDatasources"}

// classify puts an ARM error on the Ready condition as ASO's reconciler
// would: a bad request (400) whose code is not one a later attempt may get
// past is an error that waits for a change of the spec; a missing
// reference (404), a conflict or refusal that may pass (409, 403, an
// operation in progress, a lock) and anything else are warnings, retried.
func classify(err error, what string) error {
	wrapped := eris.Wrap(err, what)
	var re *azcore.ResponseError
	if errors.As(err, &re) {
		retryable := false
		for _, c := range retryableCodes {
			if strings.Contains(strings.ToLower(re.ErrorCode), strings.ToLower(c)) {
				retryable = true
			}
		}
		switch {
		case re.StatusCode == http.StatusNotFound:
			return conditions.NewReadyConditionImpactingError(wrapped, conditions.ConditionSeverityWarning, conditions.ReasonAzureResourceNotFound)
		case re.StatusCode == http.StatusBadRequest && !retryable:
			return conditions.NewReadyConditionImpactingError(wrapped, conditions.ConditionSeverityError, conditions.ReasonFailed)
		case re.StatusCode < 500:
			return conditions.NewReadyConditionImpactingError(wrapped, conditions.ConditionSeverityWarning, conditions.ReasonFailed)
		}
	}
	var notFound *core.ReferenceNotFound
	if eris.As(err, &notFound) {
		return outoftree.ClassifyResolverError(err)
	}
	return wrapped
}

// connectionObject lets ASO's ARM connection factory take one of our
// objects. The factory's signature asks for an ARMMetaObject, and it reads
// only the object's metadata (its namespace and credential annotations);
// the ARM parts are given here for completeness.
type connectionObject struct {
	ownedObject
	armType string
}

// ownedObject is one of our kinds: an object with an owner and an Azure
// name.
type ownedObject interface {
	genruntime.ARMOwnedMetaObject
	AzureName() string
}

var _ genruntime.ARMMetaObject = connectionObject{}

func (c connectionObject) GetType() string { return c.armType }

func (connectionObject) GetResourceScope() genruntime.ResourceScope {
	return genruntime.ResourceScopeResourceGroup
}

func (connectionObject) GetAPIVersion() string { return rsv.APIVersion }

func (connectionObject) GetSpec() genruntime.ConvertibleSpec { return nil }

func (connectionObject) GetStatus() genruntime.ConvertibleStatus { return nil }

func (connectionObject) NewEmptyStatus() genruntime.ConvertibleStatus { return nil }

func (connectionObject) SetStatus(genruntime.ConvertibleStatus) error {
	return eris.New("a hand-written Recovery Services kind has no ARM status conversion")
}

func (connectionObject) GetSupportedOperations() []genruntime.ResourceOperation {
	return []genruntime.ResourceOperation{genruntime.ResourceOperationGet, genruntime.ResourceOperationPut, genruntime.ResourceOperationDelete}
}

func boolOf(p *bool) bool { return p != nil && *p }
