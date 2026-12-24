// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package e2e

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/Azure/azure-service-operator/v2/pkg/genruntime"
	"github.com/Azure/azure-service-operator/v2/pkg/genruntime/core"

	appplatform "github.com/highfivelabs/aso-extensions/apis/arm/appplatform/v20231201"
	compute "github.com/highfivelabs/aso-extensions/apis/arm/compute/v20220301"
	hdinsight "github.com/highfivelabs/aso-extensions/apis/arm/hdinsight/v20210601"
)

// The tags of a kind that is made once change through Azure's tag API (patch
// 0096): the cluster is not sent again and not deleted, and a tag that
// somebody else put there stays. Another change is refused, without telling
// anybody to delete the cluster.
func TestTagsOfAClusterMadeOnce(t *testing.T) {
	ctx := context.Background()
	ns := namespace(t, "hdinsight-tags")
	strictCredential(t, ns, clientA)
	trustNamespace(ns)
	rgID := "/subscriptions/" + subID + "/resourceGroups/" + ns + "-rg"
	armFake.AddResource(rgID)
	id := rgID + "/providers/Microsoft.HDInsight/clusters/spark"
	cluster := &hdinsight.Cluster{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "spark"},
		Spec: hdinsight.Cluster_Spec{
			Location:   ptr("westus"),
			Owner:      &genruntime.KnownResourceReference{ARMID: rgID},
			Properties: &hdinsight.ClusterCreateProperties{ClusterVersion: ptr("5.1")},
			Tags:       map[string]string{"team": "data", "env": "dev"},
		},
	}
	if err := k8s.Create(ctx, cluster); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "the cluster Ready", ready(cluster))
	armFake.SetTag(id, "policy", "kept")

	for _, c := range []struct{ spec, want map[string]string }{
		{map[string]string{"team": "platform", "cost": "7"}, map[string]string{"team": "platform", "cost": "7", "policy": "kept"}},
		{nil, map[string]string{"policy": "kept"}},
	} {
		if err := change(t, cluster, func(o *hdinsight.Cluster) { o.Spec.Tags = c.spec }); err != nil {
			t.Fatalf("changing the tags to %v: %v", c.spec, err)
		}
		expectResource(t, id, func(r map[string]any) error {
			got := map[string]string{}
			tags, _ := r["tags"].(map[string]any)
			for k, v := range tags {
				got[k], _ = v.(string)
			}
			if !reflect.DeepEqual(got, c.want) {
				return fmt.Errorf("tags %v, want %v", got, c.want)
			}
			return nil
		})
	}
	eventually(t, timeout, "the cluster still Ready", ready(cluster))
	if puts, deletes := requests("PUT", id), requests("DELETE", id); puts != 1 || deletes != 0 {
		t.Errorf("%d PUTs and %d DELETEs of the cluster, want 1 and none", puts, deletes)
	}

	err := change(t, cluster, func(o *hdinsight.Cluster) { o.Spec.Properties.ClusterVersion = ptr("5.2") })
	refused(t, err, "another version", "spec.properties cannot be changed")
	if strings.Contains(err.Error(), "delete the object") {
		t.Errorf("the refusal tells the reader to delete the cluster: %v", err)
	}
}

