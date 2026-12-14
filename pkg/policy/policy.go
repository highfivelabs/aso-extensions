// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

// Package policy is what the controller may do with an extension kind's
// resource while its object exists, and what deleting the object does: the
// krm.hfl.dev/ annotations every High Five Labs extension shares, so a
// resource can be moved from one object (or cluster) to another with no
// write to Azure (docs/plan.md, "Moving a resource between clusters").
//
//   - krm.hfl.dev/reconcile-policy: manage (the default) reconciles as ASO
//     does, but sends no PUT when Azure holds what the spec sets already;
//     observe reads the resource, sets the status from it and reports each
//     field the spec sets that Azure holds differently (Ready False,
//     Drifted), never writing; pause sends nothing at all, not even a read.
//   - krm.hfl.dev/deletion-policy: delete (the default) deletes the
//     resource with a managed object; abandon leaves it. A paused or
//     observed object is never deleted in Azure: deleting it releases the
//     resource.
//
// A value the controller does not know is never guessed at: the object
// sends nothing, its deletion waits, and the Ready condition names the
// value (InvalidAnnotation). ASO's own serviceoperator.azure.com/reconcile-policy
// (skip, detach-on-delete) still applies first.
package policy

import (
	"context"
	"fmt"
	"slices"

	"github.com/go-logr/logr"
	"github.com/rotisserie/eris"
	"k8s.io/client-go/tools/record"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/predicate"

	"github.com/Azure/azure-service-operator/v2/pkg/common/annotations"
	"github.com/Azure/azure-service-operator/v2/pkg/genruntime"
	"github.com/Azure/azure-service-operator/v2/pkg/genruntime/conditions"
	"github.com/Azure/azure-service-operator/v2/pkg/genruntime/retry"
	"github.com/Azure/azure-service-operator/v2/pkg/outoftree"

	"github.com/highfivelabs/aso-extensions/pkg/drift"
	"github.com/highfivelabs/aso-extensions/pkg/slot"
)

const (
	// ReconcilePolicyAnnotation is what the controller may do while the
	// object exists: manage, observe or pause.
	ReconcilePolicyAnnotation = "krm.hfl.dev/reconcile-policy"
	// DeletionPolicyAnnotation is what deleting the object does: delete or
	// abandon.
	DeletionPolicyAnnotation = "krm.hfl.dev/deletion-policy"

	Manage  = "manage"
	Observe = "observe"
	Pause   = "pause"
	Delete  = "delete"
	Abandon = "abandon"

	// ReasonDrifted is the Ready reason of an observed object whose spec
	// Azure holds differently; the message names the fields.
	ReasonDrifted = "Drifted"
	// ReasonPaused is the Ready reason of a paused object.
	ReasonPaused = "Paused"
	// ReasonInvalidAnnotation is the Ready reason of an object with a
	// value of either annotation the controller does not know.
	ReasonInvalidAnnotation = "InvalidAnnotation"

	// driftFieldsShown is how many fields a Drifted message names.
	driftFieldsShown = 10
)

// Policies are an object's two settings, read from its annotations.
type Policies struct {
	Reconcile string
	Deletion  string
}

// Read reads obj's policies, with their defaults, or an error naming a
// value it does not know.
func Read(obj genruntime.MetaObject) (Policies, error) {
	a := obj.GetAnnotations()
	p := Policies{Reconcile: Manage, Deletion: Delete}
	if v, ok := a[ReconcilePolicyAnnotation]; ok {
		switch v {
		case Manage, Observe, Pause:
			p.Reconcile = v
		default:
			return p, fmt.Errorf("unknown %s %q: use %s, %s or %s; nothing is sent until it is fixed",
				ReconcilePolicyAnnotation, v, Manage, Observe, Pause)
		}
	}
	if v, ok := a[DeletionPolicyAnnotation]; ok {
		switch v {
		case Delete, Abandon:
			p.Deletion = v
		default:
			return p, fmt.Errorf("unknown %s %q: use %s or %s; nothing is sent until it is fixed",
				DeletionPolicyAnnotation, v, Delete, Abandon)
		}
	}
	return p, nil
}

// Differ is the comparison the generated kinds use before a PUT
// (drift.Compare). Another slot's tag on the resource (pkg/slot; this
// slot's is hidden from every read) is a difference too, so a managed
// object still writes, and the slot guard decides whether it may.
func Differ(body, live map[string]any) []string {
	diff := drift.Compare(body, live)
	if tags, _ := live["tags"].(map[string]any); tags != nil {
		if _, held := tags[slot.Tag]; held {
			diff = append(diff, "tags."+slot.Tag)
		}
	}
	return diff
}

// observed drops what only managing cares about from an observation: the
// slot tag (an observing object writes nothing, so the slot that holds the
// resource is no drift).
func observed(diff []string) []string {
	out := diff[:0:0]
	for _, d := range diff {
		if d != "tags."+slot.Tag {
			out = append(out, d)
		}
	}
	return out
}

// Reconciler applies the policies to a generated kind's reconciler, and
// gives it the Differ.
func Reconciler(inner *outoftree.AzureDeploymentReconciler) genruntime.Reconciler {
	inner.Differ = Differ
	return &reconciler{inner: inner, observe: func(ctx context.Context, log logr.Logger, recorder record.EventRecorder, obj genruntime.MetaObject) error {
		result, err := inner.Observe(ctx, log, recorder, obj)
		if err != nil {
			return err
		}
		if !result.Found {
			return NotFound("Azure has no %s", obj.GetAnnotations()[genruntime.ResourceIDAnnotation])
		}
		return Drifted(observed(result.Diff)...)
	}}
}

