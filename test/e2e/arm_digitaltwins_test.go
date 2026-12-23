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

	digitaltwins "github.com/highfivelabs/aso-extensions/apis/arm/digitaltwins/v20230131"
)

// A Digital Twins instance with an endpoint to an event hub by connection
// string: the string comes from a Secret, goes to Azure and is nowhere in the
// object, though the fake returns it.
func TestDigitalTwinsEndpointKeys(t *testing.T) {
	ctx := context.Background()
	ns := namespace(t, "twins")
	strictCredential(t, ns, clientA)
	trustNamespace(ns)
	rgID := "/subscriptions/" + subID + "/resourceGroups/" + ns + "-rg"
	armFake.AddResource(rgID)
	resourceGroup(t, ns, "rg", ns+"-rg")
	const connection = "Endpoint=sb://events.servicebus.windows.net/;SharedAccessKey=not-a-real-key;EntityPath=twins"
	secret(t, ns, "events", map[string]string{"connection": connection})

	instance := &digitaltwins.DigitalTwinsInstance{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "twins"},
		Spec:       digitaltwins.DigitalTwinsInstance_Spec{Owner: &genruntime.KnownResourceReference{Name: "rg"}, Location: ptr("westus2")},
	}
	endpoint := &digitaltwins.DigitalTwinsInstancesEndpoint{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "events"},
		Spec: digitaltwins.DigitalTwinsInstancesEndpoint_Spec{
			Owner: &genruntime.KnownResourceReference{Name: "twins"},
			Properties: &digitaltwins.DigitalTwinsEndpointResourceProperties{EventHub: &digitaltwins.EventHub{
				EndpointType: ptr(digitaltwins.EventHub_EndpointType_EventHub), AuthenticationType: ptr(digitaltwins.EventHub_AuthenticationType_KeyBased),
				ConnectionStringPrimaryKey: &genruntime.SecretReference{Name: "events", Key: "connection"},
			}},
		},
	}
	id := rgID + "/providers/Microsoft.DigitalTwins/digitalTwinsInstances/twins"
	for _, o := range []conditioned{instance, endpoint} {
		if err := k8s.Create(ctx, o); err != nil {
			t.Fatal(err)
		}
		eventually(t, timeout, o.GetName()+" Ready", ready(o))
	}
	expectResource(t, id+"/endpoints/events", func(r map[string]any) error {
		if p := properties(r); p["connectionStringPrimaryKey"] != connection || p["endpointType"] != "EventHub" {
			return fmt.Errorf("endpoint: %v", r)
		}
		return nil
	})
	if err := k8s.Get(ctx, client.ObjectKeyFromObject(endpoint), endpoint); err != nil {
		t.Fatal(err)
	}
	if raw, err := json.Marshal(endpoint); err != nil || strings.Contains(string(raw), "not-a-real-key") {
		t.Fatalf("the connection string is in the object (%v): %s", err, raw)
	}

	for _, o := range []conditioned{endpoint, instance} {
		if err := k8s.Delete(ctx, o); err != nil {
			t.Fatal(err)
		}
		eventually(t, timeout, o.GetName()+" gone", gone(o))
	}
	if armFake.HasResource(id) {
		t.Fatalf("%s is still in Resource Manager", id)
	}
}
