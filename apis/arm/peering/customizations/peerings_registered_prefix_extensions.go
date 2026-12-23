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

	v20250501 "github.com/highfivelabs/aso-extensions/apis/arm/peering/v20250501"
)

var _ genruntime.KubernetesSecretExporter = &PeeringsRegisteredPrefixExtension{}

// ExportKubernetesSecrets writes a registered prefix's Peering Service key, which the
// provider gives to its customer, to
// operatorSpec.secrets.peeringServicePrefixKey.
func (extension *PeeringsRegisteredPrefixExtension) ExportKubernetesSecrets(
	ctx context.Context,
	obj genruntime.MetaObject,
	additionalSecrets outoftree.Set[string],
	armClient *outoftree.GenericClient,
	log logr.Logger,
) (*genruntime.KubernetesSecretExportResult, error) {
	prefix, ok := obj.(*v20250501.PeeringsRegisteredPrefix)
	if !ok {
		return nil, eris.Errorf("cannot run on unknown resource type %T, expected *v20250501.PeeringsRegisteredPrefix", obj)
	}

	var dest *genruntime.SecretDestination
	if prefix.Spec.OperatorSpec != nil && prefix.Spec.OperatorSpec.Secrets != nil {
		dest = prefix.Spec.OperatorSpec.Secrets.PeeringServicePrefixKey
	}

	return exportKey(ctx, prefix, additionalSecrets, armClient, string(v20250501.APIVersion_Value), "peeringServicePrefixKey", dest)
}
