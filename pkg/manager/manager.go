/*
Copyright (c) Microsoft Corporation.
Licensed under the MIT license.
*/

// Modified by High Five Labs: Setup follows Azure Service Operator's
// v2/cmd/controller/app/setup.go (initializeClients, initializeWatchers) for
// our kinds only: the same global credential, the same credential provider
// (per-resource credential-from, the namespace's aso-credential, global;
// strict or relaxed workload identity), the same generic reconciler and
// controller options. There is no CRD management and no webhook. The ARM
// kinds ASO's generator wrote are reconciled by ASO's own generic ARM
// reconciler, over the same connection factory.

// Package manager wires our kinds into a controller-runtime manager the way
// ASO's own manager wires its kinds.
package manager

import (
	"context"
	"fmt"
	"net/http"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/benbjohnson/clock"
	"github.com/go-logr/logr"
	"github.com/rotisserie/eris"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	ctrl "sigs.k8s.io/controller-runtime"

	"sigs.k8s.io/controller-runtime/pkg/cache"
	"sigs.k8s.io/controller-runtime/pkg/manager"

	"github.com/Azure/azure-service-operator/v2/pkg/genruntime/conditions"
	"github.com/Azure/azure-service-operator/v2/pkg/outoftree"

	"github.com/highfivelabs/aso-extensions/pkg/controllers"
	"github.com/highfivelabs/aso-extensions/pkg/slot"
)

// Options are what tests and test builds change; production uses the zero value.
type Options struct {
	// TokenProvider makes the credentials for aso-credential secrets; nil
	// is ASO's default (azidentity).
	TokenProvider outoftree.TokenCredentialProvider
	// GlobalCredential replaces the one read from the AZURE_* settings.
	GlobalCredential *outoftree.Credential
	// DisableGlobalCredential requires a per-resource or namespace credential
	// even when the process has a global credential configured.
	DisableGlobalCredential bool
	// KeyVaultClientOptions are passed to the Key Vault data plane client.
	KeyVaultClientOptions azcore.ClientOptions
	// ARMHTTPClient is what every Resource Manager request goes through,
	// for the generated kinds and for locks; nil is the default transport.
	ARMHTTPClient *http.Client
	// GraphEndpoint is Microsoft Graph's address, for the Entra kinds
	// (empty: https://graph.microsoft.com; a national cloud has its own).
	GraphEndpoint string
	// GraphHTTPClient is what every Microsoft Graph request goes through;
	// nil is the default transport.
	GraphHTTPClient *http.Client
	// EnableAzureCLI allows the Azure CLI credential in the global chain,
	// as ASO's --enable-azure-cli-authentication.
	EnableAzureCLI bool
	// Slot turns the slot guard on (pkg/slot): every write to a resource
	// that can carry tags is checked against, and claims it with, the
	// hfl-dev-slot tag. Empty: no guard, as before.
	Slot string
}

