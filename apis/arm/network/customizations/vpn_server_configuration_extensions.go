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
	"github.com/Azure/azure-service-operator/v2/pkg/genruntime/extensions"
	"github.com/Azure/azure-service-operator/v2/pkg/outoftree"

	v20260301 "github.com/highfivelabs/aso-extensions/apis/arm/network/v20260301"
)

var _ extensions.ARMResourceModifier = &VpnServerConfigurationExtension{}

// ModifyARMResource keeps a VPN server configuration's policy groups
// (configurationPolicyGroups), which are their own kind, on its PUT, as a
// circuit keeps its peerings. A configuration that lists groups in its spec
// is sent as it is: that list is the whole of them.
// Emptying the list therefore removes no group: one is removed by deleting
// the object that declares it.
func (extension *VpnServerConfigurationExtension) ModifyARMResource(
	ctx context.Context,
	armClient *outoftree.GenericClient,
	armObj genruntime.ARMResource,
	obj genruntime.ARMMetaObject,
	kubeClient outoftree.KubeClient,
	resolver *outoftree.Resolver,
	log logr.Logger,
) (genruntime.ARMResource, error) {
	config, ok := obj.(*v20260301.VpnServerConfiguration)
	if !ok {
		return nil, eris.Errorf("cannot run on unknown resource type %T", obj)
	}
	if len(config.Spec.ConfigurationPolicyGroups) > 0 {
		return armObj, nil
	}

	return keepChildCollections(ctx, armClient, armObj, obj, kubeClient, log,
		childCollection{jsonName: "configurationPolicyGroups", fieldName: "ConfigurationPolicyGroups"},
	)
}
