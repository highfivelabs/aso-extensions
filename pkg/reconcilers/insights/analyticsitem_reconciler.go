// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

// Package insights reconciles ComponentsAnalyticsItem: a saved Analytics
// query, function or folder of an Application Insights component
// (Microsoft.Insights/components/{analyticsItems,myanalyticsItems}, API
// 2015-05-01). ARM names an item by a query parameter, not a path segment
// (.../components/{c}/{scopePath}/item?id=...), so ASO's generator cannot
// model it; it is written by hand on ASO's generic reconciler, as
// VaultsProtectedItem is: ASO's claim (waits for a Ready component, sets the
// owner reference), ASO's resolver, ASO's ARM connection (the credential ASO
// picks for the object) and ASO's subscription check, with the requests
// made through pkg/armraw.
//
// Azure assigns an item's ID when it is first PUT; the reconciler keeps it
// in the object's resource-id annotation
// (<component>/<scopePath>/<id>) and in status.id. An item already in the
// component under the same name is adopted (GET ?name=, then PUT with its
// ID), as ASO adopts what it finds; overrideItem is never sent.
package insights

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	"github.com/go-logr/logr"
	"github.com/rotisserie/eris"
	"k8s.io/client-go/tools/record"
	ctrl "sigs.k8s.io/controller-runtime"

	"github.com/Azure/azure-service-operator/v2/pkg/common/annotations"
	"github.com/Azure/azure-service-operator/v2/pkg/genruntime"
	"github.com/Azure/azure-service-operator/v2/pkg/genruntime/conditions"
	"github.com/Azure/azure-service-operator/v2/pkg/outoftree"

	ai "github.com/highfivelabs/aso-extensions/apis/insights/v20150501"
	"github.com/highfivelabs/aso-extensions/pkg/armraw"
)

const (
	// ResourceType is the ARM type the item is under (its component's).
	ResourceType = "Microsoft.Insights/components"

	scopeShared = "shared"
	scopeUser   = "user"
)

// ScopePath is the path segment of a scope: analyticsItems for shared
// items, myanalyticsItems for the user's own.
func ScopePath(scope string) string {
	if scope == scopeUser {
		return "myanalyticsItems"
	}
	return "analyticsItems"
}

var _ genruntime.Reconciler = &AnalyticsItemReconciler{}

// AnalyticsItemReconciler reconciles ComponentsAnalyticsItem.
type AnalyticsItemReconciler struct {
	outoftree.ARMOwnedResourceReconcilerCommon
	ResourceResolver  *outoftree.Resolver
	ConnectionFactory outoftree.ARMConnectionFactory
}

