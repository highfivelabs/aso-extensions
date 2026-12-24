// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

// Kept in generator/_extensions and copied into apis/arm by
// hack/generate-arm.sh, which deletes apis/arm on every run.

package customizations

import (
	"context"
	"encoding/json"

	"github.com/go-logr/logr"
	"github.com/rotisserie/eris"

	"github.com/Azure/azure-service-operator/v2/pkg/genruntime"
	"github.com/Azure/azure-service-operator/v2/pkg/genruntime/extensions"
	"github.com/Azure/azure-service-operator/v2/pkg/outoftree"

	v20261001 "github.com/highfivelabs/aso-extensions/apis/arm/iotoperations/v20261001"
)

var (
	_ extensions.ARMResourceModifier = &InstancesRegistryEndpointExtension{}
	_ extensions.ARMResourceModifier = &InstancesDataflowEndpointExtension{}
)

// ModifyARMResource sends the settings of a registry endpoint's anonymous
// authentication (see withAnonymousSettings).
func (extension *InstancesRegistryEndpointExtension) ModifyARMResource(
	ctx context.Context,
	armClient *outoftree.GenericClient,
	armObj genruntime.ARMResource,
	obj genruntime.ARMMetaObject,
	kubeClient outoftree.KubeClient,
	resolver *outoftree.Resolver,
	log logr.Logger,
) (genruntime.ARMResource, error) {
	if _, ok := obj.(*v20261001.InstancesRegistryEndpoint); !ok {
		return nil, eris.Errorf("cannot run on unknown resource type %T, expected *v20261001.InstancesRegistryEndpoint", obj)
	}
	spec := withAnonymousSettings{ARMResourceSpec: armObj.Spec(), path: []string{"properties", "authentication"}}
	return genruntime.NewARMResource(spec, armObj.Status(), armObj.GetID()), nil
}

// ModifyARMResource sends the settings of an OpenTelemetry endpoint's
// anonymous authentication (see withAnonymousSettings).
func (extension *InstancesDataflowEndpointExtension) ModifyARMResource(
	ctx context.Context,
	armClient *outoftree.GenericClient,
	armObj genruntime.ARMResource,
	obj genruntime.ARMMetaObject,
	kubeClient outoftree.KubeClient,
	resolver *outoftree.Resolver,
	log logr.Logger,
) (genruntime.ARMResource, error) {
	if _, ok := obj.(*v20261001.InstancesDataflowEndpoint); !ok {
		return nil, eris.Errorf("cannot run on unknown resource type %T, expected *v20261001.InstancesDataflowEndpoint", obj)
	}
	spec := withAnonymousSettings{
		ARMResourceSpec: armObj.Spec(),
		path:            []string{"properties", "openTelemetrySettings", "authentication"},
	}
	return genruntime.NewARMResource(spec, armObj.Status(), armObj.GetID()), nil
}

// withAnonymousSettings is an ARM spec whose authentication, at path, is sent
// with "anonymousSettings": {} when its method is Anonymous. The API requires
// the field and gives it no properties, so the generator leaves it out of the
// kind and a user has no way to set it.
type withAnonymousSettings struct {
	genruntime.ARMResourceSpec
	path []string
}

func (s withAnonymousSettings) MarshalJSON() ([]byte, error) {
	raw, err := json.Marshal(s.ARMResourceSpec)
	if err != nil {
		return nil, err
	}
	return addAnonymousSettings(raw, s.path)
}

// addAnonymousSettings adds the settings to the object at path in raw, and
// returns raw as it is where there is none or its method is another.
func addAnonymousSettings(raw json.RawMessage, path []string) (json.RawMessage, error) {
	object := map[string]json.RawMessage{}
	if err := json.Unmarshal(raw, &object); err != nil {
		return nil, err
	}
	if len(path) > 0 {
		child, ok := object[path[0]]
		if !ok || string(child) == "null" {
			return raw, nil
		}
		changed, err := addAnonymousSettings(child, path[1:])
		if err != nil {
			return nil, err
		}
		object[path[0]] = changed
		return json.Marshal(object)
	}
	if string(object["method"]) != `"Anonymous"` {
		return raw, nil
	}
	if _, ok := object["anonymousSettings"]; !ok {
		object["anonymousSettings"] = json.RawMessage(`{}`)
	}
	return json.Marshal(object)
}
