// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package e2e

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/Azure/azure-service-operator/v2/pkg/genruntime"

	avs "github.com/highfivelabs/aso-extensions/apis/arm/avs/v20260301"
)

// A VMware private cloud whose vCenter password comes from a Secret, an
// ExpressRoute authorization on it whose key, made by Azure, goes to a Secret
// and is nowhere in the object, and a DNS service in the workload network the
// private cloud comes with (owned by the private cloud).
func TestVMwareSolution(t *testing.T) {
	ctx := context.Background()
	ns := namespace(t, "vmware")
	strictCredential(t, ns, clientA)
	trustNamespace(ns)
	rgID := "/subscriptions/" + subID + "/resourceGroups/" + ns + "-rg"
	armFake.AddResource(rgID)
	resourceGroup(t, ns, "rg", ns+"-rg")
	secret(t, ns, "vcenter", map[string]string{"password": "not-a-real-password"})

	cloud := &avs.PrivateCloud{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "cloud"},
		Spec: avs.PrivateCloud_Spec{
			Owner: &genruntime.KnownResourceReference{Name: "rg"}, Location: ptr("westus"),
			Sku: &avs.Sku{Name: ptr("av36")},
			Properties: &avs.PrivateCloudProperties{
				NetworkBlock: ptr("192.168.48.0/22"), ManagementCluster: &avs.ManagementCluster{ClusterSize: ptr(3)},
				VcenterPassword: &genruntime.SecretReference{Name: "vcenter", Key: "password"},
			},
		},
	}
	onCloud := &genruntime.KnownResourceReference{Name: "cloud"}
	auth := &avs.PrivateCloudsAuthorization{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "on-prem"},
		Spec: avs.PrivateCloudsAuthorization_Spec{
			Owner: onCloud,
			OperatorSpec: &avs.PrivateCloudsAuthorizationOperatorSpec{Secrets: &avs.PrivateCloudsAuthorizationOperatorSecrets{
				ExpressRouteAuthorizationKey: &genruntime.SecretDestination{Name: "on-prem-key", Key: "key"},
			}},
		},
	}
	dns := &avs.PrivateCloudsWorkloadNetworksDnsService{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "dns"},
		Spec: avs.PrivateCloudsWorkloadNetworksDnsService_Spec{
			Owner:      onCloud,
			Properties: &avs.WorkloadNetworkDnsServiceProperties{DisplayName: ptr("dns"), DnsServiceIp: ptr("192.168.50.10")},
		},
	}
	for _, o := range []conditioned{cloud, auth, dns} {
		if err := k8s.Create(ctx, o); err != nil {
			t.Fatal(err)
		}
		eventually(t, timeout, o.GetName()+" Ready", ready(o))
	}
	id := rgID + "/providers/Microsoft.AVS/privateClouds/cloud"
	expectResource(t, id, func(r map[string]any) error {
		if properties(r)["vcenterPassword"] != "not-a-real-password" {
			return fmt.Errorf("private cloud: %v", r)
		}
		return nil
	})
	expectResource(t, id+"/workloadNetworks/default/dnsServices/dns", func(r map[string]any) error {
		if properties(r)["dnsServiceIp"] != "192.168.50.10" {
			return fmt.Errorf("DNS service: %v", r)
		}
		return nil
	})
	var key string
	expectResource(t, id+"/authorizations/on-prem", func(r map[string]any) error {
		if key, _ = properties(r)["expressRouteAuthorizationKey"].(string); key == "" {
			return fmt.Errorf("authorization: %v", r)
		}
		return nil
	})
	eventually(t, timeout, "the authorization key in its Secret", func() error {
		if got := secretValue(ns, "on-prem-key", "key"); got != key {
			return fmt.Errorf("Secret on-prem-key %q, Azure made %q", got, key)
		}
		return nil
	})
	for _, o := range []conditioned{cloud, auth} {
		if err := k8s.Get(ctx, client.ObjectKeyFromObject(o), o); err != nil {
			t.Fatal(err)
		}
		if raw, err := json.Marshal(o); err != nil || strings.Contains(string(raw), "not-a-real-password") || strings.Contains(string(raw), key) {
			t.Fatalf("a credential is in %s (%v): %s", o.GetName(), err, raw)
		}
	}

	for _, o := range []conditioned{dns, auth, cloud} {
		if err := k8s.Delete(ctx, o); err != nil {
			t.Fatal(err)
		}
		eventually(t, timeout, o.GetName()+" gone", gone(o))
	}
	if armFake.HasResource(id) {
		t.Fatalf("%s is still in Resource Manager", id)
	}
}
