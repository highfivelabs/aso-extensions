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

	arm "github.com/highfivelabs/aso-extensions/apis/arm/customerinsights/v20170426/arm"
)

var _ extensions.ARMResourceModifier = &HubsConnectorExtension{}

// ModifyARMResource sends a connector's settings in the shape Azure takes. A
// setting is an object there (connectionKeyVaultUrl, with an organization's ID
// and URL), and a key of a Secret holds text: a key whose text is a JSON object
// is sent as that object, and any other as text.
func (extension *HubsConnectorExtension) ModifyARMResource(
	ctx context.Context,
	armClient *outoftree.GenericClient,
	armObj genruntime.ARMResource,
	obj genruntime.ARMMetaObject,
	kubeClient outoftree.KubeClient,
	resolver *outoftree.Resolver,
	log logr.Logger,
) (genruntime.ARMResource, error) {
	spec, ok := armObj.Spec().(*arm.HubsConnector_Spec)
	if !ok {
		return nil, eris.Errorf("cannot modify the payload %T, expected *arm.HubsConnector_Spec", armObj.Spec())
	}

	return genruntime.NewARMResource(&connectorSpec{HubsConnector_Spec: spec}, armObj.Status(), armObj.GetID()), nil
}

// connectorSpec is a connector whose settings are written as objects.
type connectorSpec struct {
	*arm.HubsConnector_Spec
}

func (spec *connectorSpec) MarshalJSON() ([]byte, error) {
	raw, err := json.Marshal(spec.HubsConnector_Spec)
	if err != nil || spec.Properties == nil || len(spec.Properties.ConnectorProperties) == 0 {
		return raw, err
	}

	var body map[string]any
	if err := json.Unmarshal(raw, &body); err != nil {
		return nil, err
	}

	settings := make(map[string]any, len(spec.Properties.ConnectorProperties))
	for name, text := range spec.Properties.ConnectorProperties {
		var object map[string]any
		if json.Unmarshal([]byte(text), &object) == nil && object != nil {
			settings[name] = object
		} else {
			settings[name] = text
		}
	}
	properties, ok := body["properties"].(map[string]any)
	if !ok {
		return nil, eris.New("the connector has no properties")
	}
	properties["connectorProperties"] = settings

	return json.Marshal(body)
}
