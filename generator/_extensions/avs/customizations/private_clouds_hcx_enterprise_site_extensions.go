// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

// Kept in generator/_extensions and copied into apis/arm by
// hack/generate-arm.sh, which deletes apis/arm on every run.

package customizations

import (
	"context"

	"github.com/go-logr/logr"
	"github.com/rotisserie/eris"

	"github.com/Azure/azure-service-operator/v2/pkg/genruntime"
	"github.com/Azure/azure-service-operator/v2/pkg/outoftree"

	v20260301 "github.com/highfivelabs/aso-extensions/apis/arm/avs/v20260301"
)

var _ genruntime.KubernetesSecretExporter = &PrivateCloudsHcxEnterpriseSiteExtension{}

// ExportKubernetesSecrets writes the key the HCX appliance on premises is activated
// with, to operatorSpec.secrets.activationKey.
func (extension *PrivateCloudsHcxEnterpriseSiteExtension) ExportKubernetesSecrets(
	ctx context.Context,
	obj genruntime.MetaObject,
	additionalSecrets outoftree.Set[string],
	armClient *outoftree.GenericClient,
	log logr.Logger,
) (*genruntime.KubernetesSecretExportResult, error) {
	site, ok := obj.(*v20260301.PrivateCloudsHcxEnterpriseSite)
	if !ok {
		return nil, eris.Errorf("cannot run on unknown resource type %T, expected *v20260301.PrivateCloudsHcxEnterpriseSite", obj)
	}

	var dest *genruntime.SecretDestination
	if site.Spec.OperatorSpec != nil && site.Spec.OperatorSpec.Secrets != nil {
		dest = site.Spec.OperatorSpec.Secrets.ActivationKey
	}

	return exportKey(ctx, site, additionalSecrets, armClient, string(v20260301.APIVersion_Value), "activationKey", dest)
}
