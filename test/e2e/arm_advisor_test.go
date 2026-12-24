// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package e2e

import (
	"context"
	"fmt"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/Azure/azure-service-operator/v2/pkg/genruntime"

	advisor "github.com/highfivelabs/aso-extensions/apis/arm/advisor/v20261001"
)

// A subscription's Advisor configuration is read from a list that also has the
// ones of its resource groups, all of one name (patch 0090): the object is the
// subscription's, and the resource group's stays as it is.
func TestAdvisorConfigurationOfASubscription(t *testing.T) {
	ctx := context.Background()
	ns := namespace(t, "advisor")
	strictCredential(t, ns, clientA)
	trustNamespace(ns)
	const configuration = "/providers/Microsoft.Advisor/configurations/default"
	subscription := "/subscriptions/" + subID
	group := subscription + "/resourceGroups/" + ns + "-rg"
	armFake.AddResource(group)
	armFake.AddResource(group + configuration)

	config := &advisor.Configuration{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "config"},
		Spec: advisor.Configuration_Spec{
			Owner:   &genruntime.ArbitraryOwnerReference{ARMID: subscription},
			Exclude: ptr(true),
		},
	}
	if err := k8s.Create(ctx, config); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "configuration Ready", ready(config))
	if config.Status.Id == nil || *config.Status.Id != subscription+configuration {
		t.Errorf("the status is of %v, want the subscription's", config.Status.Id)
	}
	expectResource(t, subscription+configuration, func(r map[string]any) error {
		if got := properties(r)["exclude"]; got != true {
			return fmt.Errorf("exclude %v, want true", got)
		}
		return nil
	})
	if r, _ := armFake.Resource(group + configuration); properties(r)["exclude"] != nil {
		t.Errorf("the resource group's configuration was changed: %v", r)
	}
}
