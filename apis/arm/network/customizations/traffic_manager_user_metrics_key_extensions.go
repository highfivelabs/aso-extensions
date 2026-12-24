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

	v20260901 "github.com/highfivelabs/aso-extensions/apis/arm/network/v20260901"
)

var _ genruntime.KubernetesSecretExporter = &TrafficManagerUserMetricsKeyExtension{}

// ExportKubernetesSecrets writes the key a web page sends with its measurements, to
// operatorSpec.secrets.key.
func (extension *TrafficManagerUserMetricsKeyExtension) ExportKubernetesSecrets(
	ctx context.Context,
	obj genruntime.MetaObject,
	additionalSecrets outoftree.Set[string],
	armClient *outoftree.GenericClient,
	log logr.Logger,
) (*genruntime.KubernetesSecretExportResult, error) {
	userMetricsKey, ok := obj.(*v20260901.TrafficManagerUserMetricsKey)
	if !ok {
		return nil, eris.Errorf("cannot run on unknown resource type %T, expected *v20260901.TrafficManagerUserMetricsKey", obj)
	}

	var dest *genruntime.SecretDestination
	if userMetricsKey.Spec.OperatorSpec != nil && userMetricsKey.Spec.OperatorSpec.Secrets != nil {
		dest = userMetricsKey.Spec.OperatorSpec.Secrets.Key
	}

	return exportKey(ctx, userMetricsKey, additionalSecrets, armClient, string(v20260901.APIVersion_Value), "key", dest)
}
