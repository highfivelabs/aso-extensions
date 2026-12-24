// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package e2e

import (
	"context"
	"fmt"
	"reflect"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/Azure/azure-service-operator/v2/pkg/genruntime"

	springboot "github.com/highfivelabs/aso-extensions/apis/arm/offazurespringboot/v20240401preview"
)

// A Spring Boot app's environments and JVM options may be plain, from Secrets
// or both: Azure gets the plain ones and then the Secrets' (patch 0095).
func TestSpringBootAppListsFromSecrets(t *testing.T) {
	ctx := context.Background()
	ns := namespace(t, "spring-boot")
	strictCredential(t, ns, clientA)
	trustNamespace(ns)
	site := "/subscriptions/" + subID + "/resourceGroups/" + ns + "-rg/providers/Microsoft.OffAzureSpringBoot/springbootsites/site"
	armFake.AddResource("/subscriptions/" + subID + "/resourceGroups/" + ns + "-rg")
	resourceGroup(t, ns, "rg", ns+"-rg")

	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "orders"},
		StringData: map[string]string{"env": "DB_PASSWORD=example", "jvm": "-Dkey=example"},
	}
	parent := &springboot.SpringBootSite{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "site"},
		Spec:       springboot.SpringBootSite_Spec{Owner: &genruntime.KnownResourceReference{Name: "rg"}, Location: ptr("westeurope")},
	}
	app := &springboot.SpringBootSitesApp{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "orders"},
		Spec: springboot.SpringBootSitesApp_Spec{
			Owner: &genruntime.KnownResourceReference{Name: "site"},
			Properties: &springboot.SpringbootappsProperties{
				Environments:           []string{"REGION=west"},
				EnvironmentsFromSecret: []genruntime.SecretReference{{Name: "orders", Key: "env"}},
				JvmOptionsFromSecret:   []genruntime.SecretReference{{Name: "orders", Key: "jvm"}},
			},
		},
	}
	if err := k8s.Create(ctx, secret); err != nil {
		t.Fatal(err)
	}
	for _, o := range []conditioned{parent, app} {
		if err := k8s.Create(ctx, o); err != nil {
			t.Fatal(err)
		}
		eventually(t, timeout, o.GetName()+" Ready", ready(o))
	}
	expectResource(t, site+"/springbootapps/orders", func(r map[string]any) error {
		want := map[string][]any{"environments": {"REGION=west", "DB_PASSWORD=example"}, "jvmOptions": {"-Dkey=example"}}
		for name, list := range want {
			if got, _ := properties(r)[name].([]any); !reflect.DeepEqual(got, list) {
				return fmt.Errorf("%s: %v, want %v", name, got, list)
			}
		}
		return nil
	})
}
