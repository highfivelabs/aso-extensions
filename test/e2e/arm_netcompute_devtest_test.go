// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package e2e

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	asowatcher "github.com/Azure/azure-service-operator/v2/api/network/v1api20241001/storage"
	"github.com/Azure/azure-service-operator/v2/pkg/genruntime"
	"github.com/Azure/azure-service-operator/v2/pkg/genruntime/conditions"

	compute "github.com/highfivelabs/aso-extensions/apis/arm/compute/v20260401"
	dtl "github.com/highfivelabs/aso-extensions/apis/arm/devtestlab/v20180915"
	network "github.com/highfivelabs/aso-extensions/apis/arm/network/v20260301"
)

// requests counts the fake's requests of method to the resource id (its
// path exactly, so not its children).
func requests(method, id string) int {
	n := 0
	for _, l := range armFake.Requests() {
		if strings.HasPrefix(strings.ToLower(l), strings.ToLower(method+" "+id+" ")) {
			n++
		}
	}
	return n
}

// A Network Watcher packet capture (docs/plan.md f98) on ASO's
// NetworkWatcher: a VM by ARM ID, written to a storage account, with a time
// limit and a filter. It is PUT once: a reconcile after it is made
// (operatorSpec set, which may change: a new generation) reads it back and
// sends nothing (the hand-written PreReconcileCheck). Every other spec
// property is write-once: changing the time
// limit, adding a scope or removing the filters is refused by the API
// server (CEL). A capture whose target is a scale set but whose
// targetType is AzureVM is refused (the fake's rule, packetcapture.go).
// Deleted, it goes.
func TestNetworkWatcherPacketCapture(t *testing.T) {
	ctx := context.Background()
	ns := namespace(t, "pcap")
	strictCredential(t, ns, clientA)
	trustNamespace(ns)
	rgID := "/subscriptions/" + subID + "/resourceGroups/" + ns + "-rg"
	watcherID := rgID + "/providers/Microsoft.Network/networkWatchers/nw"
	vmID := rgID + "/providers/Microsoft.Compute/virtualMachines/web"
	vmssID := rgID + "/providers/Microsoft.Compute/virtualMachineScaleSets/workers"
	accountID := rgID + "/providers/Microsoft.Storage/storageAccounts/captures"
	for _, id := range []string{rgID, watcherID, vmID, vmssID, accountID} {
		armFake.AddResource(id)
	}
	resourceGroup(t, ns, "rg", ns+"-rg")
	watcher := &asowatcher.NetworkWatcher{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "nw",
		Annotations: map[string]string{genruntime.ResourceIDAnnotation: watcherID}}}
	watcher.Spec.AzureName = "nw"
	watcher.Spec.Location = ptr("westus")
	watcher.Spec.Owner = &genruntime.KnownResourceReference{Name: "rg"}
	if err := k8s.Create(ctx, watcher); err != nil {
		t.Fatal(err)
	}
	watcher.Status.Conditions = []conditions.Condition{asoReady(watcher.Generation)}
	if err := k8s.Status().Update(ctx, watcher); err != nil {
		t.Fatal(err)
	}
	onWatcher := &genruntime.KnownResourceReference{Name: "nw"}

	capture := &network.NetworkWatchersPacketCapture{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "web-443"},
		Spec: network.NetworkWatchersPacketCapture_Spec{
			Owner:              onWatcher,
			TargetReference:    &genruntime.ResourceReference{ARMID: vmID},
			TargetType:         ptr(network.PacketCaptureTargetType_AzureVM),
			TimeLimitInSeconds: ptr(300),
			StorageLocation:    &network.PacketCaptureStorageLocation{StorageReference: &genruntime.ResourceReference{ARMID: accountID}},
			Filters:            []network.PacketCaptureFilter{{Protocol: ptr(network.PacketCaptureFilter_Protocol_TCP), LocalPort: ptr("443")}},
		},
	}
	if err := k8s.Create(ctx, capture); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "packet capture Ready", ready(capture))
	captureID := watcherID + "/packetCaptures/web-443"
	expectResource(t, captureID, func(r map[string]any) error {
		p := properties(r)
		loc, _ := p["storageLocation"].(map[string]any)
		filters, _ := p["filters"].([]any)
		if p["target"] != vmID || loc["storageId"] != accountID || p["timeLimitInSeconds"] != float64(300) || len(filters) != 1 {
			return fmt.Errorf("properties: %v", p)
		}
		return nil
	})
	if n := requests("PUT", captureID); n != 1 {
		t.Fatalf("%d PUTs of the capture after it was made, want 1", n)
	}

	// Another reconcile (operatorSpec, which may change, set: a new
	// generation) reads the capture back and sends nothing.
	gets := requests("GET", captureID)
	if err := change(t, capture, func(c *network.NetworkWatchersPacketCapture) {
		c.Spec.OperatorSpec = &network.NetworkWatchersPacketCaptureOperatorSpec{}
	}); err != nil {
		t.Fatalf("operatorSpec refused: %v", err)
	}
	eventually(t, timeout, "the capture read back", func() error {
		if requests("GET", captureID) <= gets {
			return fmt.Errorf("not read back yet")
		}
		return nil
	})
	time.Sleep(2 * time.Second)
	if n := requests("PUT", captureID); n != 1 {
		t.Fatalf("%d PUTs of the capture after another reconcile, want 1", n)
	}

	// Every other spec property is write-once.
	refused(t, change(t, capture, func(c *network.NetworkWatchersPacketCapture) { c.Spec.TimeLimitInSeconds = ptr(600) }),
		"a changed time limit", "spec.timeLimitInSeconds cannot be changed")
	refused(t, change(t, capture, func(c *network.NetworkWatchersPacketCapture) {
		c.Spec.Scope = &network.PacketCaptureMachineScope{Include: []string{"0"}}
	}), "an added scope", "spec.scope cannot be changed")
	refused(t, change(t, capture, func(c *network.NetworkWatchersPacketCapture) { c.Spec.Filters = nil }),
		"filters removed", "spec.filters cannot be changed")

	// A scale set target with targetType AzureVM is refused by the fake.
	wrong := &network.NetworkWatchersPacketCapture{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "workers"},
		Spec: network.NetworkWatchersPacketCapture_Spec{
			Owner:           onWatcher,
			TargetReference: &genruntime.ResourceReference{ARMID: vmssID},
			StorageLocation: &network.PacketCaptureStorageLocation{FilePath: ptr("/var/captures/workers.cap")},
		},
	}
	if err := k8s.Create(ctx, wrong); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "a scale set as AzureVM refused", notReadyWith(wrong, "targets a virtual machine"))

	for _, o := range []client.Object{wrong, capture} {
		if err := k8s.Delete(ctx, o); err != nil {
			t.Fatal(err)
		}
		eventually(t, timeout, o.GetName()+" gone", gone(o))
	}
	if armFake.HasResource(captureID) {
		t.Fatal("the packet capture is still in the fake")
	}
}

