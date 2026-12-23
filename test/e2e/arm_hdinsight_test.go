// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package e2e

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/Azure/azure-service-operator/v2/pkg/genruntime"

	hdinsight "github.com/highfivelabs/aso-extensions/apis/arm/hdinsight/v20210601"
)

// An HDInsight cluster's configurations come from a Secret, a key for each
// section, and reach Azure as objects (docs/plan.md f165). A section that is
// not a JSON object is named on the Ready condition, without its text, and
// nothing is sent.
func TestHDInsightConfigurations(t *testing.T) {
	ctx := context.Background()
	ns := namespace(t, "hdinsight")
	strictCredential(t, ns, clientA)
	trustNamespace(ns)
	rgID := "/subscriptions/" + subID + "/resourceGroups/" + ns + "-rg"
	armFake.AddResource(rgID)
	cluster := func(name string, sections map[string]string) (*hdinsight.Cluster, string) {
		if err := k8s.Create(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: name}, StringData: sections}); err != nil {
			t.Fatal(err)
		}
		obj := &hdinsight.Cluster{
			ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: name},
			Spec: hdinsight.Cluster_Spec{
				Location: ptr("westus"),
				Owner:    &genruntime.KnownResourceReference{ARMID: rgID},
				Properties: &hdinsight.ClusterCreateProperties{
					ClusterVersion: ptr("5.1"),
					ClusterDefinition: &hdinsight.ClusterDefinition{
						Kind:           ptr("Spark"),
						Configurations: &genruntime.SecretMapReference{Name: name},
					},
				},
			},
		}
		if err := k8s.Create(ctx, obj); err != nil {
			t.Fatal(err)
		}
		return obj, rgID + "/providers/Microsoft.HDInsight/clusters/" + name
	}

	good, id := cluster("spark", map[string]string{
		"gateway":   `{"restAuthCredential.isEnabled": true, "restAuthCredential.username": "admin", "restAuthCredential.password": "s3cret-Pass"}`,
		"core-site": `{"fs.defaultFS": "wasbs://data@account.blob.core.windows.net"}`,
	})
	eventually(t, timeout, "the cluster Ready", ready(good))
	body, ok := armFake.Resource(id)
	if !ok {
		t.Fatalf("no %s in Azure", id)
	}
	definition := body["properties"].(map[string]any)["clusterDefinition"].(map[string]any)
	sent := definition["configurations"].(map[string]any)
	if got := sent["gateway"].(map[string]any)["restAuthCredential.password"]; got != "s3cret-Pass" {
		t.Errorf("the gateway section reached Azure as %v", sent["gateway"])
	}
	if got := sent["core-site"].(map[string]any)["fs.defaultFS"]; got != "wasbs://data@account.blob.core.windows.net" {
		t.Errorf("the core-site section reached Azure as %v", sent["core-site"])
	}
	if definition["kind"] != "Spark" || body["location"] != "westus" {
		t.Errorf("the rest of the body reached Azure as %v", body)
	}
	if n := requests("PUT", id); n != 1 {
		t.Errorf("%d PUTs of the cluster, want 1", n)
	}
	if err := k8s.Get(ctx, client.ObjectKeyFromObject(good), good); err != nil {
		t.Fatal(err)
	}
	if status, err := json.Marshal(good.Status); err != nil || strings.Contains(string(status), "s3cret-Pass") {
		t.Errorf("the status holds the password (%v)", err)
	}

	bad, id := cluster("broken", map[string]string{"gateway": `password: s3cret-Pass`})
	eventually(t, timeout, "a section that is not JSON refused", readyReason(bad, metav1.ConditionFalse, "InvalidConfigurations", `"gateway" is not a JSON object`))
	if err := k8s.Get(ctx, client.ObjectKeyFromObject(bad), bad); err != nil {
		t.Fatal(err)
	}
	if status, err := json.Marshal(bad.Status); err != nil || strings.Contains(string(status), "s3cret-Pass") {
		t.Errorf("the status holds the Secret's text (%v)", err)
	}
	if n := requests("PUT", id); n != 0 {
		t.Errorf("%d PUTs of a cluster with a broken section, want none", n)
	}
}
