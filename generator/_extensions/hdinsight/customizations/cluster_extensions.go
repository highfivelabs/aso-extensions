// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

// Kept in generator/_extensions and copied into apis/arm by
// hack/generate-arm.sh, which deletes apis/arm on every run.

package customizations

import (
	"bytes"
	"context"
	"encoding/json"
	"sort"

	"github.com/go-logr/logr"
	"github.com/rotisserie/eris"

	"github.com/Azure/azure-service-operator/v2/pkg/genruntime"
	"github.com/Azure/azure-service-operator/v2/pkg/genruntime/conditions"
	"github.com/Azure/azure-service-operator/v2/pkg/genruntime/extensions"
	"github.com/Azure/azure-service-operator/v2/pkg/genruntime/retry"
	"github.com/Azure/azure-service-operator/v2/pkg/outoftree"

	"github.com/highfivelabs/aso-extensions/apis/arm/hdinsight/v20210601/arm"
)

var (
	_ extensions.CreatedOnce         = &ClusterExtension{}
	_ extensions.ARMResourceModifier = &ClusterExtension{}
)

// CreatedOnce is true: Azure's spec has a PUT that creates a cluster, and
// none that changes one (docs/plan.md f165).
func (extension *ClusterExtension) CreatedOnce() bool { return true }

// ModifyARMResource sends each section of the cluster's configurations as an
// object. A section comes from a key of a Secret, whose value is text.
func (extension *ClusterExtension) ModifyARMResource(
	_ context.Context,
	_ *outoftree.GenericClient,
	armObj genruntime.ARMResource,
	_ genruntime.ARMMetaObject,
	_ outoftree.KubeClient,
	_ *outoftree.Resolver,
	_ logr.Logger,
) (genruntime.ARMResource, error) {
	spec, ok := armObj.Spec().(*arm.Cluster_Spec)
	if !ok {
		return nil, eris.Errorf("cannot run on unknown ARM spec type %T", armObj.Spec())
	}
	if spec.Properties == nil || spec.Properties.ClusterDefinition == nil {
		return armObj, nil
	}
	sections, err := configurationSections(spec.Properties.ClusterDefinition.Configurations)
	if err != nil {
		return nil, err
	}
	if sections == nil {
		return armObj, nil
	}
	return genruntime.NewARMResource(withConfigurations{spec, sections}, armObj.Status(), armObj.GetID()), nil
}

// configurationSections reads each section's text as a JSON object. An error
// names the section and never holds its text, which may be a password.
func configurationSections(configurations map[string]string) (map[string]json.RawMessage, error) {
	if configurations == nil {
		return nil, nil
	}
	names := make([]string, 0, len(configurations))
	for name := range configurations {
		names = append(names, name)
	}
	sort.Strings(names)
	sections := make(map[string]json.RawMessage, len(names))
	for _, name := range names {
		text := bytes.TrimSpace([]byte(configurations[name]))
		if !json.Valid(text) || text[0] != '{' {
			return nil, conditions.NewReadyConditionImpactingError(
				eris.Errorf("configurations: the Secret's key %q is not a JSON object", name),
				conditions.ConditionSeverityWarning,
				conditions.MakeReason("InvalidConfigurations", retry.Slow))
		}
		sections[name] = json.RawMessage(text)
	}
	return sections, nil
}

// withConfigurations is a cluster's ARM spec sent with its configurations'
// sections as objects.
type withConfigurations struct {
	*arm.Cluster_Spec
	sections map[string]json.RawMessage
}

func (s withConfigurations) MarshalJSON() ([]byte, error) {
	raw, err := json.Marshal(s.Cluster_Spec)
	if err != nil {
		return nil, err
	}
	var body, properties, definition map[string]json.RawMessage
	if err := json.Unmarshal(raw, &body); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(body["properties"], &properties); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(properties["clusterDefinition"], &definition); err != nil {
		return nil, err
	}
	for _, step := range []struct {
		in    map[string]json.RawMessage
		key   string
		value any
	}{{definition, "configurations", s.sections}, {properties, "clusterDefinition", definition}, {body, "properties", properties}} {
		if step.in[step.key], err = json.Marshal(step.value); err != nil {
			return nil, err
		}
	}
	return json.Marshal(body)
}
