// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

// Package armraw makes Resource Manager requests that ASO's generic ARM
// client cannot: with query parameters beyond api-version (an Application
// Insights Analytics item is named by ?id=), with headers (If-Match), and
// a POST with a body (an immutability policy's extend). Each request goes
// through a pipeline built from the generic client's own credential and
// options (ASO's GenericClient.ClientOptions: "If these options are used to
// create a new client, it will share the configured HTTP pipeline"), so the
// credential is the one ASO picks for the object and the requests pass the
// same destination guard, user agent and HTTP client as ASO's own.
//
// It also holds what the hand-written kinds on ASO's framework share: ASO's
// subscription check and the classification of ARM errors on the Ready
// condition.
package armraw

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/arm"
	armruntime "github.com/Azure/azure-sdk-for-go/sdk/azcore/arm/runtime"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/cloud"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/runtime"
	"github.com/rotisserie/eris"

	"github.com/Azure/azure-service-operator/v2/pkg/genruntime"
	"github.com/Azure/azure-service-operator/v2/pkg/genruntime/conditions"
	"github.com/Azure/azure-service-operator/v2/pkg/genruntime/core"
	"github.com/Azure/azure-service-operator/v2/pkg/outoftree"
)

// Client sends requests to Resource Manager with a generic client's
// credential and options.
type Client struct {
	endpoint string
	pl       runtime.Pipeline
}

var (
	mu      sync.Mutex
	clients = map[*outoftree.GenericClient]*Client{}
)

// For is the Client of a generic client (one per generic client, which
// ASO's connection cache keeps per credential).
func For(generic *outoftree.GenericClient) (*Client, error) {
	mu.Lock()
	defer mu.Unlock()
	if c, ok := clients[generic]; ok {
		return c, nil
	}
	opts := generic.ClientOptions()
	rm, ok := opts.Cloud.Services[cloud.ResourceManager]
	if !ok || rm.Endpoint == "" {
		return nil, eris.New("the ARM client's cloud has no Resource Manager endpoint")
	}
	pl, err := armruntime.NewPipeline("generic", "hfl", generic.Creds(), runtime.PipelineOptions{}, opts)
	if err != nil {
		return nil, eris.Wrap(err, "building the Resource Manager pipeline")
	}
	c := &Client{endpoint: rm.Endpoint, pl: pl}
	clients[generic] = c
	return c, nil
}

// Request is one Resource Manager request.
type Request struct {
	Method string
	// Path is the URL path (an ARM ID, with any suffix).
	Path       string
	APIVersion string
	// Query holds parameters beyond api-version.
	Query url.Values
	// Header holds extra headers (If-Match).
	Header http.Header
	// Body, when not nil, is sent as JSON.
	Body any
}

// Response is Resource Manager's answer to a request that succeeded.
type Response struct {
	StatusCode int
	Header     http.Header
	Body       []byte
}

// Into decodes the body into v (nothing when the body is empty).
func (r *Response) Into(v any) error {
	if len(bytes.TrimSpace(r.Body)) == 0 {
		return nil
	}
	return json.Unmarshal(r.Body, v)
}

// Do sends the request. A status of 300 or more is returned as an
// *azcore.ResponseError, as ASO's client returns it.
func (c *Client) Do(ctx context.Context, r Request) (*Response, error) {
	req, err := runtime.NewRequest(ctx, r.Method, runtime.JoinPaths(c.endpoint, r.Path))
	if err != nil {
		return nil, err
	}
	q := req.Raw().URL.Query()
	for k, vs := range r.Query {
		for _, v := range vs {
			q.Add(k, v)
		}
	}
	q.Set("api-version", r.APIVersion)
	req.Raw().URL.RawQuery = q.Encode()
	req.Raw().Header.Set("Accept", "application/json")
	for k, vs := range r.Header {
		for _, v := range vs {
			req.Raw().Header.Add(k, v)
		}
	}
	if r.Body != nil {
		if err := runtime.MarshalAsJSON(req, r.Body); err != nil {
			return nil, err
		}
	}
	resp, err := c.pl.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 300 {
		return nil, runtime.NewResponseError(resp)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	return &Response{StatusCode: resp.StatusCode, Header: resp.Header, Body: body}, nil
}

// CheckSubscription is ASO's (internal/reconcilers/arm): an ID in another
// subscription than the credential's is refused, so a namespace's
// credential cannot be pointed elsewhere by an ARM ID owner.
func CheckSubscription(subscriptionID, id string) error {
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

// StatusOf is the HTTP status of an ARM error (0 when it is none).
func StatusOf(err error) int {
	var re *azcore.ResponseError
	if errors.As(err, &re) {
		return re.StatusCode
	}
	return 0
}

// IsNotFound is whether err is Resource Manager's 404.
func IsNotFound(err error) bool { return StatusOf(err) == http.StatusNotFound }

// retryableCodes are ARM error codes that a later attempt may get past, as
// ASO's error classification (internal/reconcilers/arm) treats them.
var retryableCodes = []string{"Conflict", "AnotherOperationInProgress", "OperationInProgress", "AuthorizationFailed", "ScopeLocked", "InProgress", "RetryableError"}

// Classify puts an ARM error on the Ready condition as ASO's reconciler
// would: a bad request (400) whose code is not one a later attempt may get
// past is an error that waits for a change of the spec; a missing resource
// (404), a refusal that may pass (409, 403, 412, a lock) and other client
// errors are warnings, retried; anything else is returned as it is.
func Classify(err error, what string) error {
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

// ConnectionObject lets ASO's ARM connection factory take a hand-written
// object. The factory's signature asks for an ARMMetaObject, and it reads
// only the object's metadata (its namespace and credential annotations);
// the ARM parts are given for completeness.
type ConnectionObject struct {
	genruntime.ARMOwnedMetaObject
	AzureNameValue string
	Type           string
	APIVersion     string
}

var _ genruntime.ARMMetaObject = ConnectionObject{}

func (o ConnectionObject) GetType() string { return o.Type }

func (ConnectionObject) GetResourceScope() genruntime.ResourceScope {
	return genruntime.ResourceScopeResourceGroup
}

func (o ConnectionObject) GetAPIVersion() string { return o.APIVersion }

func (ConnectionObject) GetSpec() genruntime.ConvertibleSpec { return nil }

func (ConnectionObject) GetStatus() genruntime.ConvertibleStatus { return nil }

func (ConnectionObject) NewEmptyStatus() genruntime.ConvertibleStatus { return nil }

func (ConnectionObject) SetStatus(genruntime.ConvertibleStatus) error {
	return eris.New("a hand-written kind has no ARM status conversion")
}

func (ConnectionObject) GetSupportedOperations() []genruntime.ResourceOperation {
	return []genruntime.ResourceOperation{genruntime.ResourceOperationGet, genruntime.ResourceOperationPut, genruntime.ResourceOperationDelete}
}

// IfMatch is the If-Match header for an ETag.
func IfMatch(etag string) http.Header { return http.Header{"If-Match": []string{etag}} }

func (o ConnectionObject) AzureName() string { return o.AzureNameValue }
