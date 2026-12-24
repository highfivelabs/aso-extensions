// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

// Kept in generator/_extensions and copied into apis/arm by
// hack/generate-arm.sh, which deletes apis/arm on every run.

package customizations

import (
	"net/http"

	"github.com/rotisserie/eris"

	"github.com/Azure/azure-service-operator/v2/pkg/genruntime"
	"github.com/Azure/azure-service-operator/v2/pkg/genruntime/extensions"

	v20260601 "github.com/highfivelabs/aso-extensions/apis/arm/newrelic/v20260601"
)

var _ extensions.RequestParameters = &MonitorExtension{}

// RequestParameters names the monitor's user, whom Azure requires to delete
// it: the one of userInfo, who made it.
func (extension *MonitorExtension) RequestParameters(obj genruntime.ARMMetaObject, method string) (map[string]string, map[string]string, error) {
	monitor, ok := obj.(*v20260601.Monitor)
	if !ok {
		return nil, nil, eris.Errorf("cannot run on unknown resource type %T, expected *v20260601.Monitor", obj)
	}
	if method != http.MethodDelete {
		return nil, nil, nil
	}
	if monitor.Spec.UserInfo == nil || monitor.Spec.UserInfo.EmailAddress == nil {
		return nil, nil, eris.New("Azure deletes a New Relic monitor only with its user's email address: set spec.userInfo.emailAddress")
	}
	return map[string]string{"userEmail": *monitor.Spec.UserInfo.EmailAddress}, nil, nil
}