func NewAnalyticsItemReconciler(
	kubeClient outoftree.KubeClient,
	resourceResolver *outoftree.Resolver,
	positiveConditions *conditions.PositiveConditionBuilder,
	connectionFactory outoftree.ARMConnectionFactory,
) *AnalyticsItemReconciler {
	return &AnalyticsItemReconciler{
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

func asItem(obj genruntime.MetaObject) (*ai.ComponentsAnalyticsItem, error) {
	item, ok := obj.(*ai.ComponentsAnalyticsItem)
	if !ok {
		return nil, eris.Errorf("cannot modify resource that is not of type *ComponentsAnalyticsItem. Type is %T", obj)
	}
	return item, nil
}

func scopeOf(item *ai.ComponentsAnalyticsItem) string {
	if item.Spec.Scope == scopeUser {
		return scopeUser
	}
	return scopeShared
}

// ItemID is the ID the object records: the component's ARM ID, the scope
// path and, once Azure has assigned it, the item's ID.
func ItemID(componentID, scope, id string) string {
	base := strings.TrimRight(componentID, "/") + "/" + ScopePath(scope)
	if id == "" {
		return base
	}
	return base + "/" + id
}

// parseItemID splits a recorded ID into the component's ARM ID and the
// item's ID (empty when none was assigned yet).
func parseItemID(recorded string) (componentID, id string, err error) {
	lower := strings.ToLower(recorded)
	for _, seg := range []string{"/myanalyticsitems", "/analyticsitems"} {
		if i := strings.LastIndex(lower, seg); i > 0 {
			rest := strings.TrimPrefix(recorded[i+len(seg):], "/")
			if strings.Contains(rest, "/") {
				break
			}
			return recorded[:i], rest, nil
		}
	}
	return "", "", eris.Errorf("%q is not an Analytics item ID", recorded)
}

// Claim waits for a Ready component and sets the owner reference (ASO's
// ClaimResource), writes the item's name into the spec when it is empty
// (the claim's commit records it, so it never moves), and records the
// component's ID with the scope path.
func (r *AnalyticsItemReconciler) Claim(ctx context.Context, log logr.Logger, _ record.EventRecorder, obj genruntime.MetaObject) error {
	item, err := asItem(obj)
	if err != nil {
		return err
	}
	if err := r.ClaimResource(ctx, log, item); err != nil {
		return err
	}
	if item.Spec.AzureName == "" {
		item.Spec.AzureName = item.Name
	}
	componentID, err := r.componentID(ctx, item)
	if err != nil {
		return err
	}
	if _, ok := resourceID(item); !ok {
		genruntime.AddAnnotation(item, genruntime.ResourceIDAnnotation, ItemID(componentID, scopeOf(item), ""))
	}
	return nil
}

// componentID is the owning component's ARM ID: the ID ASO records on it,
// or the owner's ARM ID.
func (r *AnalyticsItemReconciler) componentID(ctx context.Context, item *ai.ComponentsAnalyticsItem) (string, error) {
	owner, err := r.ResourceResolver.ResolveOwner(ctx, item)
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
		err := eris.Errorf("owning component %q has no ARM ID (%s) yet", owner.Owner.GetName(), genruntime.ResourceIDAnnotation)
		return "", conditions.NewReadyConditionImpactingError(err, conditions.ConditionSeverityWarning, conditions.ReasonWaitingForOwner)
	}
	return id, nil
}

// connection is ASO's ARM connection for the object, after ASO's check that
// the component is in the credential's subscription. For a user item it
// also checks that the credential is the one the item was made with.
func (r *AnalyticsItemReconciler) connection(ctx context.Context, item *ai.ComponentsAnalyticsItem, componentID string, record bool) (*armraw.Client, error) {
	conn, err := r.ConnectionFactory(ctx, armraw.ConnectionObject{ARMOwnedMetaObject: item, Type: ResourceType, APIVersion: ai.APIVersion, AzureNameValue: item.AzureName()})
	if err != nil {
		return nil, err
	}
	if err := armraw.CheckSubscription(conn.SubscriptionID(), componentID); err != nil {
		return nil, err
	}
	if scopeOf(item) == scopeUser {
		from := conn.CredentialFrom().String()
		switch {
		case item.Status.CredentialFrom == "" && record:
			item.Status.CredentialFrom = from
		case item.Status.CredentialFrom != "" && item.Status.CredentialFrom != from:
			err := eris.Errorf("this user item was made with the credential %q and the object now uses %q: a user item belongs to the identity that made it, which another credential cannot see", item.Status.CredentialFrom, from)
			return nil, conditions.NewReadyConditionImpactingError(err, conditions.ConditionSeverityError, conditions.ReasonFailed)
		}
	}
	return armraw.For(conn.Client())
}

// analyticsItem is an item as Azure sends and returns it.
type analyticsItem struct {
	ID           string          `json:"Id,omitempty"`
	Name         string          `json:"Name,omitempty"`
	Content      string          `json:"Content,omitempty"`
	Version      string          `json:"Version,omitempty"`
	Scope        string          `json:"Scope,omitempty"`
	Type         string          `json:"Type,omitempty"`
	TimeCreated  string          `json:"TimeCreated,omitempty"`
	TimeModified string          `json:"TimeModified,omitempty"`
	Properties   *itemProperties `json:"Properties,omitempty"`
}

type itemProperties struct {
	FunctionAlias string `json:"functionAlias,omitempty"`
}

func (i *analyticsItem) alias() string {
	if i.Properties == nil {
		return ""
	}
	return i.Properties.FunctionAlias
}

func desired(item *ai.ComponentsAnalyticsItem, id string) *analyticsItem {
	body := &analyticsItem{ID: id, Name: item.AzureName(), Content: item.Spec.Content, Scope: scopeOf(item), Type: item.Spec.Type}
	if item.Spec.FunctionAlias != "" {
		body.Properties = &itemProperties{FunctionAlias: item.Spec.FunctionAlias}
	}
	return body
}

func matches(current, want *analyticsItem) bool {
	return current.Name == want.Name && current.Content == want.Content &&
		strings.EqualFold(current.Type, want.Type) && current.alias() == want.alias()
}

// get reads the item by its ID or, with no ID, by its name; nil when Azure
// has none.
func get(ctx context.Context, c *armraw.Client, componentID, scope, id, name string) (*analyticsItem, error) {
	q := url.Values{}
	if id != "" {
		q.Set("id", id)
	} else {
		q.Set("name", name)
	}
	resp, err := c.Do(ctx, armraw.Request{Method: http.MethodGet, Path: ItemID(componentID, scope, "") + "/item", APIVersion: ai.APIVersion, Query: q})
	if err != nil {
		if armraw.IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	current := &analyticsItem{}
	if err := resp.Into(current); err != nil {
		return nil, eris.Wrap(err, "reading the Analytics item")
	}
	return current, nil
}

func (r *AnalyticsItemReconciler) CreateOrUpdate(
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
	recorded, ok := resourceID(item)
	if !ok || recorded == "" {
		return ctrl.Result{}, eris.New("the Analytics item has no ID; it was not claimed")
	}
	componentID, id, err := parseItemID(recorded)
	if err != nil {
		return ctrl.Result{}, err
	}
	scope := scopeOf(item)
	client, err := r.connection(ctx, item, componentID, true)
	if err != nil {
		return ctrl.Result{}, err
	}

	var current *analyticsItem
	if id != "" {
		if current, err = get(ctx, client, componentID, scope, id, ""); err != nil {
			return ctrl.Result{}, armraw.Classify(err, "reading the Analytics item")
		}
		if current == nil {
			log.V(0).Info("The Analytics item is gone from Azure; making it again", "id", id)
			id = ""
		}
	}
	if id == "" {
		// Not made by this object yet: adopt an item of the same name.
		if current, err = get(ctx, client, componentID, scope, "", item.AzureName()); err != nil {
			return ctrl.Result{}, armraw.Classify(err, "looking for the Analytics item by name")
		}
		if current != nil && current.ID != "" && strings.EqualFold(current.Type, item.Spec.Type) {
			id = current.ID
			log.V(0).Info("Adopting the Analytics item of the same name", "id", id)
			genruntime.AddAnnotation(item, genruntime.ResourceIDAnnotation, ItemID(componentID, scope, id))
		} else {
			current = nil
		}
	}

	want := desired(item, id)
	if current != nil && matches(current, want) {
		writeStatus(item, current)
		return ctrl.Result{}, nil
	}
	log.V(0).Info("Saving the Analytics item", "component", componentID, "scope", scope, "id", id)
	resp, err := client.Do(ctx, armraw.Request{Method: http.MethodPut, Path: ItemID(componentID, scope, "") + "/item", APIVersion: ai.APIVersion, Body: want})
	if err != nil {
		return ctrl.Result{}, armraw.Classify(err, "saving the Analytics item")
	}
	saved := &analyticsItem{}
	if err := resp.Into(saved); err != nil {
		return ctrl.Result{}, eris.Wrap(err, "reading the saved Analytics item")
	}
	if saved.ID == "" {
		return ctrl.Result{}, eris.New("Azure saved the Analytics item but returned no Id")
	}
	genruntime.AddAnnotation(item, genruntime.ResourceIDAnnotation, ItemID(componentID, scope, saved.ID))
	writeStatus(item, saved)
	return ctrl.Result{}, nil
}

func writeStatus(item *ai.ComponentsAnalyticsItem, current *analyticsItem) {
	s := &item.Status
	s.Id, s.Name, s.Scope, s.Type = current.ID, current.Name, current.Scope, current.Type
	s.Content, s.FunctionAlias, s.Version = current.Content, current.alias(), current.Version
	s.TimeCreated, s.TimeModified = current.TimeCreated, current.TimeModified
}

// Delete deletes the item by its ID, or by its name when no ID was
// recorded; an item, or a component, Azure no longer has is deleted
// already.
func (r *AnalyticsItemReconciler) Delete(ctx context.Context, log logr.Logger, _ record.EventRecorder, obj genruntime.MetaObject) (ctrl.Result, error) {
	item, err := asItem(obj)
	if err != nil {
		return ctrl.Result{}, err
	}
	recorded, ok := resourceID(item)
	if !ok || recorded == "" {
		return ctrl.Result{}, nil // never claimed, so never made
	}
	componentID, id, err := parseItemID(recorded)
	if err != nil {
		return ctrl.Result{}, err
	}
	client, err := r.connection(ctx, item, componentID, false)
	if err != nil {
		return ctrl.Result{}, err
	}
	q := url.Values{}
	if id != "" {
		q.Set("id", id)
	} else {
		q.Set("name", item.AzureName())
	}
	log.V(0).Info("Deleting the Analytics item", "component", componentID, "id", id)
	if _, err := client.Do(ctx, armraw.Request{Method: http.MethodDelete, Path: ItemID(componentID, scopeOf(item), "") + "/item", APIVersion: ai.APIVersion, Query: q}); err != nil {
		if armraw.IsNotFound(err) {
			return ctrl.Result{}, nil
		}
		return ctrl.Result{}, armraw.Classify(err, "deleting the Analytics item")
	}
	return ctrl.Result{}, nil
}

// UpdateStatus reads the item into the status (reconcile-policy skip).
func (r *AnalyticsItemReconciler) UpdateStatus(ctx context.Context, _ logr.Logger, _ record.EventRecorder, obj genruntime.MetaObject, _ annotations.ResolvedReconcilePolicies) error {
	item, err := asItem(obj)
	if err != nil {
		return err
	}
	recorded, ok := resourceID(item)
	if !ok || recorded == "" {
		return eris.New("the Analytics item has no ID; it was not claimed")
	}
	componentID, id, err := parseItemID(recorded)
	if err != nil {
		return err
	}
	client, err := r.connection(ctx, item, componentID, false)
	if err != nil {
		return err
	}
	current, err := get(ctx, client, componentID, scopeOf(item), id, item.AzureName())
	if err != nil {
		return armraw.Classify(err, "reading the Analytics item")
	}
	if current == nil {
		err := eris.Errorf("the Analytics item %q does not exist in %s", item.AzureName(), componentID)
		return conditions.NewReadyConditionImpactingError(err, conditions.ConditionSeverityWarning, conditions.ReasonAzureResourceNotFound)
	}
	writeStatus(item, current)
	return nil
}

// resourceID is the ID recorded in the object's resource-id annotation.
func resourceID(obj genruntime.MetaObject) (string, bool) {
	id, ok := obj.GetAnnotations()[genruntime.ResourceIDAnnotation]
	return id, ok
}
