// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

// Kept in generator/_extensions and copied into apis/arm by
// hack/generate-arm.sh, which deletes apis/arm on every run.

package customizations

import (
	"context"
	"net/http"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/go-logr/logr"
	"github.com/rotisserie/eris"

	"github.com/Azure/azure-service-operator/v2/pkg/genruntime"
	"github.com/Azure/azure-service-operator/v2/pkg/genruntime/extensions"
	"github.com/Azure/azure-service-operator/v2/pkg/outoftree"

	v20250101 "github.com/highfivelabs/aso-extensions/apis/arm/sql/v20250101"
)

var _ extensions.Deleter = &ServersDatabasesDataMaskingPolicyRuleExtension{}

// Delete deletes a data masking rule. Azure has no DELETE for one: its
// specification has a rule deleted with a PUT that names its column and
// function and sets ruleState to Disabled. What the PUT names is read from
// Azure, so a rule is deleted as it is there.
func (extension *ServersDatabasesDataMaskingPolicyRuleExtension) Delete(
	ctx context.Context, log logr.Logger, resolver *outoftree.Resolver, armClient *outoftree.GenericClient,
	obj genruntime.ARMMetaObject, next extensions.DeleteFunc,
) (extensions.DeleteResult, error) {
	rule, ok := obj.(*v20250101.ServersDatabasesDataMaskingPolicyRule)
	if !ok {
		return extensions.DeleteResult{}, eris.Errorf("cannot run on unknown resource type %T, expected *v20250101.ServersDatabasesDataMaskingPolicyRule", obj)
	}

	id, hasID := genruntime.GetResourceID(rule)
	if !hasID {
		return extensions.DeleteCompleted(), nil
	}

	var body struct {
		Properties struct {
			SchemaName      string `json:"schemaName"`
			TableName       string `json:"tableName"`
			ColumnName      string `json:"columnName"`
			MaskingFunction string `json:"maskingFunction"`
			RuleState       string `json:"ruleState"`
		} `json:"properties"`
	}
	apiVersion := rule.GetAPIVersion()
	if _, err := armClient.GetFromListByID(ctx, id, apiVersion, &body); err != nil {
		var responseError *azcore.ResponseError
		if eris.As(err, &responseError) && responseError.StatusCode == http.StatusNotFound {
			return extensions.DeleteCompleted(), nil
		}
		return extensions.DeleteResult{}, eris.Wrapf(err, "reading the masking rule %s to delete it", id)
	}

	body.Properties.RuleState = "Disabled"
	log.V(1).Info("Deleting the masking rule by disabling it", "id", id)
	if _, err := armClient.BeginCreateOrUpdateByID(ctx, id, apiVersion, body); err != nil {
		return extensions.DeleteResult{}, eris.Wrapf(err, "disabling the masking rule %s to delete it", id)
	}

	return extensions.DeleteCompleted(), nil
}