// A scale set instance's run command and diagnostic run command
// (docs/plan.md f98), owned by the instance's ARM ID (the instance is made
// by its scale set and has no kind): a script with a parameter, the
// password of the account it runs as from a Secret (never in a status), a
// change PUT again. An owner by name is refused by the API server (CEL),
// one with two sources by the fake (diagnosticruncommands.go). Deleted,
// they go.
func TestScaleSetInstanceRunCommands(t *testing.T) {
	ctx := context.Background()
	ns := namespace(t, "vmssrun")
	strictCredential(t, ns, clientA)
	trustNamespace(ns)
	rgID := "/subscriptions/" + subID + "/resourceGroups/" + ns + "-rg"
	instanceID := rgID + "/providers/Microsoft.Compute/virtualMachineScaleSets/workers/virtualMachines/3"
	armFake.AddResource(rgID)
	armFake.AddResource(rgID + "/providers/Microsoft.Compute/virtualMachineScaleSets/workers")
	armFake.AddResource(instanceID)
	secret(t, ns, "runas", map[string]string{"password": "instance-password-1"})
	onInstance := &genruntime.KnownResourceReference{ARMID: instanceID}

	run := &compute.VirtualMachineScaleSetsVirtualMachinesRunCommand{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "drain"},
		Spec: compute.VirtualMachineScaleSetsVirtualMachinesRunCommand_Spec{
			Owner: onInstance, Location: ptr("westus"),
			Source:                  &compute.VirtualMachineRunCommandScriptSource{Script: ptr("systemctl stop worker")},
			Parameters:              []compute.RunCommandInputParameter{{Name: ptr("grace"), Value: ptr("30")}},
			RunAsUser:               ptr("ops"),
			RunAsPasswordFromSecret: &genruntime.SecretReference{Name: "runas", Key: "password"},
			TimeoutInSeconds:        ptr(120),
		},
	}
	diag := &compute.VirtualMachineScaleSetsVirtualMachinesDiagnosticRunCommand{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "collect-logs"},
		Spec: compute.VirtualMachineScaleSetsVirtualMachinesDiagnosticRunCommand_Spec{
			Owner: onInstance, Location: ptr("westus"),
			Properties: &compute.VirtualMachineRunCommandProperties{
				Source:                  &compute.VirtualMachineRunCommandScriptSource{CommandId: ptr("RunShellScript")},
				RunAsUser:               ptr("ops"),
				RunAsPasswordFromSecret: &genruntime.SecretReference{Name: "runas", Key: "password"},
			},
		},
	}
	for _, o := range []client.Object{run, diag} {
		if err := k8s.Create(ctx, o); err != nil {
			t.Fatal(err)
		}
	}
	eventually(t, timeout, "run command Ready", ready(run))
	eventually(t, timeout, "diagnostic run command Ready", ready(diag))
	runID := instanceID + "/runCommands/drain"
	diagID := instanceID + "/diagnosticRunCommands/collect-logs"
	expectResource(t, runID, func(r map[string]any) error {
		p := properties(r)
		src, _ := p["source"].(map[string]any)
		if src["script"] != "systemctl stop worker" || p["runAsPassword"] != "instance-password-1" || p["timeoutInSeconds"] != float64(120) {
			return fmt.Errorf("resource: %v", r)
		}
		return nil
	})
	expectResource(t, diagID, func(r map[string]any) error {
		p := properties(r)
		src, _ := p["source"].(map[string]any)
		if src["commandId"] != "RunShellScript" || p["runAsPassword"] != "instance-password-1" {
			return fmt.Errorf("resource: %v", r)
		}
		return nil
	})
	for _, o := range []client.Object{run, diag} {
		if err := k8s.Get(ctx, client.ObjectKeyFromObject(o), o); err != nil {
			t.Fatal(err)
		}
	}
	if raw := fmt.Sprintf("%+v %+v", run.Status, diag.Status); contains(raw, "instance-password-1") {
		t.Fatalf("the password is in a status: %s", raw)
	}

	// A change is PUT again.
	if err := change(t, run, func(r *compute.VirtualMachineScaleSetsVirtualMachinesRunCommand) { r.Spec.TimeoutInSeconds = ptr(300) }); err != nil {
		t.Fatal(err)
	}
	expectResource(t, runID, func(r map[string]any) error {
		if properties(r)["timeoutInSeconds"] != float64(300) {
			return fmt.Errorf("resource: %v", r)
		}
		return nil
	})

	// The owner is given by ARM ID: the instance has no kind.
	byName := &compute.VirtualMachineScaleSetsVirtualMachinesRunCommand{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "by-name"},
		Spec: compute.VirtualMachineScaleSetsVirtualMachinesRunCommand_Spec{
			Owner: &genruntime.KnownResourceReference{Name: "workers-3"}, Location: ptr("westus"),
			Source: &compute.VirtualMachineRunCommandScriptSource{Script: ptr("uptime")},
		},
	}
	refused(t, k8s.Create(ctx, byName), "an owner by name", "spec.owner is given by armId")

	// Two sources are refused.
	both := &compute.VirtualMachineScaleSetsVirtualMachinesRunCommand{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "both"},
		Spec: compute.VirtualMachineScaleSetsVirtualMachinesRunCommand_Spec{
			Owner: onInstance, Location: ptr("westus"),
			Source: &compute.VirtualMachineRunCommandScriptSource{Script: ptr("uptime"), CommandId: ptr("RunShellScript")},
		},
	}
	if err := k8s.Create(ctx, both); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "two sources refused", notReadyWith(both, "source is one of"))

	for _, o := range []client.Object{both, run, diag} {
		if err := k8s.Delete(ctx, o); err != nil {
			t.Fatal(err)
		}
		eventually(t, timeout, o.GetName()+" gone", gone(o))
	}
	for _, id := range []string{runID, diagID} {
		if armFake.HasResource(id) {
			t.Errorf("%s is still in the fake", id)
		}
	}
}

