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

	v20261001 "github.com/highfivelabs/aso-extensions/apis/arm/advisor/v20261001"
)

var _ extensions.Deleter = &ConfigurationExtension{}

// Delete leaves the configuration as it is: Azure has no DELETE for one, and
// every subscription and resource group has it.
func (extension *ConfigurationExtension) Delete(
	ctx context.Context, log logr.Logger, resolver *outoftree.Resolver, armClient *outoftree.GenericClient,
	obj genruntime.ARMMetaObject, next extensions.DeleteFunc,
) (extensions.DeleteResult, error) {
	if _, ok := obj.(*v20261001.Configuration); !ok {
		return extensions.DeleteResult{}, eris.Errorf("cannot run on unknown resource type %T, expected *v20261001.Configuration", obj)
	}
	id, _ := genruntime.GetResourceID(obj)
	log.V(1).Info("Leaving the Advisor configuration in Azure, which has no DELETE for it", "id", id)
	return extensions.DeleteCompleted(), nil
}
