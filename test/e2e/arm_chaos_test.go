// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package e2e

import (
	"context"
	"fmt"
	"testing"

	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/Azure/azure-service-operator/v2/pkg/genruntime"

	chaos "github.com/highfivelabs/aso-extensions/apis/arm/chaos/v20250101"
)

// Chaos Studio targets on a virtual machine: a service-direct one, whose
// properties are empty and are sent all the same (target_extensions.go), and
// an agent one, whose properties are sent as given.
func TestChaosTargets(t *testing.T) {
	ctx := context.Background()
	ns := namespace(t, "chaos")
	strictCredential(t, ns, clientA)
	trustNamespace(ns)
	vmID := "/subscriptions/" + subID + "/resourceGroups/" + ns + "-rg/providers/Microsoft.Compute/virtualMachines/vm"
	armFake.AddResource(vmID)
	owner := &genruntime.ArbitraryOwnerReference{ARMID: vmID}

	direct := &chaos.Target{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "direct"},
		Spec:       chaos.Target_Spec{Owner: owner, AzureName: "Microsoft-VirtualMachine", Properties: map[string]apiextensionsv1.JSON{}},
	}
	agent := &chaos.Target{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "agent"},
		Spec: chaos.Target_Spec{Owner: owner, AzureName: "Microsoft-Agent", Properties: map[string]apiextensionsv1.JSON{
			"identities": {Raw: []byte(`[{"type":"AzureManagedIdentity","clientId":"client"}]`)},
		}},
	}
	for name, target := range map[string]*chaos.Target{"Microsoft-VirtualMachine": direct, "Microsoft-Agent": agent} {
		if err := k8s.Create(ctx, target); err != nil {
			t.Fatal(err)
		}
		eventually(t, timeout, name+" Ready", ready(target))
		id := vmID + "/providers/Microsoft.Chaos/targets/" + name
		expectResource(t, id, func(r map[string]any) error {
			if identities, _ := properties(r)["identities"].([]any); (len(identities) == 1) != (target == agent) {
				return fmt.Errorf("target: %v", r)
			}
			return nil
		})
		if err := k8s.Delete(ctx, target); err != nil {
			t.Fatal(err)
		}
		eventually(t, timeout, name+" gone", gone(target))
		if armFake.HasResource(id) {
			t.Fatalf("%s is still in Resource Manager", id)
		}
	}
}