// A DevTest lab's policies (docs/plan.md f98): owned by our Lab, in the
// lab's one policy set, default, which is no resource of its own and which
// patch 0040 puts back into the ARM ID (generator/fixed-segments.txt). A
// maximum number of VMs and the allowed VM sizes; a change is PUT again; an
// allowed-values policy whose threshold is no JSON array is refused (the
// fake's rule, devtestlab.go). Deleted, they go.
func TestDevTestLabPolicies(t *testing.T) {
	ctx := context.Background()
	ns := namespace(t, "dtlpolicy")
	strictCredential(t, ns, clientA)
	trustNamespace(ns)
	rgID := "/subscriptions/" + subID + "/resourceGroups/" + ns + "-rg"
	armFake.AddResource(rgID)
	resourceGroup(t, ns, "rg", ns+"-rg")
	onLab := &genruntime.KnownResourceReference{Name: "lab"}
	labID := rgID + "/providers/Microsoft.DevTestLab/labs/lab"

	lab := &dtl.Lab{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "lab"},
		Spec:       dtl.Lab_Spec{Owner: &genruntime.KnownResourceReference{Name: "rg"}, Location: ptr("westus")},
	}
	count := &dtl.LabsPolicysetsPolicy{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "vm-count"},
		Spec: dtl.LabsPolicysetsPolicy_Spec{
			AzureName: "LabVmCount", Owner: onLab,
			FactName: ptr(dtl.PolicyFactName_LabVmCount), EvaluatorType: ptr(dtl.PolicyEvaluatorType_MaxValuePolicy),
			Threshold: ptr("10"), Status: ptr(dtl.PolicyStatus_Enabled),
		},
	}
	sizes := &dtl.LabsPolicysetsPolicy{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "vm-sizes"},
		Spec: dtl.LabsPolicysetsPolicy_Spec{
			AzureName: "LabVmSize", Owner: onLab,
			FactName: ptr(dtl.PolicyFactName_LabVmSize), EvaluatorType: ptr(dtl.PolicyEvaluatorType_AllowedValuesPolicy),
			Threshold: ptr(`["Standard_B2s","Standard_D2s_v5"]`), Status: ptr(dtl.PolicyStatus_Enabled),
		},
	}
	for _, o := range []client.Object{lab, count, sizes} {
		if err := k8s.Create(ctx, o); err != nil {
			t.Fatal(err)
		}
	}
	eventually(t, timeout, "lab Ready", ready(lab))
	eventually(t, timeout, "VM count policy Ready", ready(count))
	eventually(t, timeout, "VM size policy Ready", ready(sizes))
	countID := labID + "/policysets/default/policies/LabVmCount"
	sizesID := labID + "/policysets/default/policies/LabVmSize"
	if err := k8s.Get(ctx, client.ObjectKeyFromObject(count), count); err != nil {
		t.Fatal(err)
	}
	if got := count.Annotations[genruntime.ResourceIDAnnotation]; !strings.EqualFold(got, countID) {
		t.Errorf("resource ID %q, want %q", got, countID)
	}
	expectResource(t, countID, func(r map[string]any) error {
		p := properties(r)
		if p["factName"] != "LabVmCount" || p["evaluatorType"] != "MaxValuePolicy" || p["threshold"] != "10" {
			return fmt.Errorf("resource: %v", r)
		}
		return nil
	})
	expectResource(t, sizesID, func(r map[string]any) error {
		if properties(r)["threshold"] != `["Standard_B2s","Standard_D2s_v5"]` {
			return fmt.Errorf("resource: %v", r)
		}
		return nil
	})

	// A change is PUT again.
	if err := change(t, count, func(p *dtl.LabsPolicysetsPolicy) { p.Spec.Threshold = ptr("5") }); err != nil {
		t.Fatal(err)
	}
	expectResource(t, countID, func(r map[string]any) error {
		if properties(r)["threshold"] != "5" {
			return fmt.Errorf("resource: %v", r)
		}
		return nil
	})

	// Allowed values that are no JSON array are refused.
	images := &dtl.LabsPolicysetsPolicy{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "images"},
		Spec: dtl.LabsPolicysetsPolicy_Spec{
			AzureName: "GalleryImage", Owner: onLab,
			FactName: ptr(dtl.PolicyFactName_GalleryImage), EvaluatorType: ptr(dtl.PolicyEvaluatorType_AllowedValuesPolicy),
			Threshold: ptr("Ubuntu"),
		},
	}
	if err := k8s.Create(ctx, images); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, "a threshold that is no array refused", notReadyWith(images, "JSON array"))

	for _, o := range []client.Object{images, count, sizes, lab} {
		if err := k8s.Delete(ctx, o); err != nil {
			t.Fatal(err)
		}
		eventually(t, timeout, o.GetName()+" gone", gone(o))
	}
	for _, id := range []string{countID, sizesID} {
		if armFake.HasResource(id) {
			t.Errorf("%s is still in the fake", id)
		}
	}
}
