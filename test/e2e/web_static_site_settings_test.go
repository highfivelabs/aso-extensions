// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package e2e

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/Azure/azure-service-operator/v2/pkg/genruntime"

	armwebv1 "github.com/highfivelabs/aso-extensions/apis/arm/web/v20260715"
	webv1 "github.com/highfivelabs/aso-extensions/apis/web/v20260715"
)

// A static web app's app settings (hand-written, PUT and POST
// listAppSettings), of production and of a preview environment: the whole set
// PUT under our StaticSite, a value from a Secret and none in the status, a
// Secret's change sent again, a setting removed from the list removed in Azure,
// each environment's set its own, and deleting the object leaving the last
// values (Azure has no DELETE for them).
func TestStaticSiteAppSettings(t *testing.T) {
	ctx := context.Background()
	ns := namespace(t, "web-static-settings")
	strictCredential(t, ns, clientA)
	trustNamespace(ns)
	rgID := "/subscriptions/" + subID + "/resourceGroups/" + ns + "-rg"
	armFake.AddResource(rgID)
	resourceGroup(t, ns, "rg", ns+"-rg")
	site := &armwebv1.StaticSite{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "docs"},
		Spec: armwebv1.StaticSite_Spec{
			Owner:    &genruntime.KnownResourceReference{Name: "rg"},
			Location: ptr("westus2"),
		},
	}
	if err := k8s.Create(ctx, site); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "StaticSite Ready", ready(site))
	siteID := rgID + "/providers/Microsoft.Web/staticSites/docs"
	secret(t, ns, "api", map[string]string{"key": "api-key-1"})

	production := &webv1.StaticSitesConfigAppSettings{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "production"},
		Spec: webv1.StaticSitesConfigAppSettingsSpec{
			Owner: &webv1.StaticSiteOwnerReference{Name: "docs"},
			Settings: []webv1.AppSetting{
				{Name: "REGION", Value: ptr("westus")},
				{Name: "API_KEY", ValueFromSecret: &genruntime.SecretReference{Name: "api", Key: "key"}},
			},
		},
	}
	preview := &webv1.StaticSitesConfigAppSettings{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "preview"},
		Spec: webv1.StaticSitesConfigAppSettingsSpec{
			Owner:     &webv1.StaticSiteOwnerReference{ARMID: siteID},
			BuildName: ptr("12"),
			Settings:  []webv1.AppSetting{{Name: "REGION", Value: ptr("eastus")}},
		},
	}
	for _, o := range []conditioned{production, preview} {
		if err := k8s.Create(ctx, o); err != nil {
			t.Fatal(err)
		}
	}
	for _, o := range []conditioned{production, preview} {
		eventually(t, timeout, o.GetName()+" Ready", ready(o))
	}
	productionID := siteID + "/config/appsettings"
	previewID := siteID + "/builds/12/config/appsettings"
	expectProperties(t, productionID, map[string]any{"REGION": "westus", "API_KEY": "api-key-1"})
	expectProperties(t, previewID, map[string]any{"REGION": "eastus"})

	if err := k8s.Get(ctx, client.ObjectKeyFromObject(production), production); err != nil {
		t.Fatal(err)
	}
	if production.Status.Id != productionID || !reflect.DeepEqual(production.Status.Names, []string{"API_KEY", "REGION"}) {
		t.Fatalf("status: %+v", production.Status)
	}
	if b, err := json.Marshal(production.Status); err != nil || contains(string(b), "api-key-1") || contains(string(b), "westus") {
		t.Fatalf("status holds a value: %s %v", b, err)
	}

	// A change to the Secret is sent again.
	s := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "api"}}
	if err := change(t, s, func(s *corev1.Secret) { s.Data["key"] = []byte("api-key-2") }); err != nil {
		t.Fatal(err)
	}
	expectProperties(t, productionID, map[string]any{"REGION": "westus", "API_KEY": "api-key-2"})

	// The list is the whole set, and another environment's stays as it is.
	if err := change(t, production, func(o *webv1.StaticSitesConfigAppSettings) {
		o.Spec.Settings = o.Spec.Settings[1:]
	}); err != nil {
		t.Fatal(err)
	}
	expectProperties(t, productionID, map[string]any{"API_KEY": "api-key-2"})
	expectProperties(t, previewID, map[string]any{"REGION": "eastus"})

	// The environment cannot change, and an owner is a static web app.
	if err := change(t, preview, func(o *webv1.StaticSitesConfigAppSettings) { o.Spec.BuildName = nil }); err == nil || !contains(err.Error(), "buildName is immutable") {
		t.Fatalf("an environment taken out: %v", err)
	}
	bad := &webv1.StaticSitesConfigAppSettings{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "bad"},
		Spec:       webv1.StaticSitesConfigAppSettingsSpec{Owner: &webv1.StaticSiteOwnerReference{ARMID: rgID + "/providers/Microsoft.Web/sites/app"}},
	}
	if err := k8s.Create(ctx, bad); err == nil || !contains(err.Error(), "static site") {
		t.Fatalf("a web app as the owner: %v", err)
	}

	// Deleting the objects leaves the last values.
	for _, o := range []client.Object{production, preview} {
		if err := k8s.Delete(ctx, o); err != nil {
			t.Fatal(err)
		}
		eventually(t, timeout, o.GetName()+" gone", gone(o))
	}
	expectProperties(t, productionID, map[string]any{"API_KEY": "api-key-2"})
	expectProperties(t, previewID, map[string]any{"REGION": "eastus"})
	if err := k8s.Delete(ctx, site); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "StaticSite gone", gone(site))
}