// HandWrittenReconciler applies the same policies to a data-plane or custom
// ARM reconciler. Observe reads status and reports drift without writing.
type HandWrittenReconciler interface {
	genruntime.Reconciler
	Observe(context.Context, logr.Logger, genruntime.MetaObject) error
}

func HandWritten(inner HandWrittenReconciler) genruntime.Reconciler {
	return &reconciler{inner: inner, observe: func(ctx context.Context, log logr.Logger, _ record.EventRecorder, obj genruntime.MetaObject) error {
		return inner.Observe(ctx, log, obj)
	}}
}

type reconciler struct {
	inner   genruntime.Reconciler
	observe func(context.Context, logr.Logger, record.EventRecorder, genruntime.MetaObject) error
}

var _ genruntime.Reconciler = &reconciler{}

// NotFound reports a missing observed resource.
func NotFound(format string, args ...any) error {
	return conditions.NewReadyConditionImpactingError(
		eris.Errorf(format, args...), conditions.ConditionSeverityWarning, conditions.ReasonAzureResourceNotFound)
}

// Drifted reports differing field names without including their values.
func Drifted(fields ...string) error {
	if len(fields) == 0 {
		return nil
	}
	fields = slices.Clone(fields)
	slices.Sort(fields)
	return conditions.NewReadyConditionImpactingError(
		eris.Errorf("observed: Azure differs at these fields: %s", drift.Summary(fields, driftFieldsShown)),
		conditions.ConditionSeverityWarning,
		conditions.Reason{Name: ReasonDrifted, RetryClassification: retry.Slow})
}

func paused() error {
	// An Info condition does not replace Ready True of the same generation.
	return conditions.NewReadyConditionImpactingError(
		eris.Errorf("%s is %s: nothing is sent to Azure", ReconcilePolicyAnnotation, Pause),
		conditions.ConditionSeverityWarning,
		conditions.Reason{Name: ReasonPaused, RetryClassification: retry.None})
}

func invalid(err error) error {
	return conditions.NewReadyConditionImpactingError(err, conditions.ConditionSeverityError,
		conditions.Reason{Name: ReasonInvalidAnnotation, RetryClassification: retry.None})
}

func (r *reconciler) CreateOrUpdate(
	ctx context.Context,
	log logr.Logger,
	eventRecorder record.EventRecorder,
	obj genruntime.MetaObject,
	reconcilePolicies annotations.ResolvedReconcilePolicies,
) (ctrl.Result, error) {
	p, err := Read(obj)
	if err != nil {
		return ctrl.Result{}, invalid(err)
	}
	switch p.Reconcile {
	case Pause:
		return ctrl.Result{}, paused()
	case Observe:
		return ctrl.Result{}, r.observe(ctx, log, eventRecorder, obj)
	default:
		return r.inner.CreateOrUpdate(ctx, log, eventRecorder, obj, reconcilePolicies)
	}
}

func (r *reconciler) Delete(
	ctx context.Context,
	log logr.Logger,
	eventRecorder record.EventRecorder,
	obj genruntime.MetaObject,
) (ctrl.Result, error) {
	p, err := Read(obj)
	if err != nil {
		return ctrl.Result{}, invalid(err)
	}
	if p.Deletion == Abandon || p.Reconcile != Manage {
		log.V(1).Info("Releasing the resource: nothing is sent to Azure", "reconcilePolicy", p.Reconcile, "deletionPolicy", p.Deletion)
		return ctrl.Result{}, nil
	}
	return r.inner.Delete(ctx, log, eventRecorder, obj)
}

func (r *reconciler) Claim(ctx context.Context, log logr.Logger, eventRecorder record.EventRecorder, obj genruntime.MetaObject) error {
	return r.inner.Claim(ctx, log, eventRecorder, obj)
}

func (r *reconciler) UpdateStatus(
	ctx context.Context,
	log logr.Logger,
	eventRecorder record.EventRecorder,
	obj genruntime.MetaObject,
	reconcilePolicies annotations.ResolvedReconcilePolicies,
) error {
	p, err := Read(obj)
	if err != nil {
		return invalid(err)
	}
	if p.Reconcile == Pause {
		return paused()
	}
	if p.Reconcile == Observe {
		return r.observe(ctx, log, eventRecorder, obj)
	}
	return r.inner.UpdateStatus(ctx, log, eventRecorder, obj, reconcilePolicies)
}

// Changed passes an update that adds, changes or removes either annotation,
// so a change of policy is acted on at once (ASO's predicate passes only
// its own).
func Changed() predicate.Predicate {
	return predicate.Funcs{
		CreateFunc:  func(event.CreateEvent) bool { return false },
		DeleteFunc:  func(event.DeleteEvent) bool { return false },
		GenericFunc: func(event.GenericEvent) bool { return false },
		UpdateFunc: func(e event.UpdateEvent) bool {
			if e.ObjectOld == nil || e.ObjectNew == nil {
				return false
			}
			o, n := e.ObjectOld.GetAnnotations(), e.ObjectNew.GetAnnotations()
			for _, k := range []string{ReconcilePolicyAnnotation, DeletionPolicyAnnotation} {
				ov, oOK := o[k]
				nv, nOK := n[k]
				if ov != nv || oOK != nOK {
					return true
				}
			}
			return false
		},
	}
}