// Setup registers our kinds on mgr.
func Setup(ctx context.Context, mgr ctrl.Manager, cfg outoftree.ConfigValues, opts Options) (*controllers.Reconcilers, error) {
	log := ctrl.Log.WithName("controllers")

	kubeClient := outoftree.NewKubeClient(mgr.GetClient())
	clk := clock.New()
	credentialProvider, err := newCredentialProvider(ctx, log, kubeClient, clk, cfg, opts)
	if err != nil {
		return nil, err
	}
	positiveConditions := conditions.NewPositiveConditionBuilder(clk)

	expressionEvaluator, err := outoftree.NewExpressionEvaluator(log)
	if err != nil {
		return nil, eris.Wrap(err, "error creating expression evaluator")
	}
	if err := mgr.Add(manager.RunnableFunc(func(ctx context.Context) error {
		expressionEvaluator.Start()
		<-ctx.Done()
		expressionEvaluator.Stop()
		return nil
	})); err != nil {
		return nil, eris.Wrap(err, "error starting the expression evaluator")
	}
	// The slot guard sits under every Resource Manager and Key Vault
	// request; with no slot it is nil and changes nothing.
	guard := slot.New(opts.Slot)
	armHTTPClient := opts.ARMHTTPClient
	if guard != nil {
		guarded := http.Client{}
		if armHTTPClient != nil {
			guarded = *armHTTPClient
		}
		guarded.Transport = guard.RoundTripper(guarded.Transport)
		armHTTPClient = &guarded
		opts.KeyVaultClientOptions.Transport = guard.Transporter(opts.KeyVaultClientOptions.Transport)
		log.V(0).Info("slot guard on", "slot", opts.Slot, "tag", slot.Tag)
	}
	arm := controllers.ARM{
		ConnectionFactory:   outoftree.NewARMConnectionFactory(credentialProvider, cfg.Cloud(), armHTTPClient),
		ExpressionEvaluator: expressionEvaluator,
	}

	resolver := outoftree.NewResolver(kubeClient)
	types, reconcilers, err := controllers.StorageTypes(mgr.GetScheme(), kubeClient, resolver, positiveConditions, credentialProvider, arm, cfg)
	if err != nil {
		return nil, eris.Wrap(err, "failed to make the storage types")
	}
	reconcilers.VaultSecret.ClientOptions = opts.KeyVaultClientOptions
	reconcilers.VaultCertificate.ClientOptions = opts.KeyVaultClientOptions
	if armHTTPClient != nil {
		reconcilers.SiteConfig.ClientOptions = azcore.ClientOptions{Transport: armHTTPClient}
	}
	for _, t := range types {
		t.Reconciler = guard.Reconciler(t.Reconciler)
	}
	reconcilers.DirectoryRoleAssignment.Clients.Endpoint = opts.GraphEndpoint
	reconcilers.DirectoryRoleAssignment.Clients.HTTPClient = opts.GraphHTTPClient
	if err := resolver.IndexStorageTypes(mgr.GetScheme(), append(controllers.OwnerTypes(), types...)); err != nil {
		return nil, eris.Wrap(err, "failed to index storage types")
	}

	// The owners are read from the cache, which (as in ASO) fails on a type
	// without an informer; ASO's informers are its controllers', ours are these.
	// An owner kind whose CRD ASO's install left out (its crdPattern) is
	// skipped: nothing can name it as an owner until it is installed and the
	// manager restarted, and an object that does is refused on its Ready
	// condition rather than the whole manager failing to start.
	for _, owner := range controllers.OwnerTypes() {
		if _, err := mgr.GetCache().GetInformer(ctx, owner.Obj, cache.BlockUntilSynced(false)); err != nil {
			if apimeta.IsNoMatchError(err) {
				log.V(0).Info("owner kind not installed; not watched", "type", fmt.Sprintf("%T", owner.Obj))
				continue
			}
			return nil, eris.Wrapf(err, "failed to start informer for %T", owner.Obj)
		}
	}

	logConfig(log, cfg)
	if err := outoftree.RegisterAll(mgr, mgr.GetFieldIndexer(), kubeClient, positiveConditions, types, outoftree.ControllerOptions(cfg)); err != nil {
		return nil, eris.Wrap(err, "failed to register gvks")
	}
	return reconcilers, nil
}

func newCredentialProvider(
	ctx context.Context,
	log logr.Logger,
	kubeClient outoftree.KubeClient,
	clk clock.Clock,
	cfg outoftree.ConfigValues,
	opts Options,
) (outoftree.CredentialProvider, error) {
	global := opts.GlobalCredential
	if opts.DisableGlobalCredential {
		global = nil
	} else if global == nil {
		var err error
		global, err = outoftree.DefaultAzureCredential(ctx, cfg, log, opts.EnableAzureCLI)
		if err != nil {
			return nil, eris.Wrap(err, "error while fetching default global credential")
		}
	}

	return outoftree.NewCredentialProvider(
		global,
		kubeClient,
		&outoftree.CredentialProviderOptions{
			TokenProvider:               opts.TokenProvider,
			ServiceAccountTokenProvider: outoftree.NewServiceAccountTokenProvider(kubeClient, clk),
			WorkloadIdentityAuthMode:    cfg.WorkloadIdentityAuthMode,
			Cloud:                       ptr(cfg.Cloud()),
			AllowMultiEnvManagement:     cfg.AllowMultiEnvManagement,
			FederatedTokenFilePath:      cfg.FederatedTokenFilePath,
		},
	), nil
}

func logConfig(log logr.Logger, cfg outoftree.ConfigValues) {
	log.V(0).Info("Configuration details", "config", cfg.String())
}

func ptr[T any](v T) *T { return &v }