// A PUT of a Spring Apps build or of a virtual machine's run command starts
// the work, so there is one for each change of the object (patch 0097): none
// follows because Azure's GET leaves something out, because a Secret has a new
// value, or because the work failed.
func TestWorkStartsWhenTheObjectChanges(t *testing.T) {
	ctx := context.Background()
	ns := namespace(t, "starts-work")
	strictCredential(t, ns, clientA)
	trustNamespace(ns)
	rgID := "/subscriptions/" + subID + "/resourceGroups/" + ns + "-rg"
	services := rgID + "/providers/Microsoft.AppPlatform/Spring/apps/buildServices/default"
	vm := rgID + "/providers/Microsoft.Compute/virtualMachines/web"
	for _, id := range []string{rgID, strings.TrimSuffix(services, "/buildServices/default"), services, vm} {
		armFake.AddResource(id)
	}
	secret(t, ns, "work", map[string]string{"password": "first-Pass-1", "TOKEN": "first"})
	secret(t, ns, "other", map[string]string{"password": "other-Pass-1", "TOKEN": "other"})

	build := &appplatform.SpringBuildServicesBuild{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "orders"},
		Spec: appplatform.SpringBuildServicesBuild_Spec{
			Owner:      &genruntime.KnownResourceReference{ARMID: services},
			Properties: &appplatform.BuildProperties{RelativePath: ptr("resources/one"), EnvFromSecret: &genruntime.SecretMapReference{Name: "work"}},
		},
	}
	run := &compute.VirtualMachinesRunCommand{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "drain"},
		Spec: compute.VirtualMachinesRunCommand_Spec{
			Owner: &genruntime.KnownResourceReference{ARMID: vm}, Location: ptr("westus"),
			Source:                  &compute.VirtualMachineRunCommandScriptSource{Script: ptr("systemctl stop web")},
			RunAsUser:               ptr("ops"),
			RunAsPasswordFromSecret: &genruntime.SecretReference{Name: "work", Key: "password"},
		},
	}
	expressions := func(name string) []*core.DestinationExpression {
		return []*core.DestinationExpression{{Name: name, Key: "id", Value: "self.status.id"}}
	}
	for _, c := range []struct {
		obj          conditioned
		id, leftOut  string
		operatorSpec func() error
		work         func(n int) error
		hidden       func() error
	}{
		{
			build, services + "/builds/orders", "env",
			func() error {
				return change(t, build, func(o *appplatform.SpringBuildServicesBuild) {
					o.Spec.OperatorSpec = &appplatform.SpringBuildServicesBuildOperatorSpec{ConfigMapExpressions: expressions("build")}
				})
			},
			func(n int) error {
				return change(t, build, func(o *appplatform.SpringBuildServicesBuild) {
					o.Spec.Properties.RelativePath = ptr(fmt.Sprintf("resources/%d", n))
				})
			},
			func() error {
				return change(t, build, func(o *appplatform.SpringBuildServicesBuild) {
					o.Spec.Properties.EnvFromSecret = &genruntime.SecretMapReference{Name: "other"}
				})
			},
		},
		{
			run, vm + "/runCommands/drain", "runAsPassword",
			func() error {
				return change(t, run, func(o *compute.VirtualMachinesRunCommand) {
					o.Spec.OperatorSpec = &compute.VirtualMachinesRunCommandOperatorSpec{ConfigMapExpressions: expressions("run")}
				})
			},
			func(n int) error {
				return change(t, run, func(o *compute.VirtualMachinesRunCommand) { o.Spec.TimeoutInSeconds = ptr(n) })
			},
			func() error {
				return change(t, run, func(o *compute.VirtualMachinesRunCommand) {
					o.Spec.RunAsPasswordFromSecret = &genruntime.SecretReference{Name: "other", Key: "password"}
				})
			},
		},
	} {
		t.Run(c.obj.GetName(), func(t *testing.T) {
			sent := func(what string, want int) {
				t.Helper()
				if got := requests("PUT", c.id); got != want {
					t.Errorf("%s: %d PUTs, want %d", what, got, want)
				}
			}
			armFake.LeaveOut(c.id, c.leftOut)
			if err := k8s.Create(ctx, c.obj); err != nil {
				t.Fatal(err)
			}
			eventually(t, timeout, "Ready", ready(c.obj))
			sent("the object made", 1)

			before := requests("GET", c.id)
			if err := c.operatorSpec(); err != nil {
				t.Fatal(err)
			}
			readAgain(t, "read again after a change of operatorSpec", c.id, before)
			sent("Azure leaves out "+c.leftOut, 1)

			rotate := func(name, value string) {
				t.Helper()
				before := requests("GET", c.id)
				work := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: name}}
				if err := k8s.Get(ctx, client.ObjectKeyFromObject(work), work); err != nil {
					t.Fatal(err)
				}
				work.StringData = map[string]string{"password": value + "-Pass-2-" + c.obj.GetName(), "TOKEN": value + "-" + c.obj.GetName()}
				if err := k8s.Update(ctx, work); err != nil {
					t.Fatal(err)
				}
				readAgain(t, "read again after a new value in the Secret", c.id, before)
			}
			rotate("work", "second")
			sent("a new value in the Secret", 1)
			eventually(t, timeout, "still Ready", ready(c.obj))

			armFake.FailNextPut(c.id)
			if err := c.work(100); err != nil {
				t.Fatal(err)
			}
			eventually(t, timeout, "failed, and not sent again", readyReason(c.obj, metav1.ConditionFalse, "Failed", "is sent again when the object changes"))
			time.Sleep(2 * time.Second)
			sent("the object changed and the work failed", 2)
			// What Azure keeps is what it had before the work: still failed.
			armFake.SetState(c.id, "Succeeded")
			rotate("work", "third")
			eventually(t, timeout, "still failed", readyReason(c.obj, metav1.ConditionFalse, "Failed", "is sent again when the object changes"))
			sent("a new value in the Secret after a failure", 2)

			if err := c.work(200); err != nil {
				t.Fatal(err)
			}
			eventually(t, timeout, "Ready after another change", ready(c.obj))
			sent("the object changed again", 3)

			armFake.RemoveResource(c.id)
			if err := c.work(300); err != nil {
				t.Fatal(err)
			}
			eventually(t, timeout, "made again", ready(c.obj))
			sent("the object changed once more", 4)

			// Azure started the work, and its answer was lost.
			armFake.LoseNextAnswer(c.id, true)
			if err := c.work(400); err != nil {
				t.Fatal(err)
			}
			eventually(t, timeout, "Ready after a lost answer", ready(c.obj))
			sent("the answer was lost", 5)

			// Azure did nothing.
			armFake.LoseNextAnswer(c.id, false)
			if err := c.work(500); err != nil {
				t.Fatal(err)
			}
			eventually(t, timeout, "Ready after a PUT that did nothing", ready(c.obj))
			sent("the PUT did nothing", 7)

			// Azure did nothing, and does not show what the change was.
			armFake.LoseNextAnswer(c.id, false)
			if err := c.hidden(); err != nil {
				t.Fatal(err)
			}
			eventually(t, timeout, "not known", readyReason(c.obj, metav1.ConditionFalse, "Failed", "whether Azure took it is not known"))
			rotate("other", "fourth")
			sent("a change that Azure does not show", 8)
			if err := c.work(600); err != nil {
				t.Fatal(err)
			}
			eventually(t, timeout, "Ready after a change that Azure shows", ready(c.obj))
			sent("the object changed after that", 9)
		})
	}
}
