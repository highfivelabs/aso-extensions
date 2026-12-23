// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package e2e

import (
	"context"
	"fmt"
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/Azure/azure-service-operator/v2/pkg/genruntime"

	avd "github.com/highfivelabs/aso-extensions/apis/arm/desktopvirtualization/v20251010"
)

// A host pool with its desktop application group, a workspace that shows it
// and a scaling plan for it with a pooled schedule, each naming the others by
// object. A change to the plan, whose spec has no schedules, keeps the
// schedule that is an object of its own (scaling_plan_extensions.go).
func TestDesktopVirtualization(t *testing.T) {
	ctx := context.Background()
	ns := namespace(t, "avd")
	strictCredential(t, ns, clientA)
	trustNamespace(ns)
	rgID := "/subscriptions/" + subID + "/resourceGroups/" + ns + "-rg"
	armFake.AddResource(rgID)
	resourceGroup(t, ns, "rg", ns+"-rg")
	prefix := rgID + "/providers/Microsoft.DesktopVirtualization/"

	meta := func(name string) metav1.ObjectMeta { return metav1.ObjectMeta{Namespace: ns, Name: name} }
	owner := func(name string) *genruntime.KnownResourceReference {
		return &genruntime.KnownResourceReference{Name: name}
	}
	ref := func(kind, name string) genruntime.ResourceReference {
		return genruntime.ResourceReference{Group: "desktopvirtualization.azure.hfl.dev", Kind: kind, Name: name}
	}
	poolRef, desktopRef := ref("HostPool", "pool"), ref("ApplicationGroup", "desktop")
	at := func(hour int) *avd.Time { return &avd.Time{Hour: ptr(hour), Minute: ptr(0)} }

	plan := &avd.ScalingPlan{ObjectMeta: meta("plan"), Spec: avd.ScalingPlan_Spec{
		Owner: owner("rg"), Location: ptr("westus"), TimeZone: ptr("Central Standard Time"),
		HostPoolReferences: []avd.ScalingHostPoolReference{{HostPoolArmPathReference: &poolRef, ScalingPlanEnabled: ptr(true)}},
	}}
	schedule := &avd.ScalingPlansPooledSchedule{ObjectMeta: meta("weekdays"), Spec: avd.ScalingPlansPooledSchedule_Spec{
		Owner:      owner("plan"),
		DaysOfWeek: []avd.ScalingPlanPooledScheduleProperties_DaysOfWeek{avd.ScalingPlanPooledScheduleProperties_DaysOfWeek_Monday},

		RampUpStartTime: at(7), PeakStartTime: at(9), RampDownStartTime: at(17), OffPeakStartTime: at(19),
	}}
	planID, scheduleID := prefix+"scalingPlans/plan", prefix+"scalingPlans/plan/pooledSchedules/weekdays"
	objs := []struct {
		obj conditioned
		id  string
	}{
		{&avd.HostPool{ObjectMeta: meta("pool"), Spec: avd.HostPool_Spec{
			Owner: owner("rg"), Location: ptr("westus"), HostPoolType: ptr(avd.HostPoolProperties_HostPoolType_Pooled),
			LoadBalancerType:      ptr(avd.HostPoolProperties_LoadBalancerType_BreadthFirst),
			PreferredAppGroupType: ptr(avd.HostPoolProperties_PreferredAppGroupType_Desktop), MaxSessionLimit: ptr(8),
		}}, prefix + "hostPools/pool"},
		{&avd.ApplicationGroup{ObjectMeta: meta("desktop"), Spec: avd.ApplicationGroup_Spec{
			Owner: owner("rg"), Location: ptr("westus"), HostPoolArmPathReference: &poolRef,
			ApplicationGroupType: ptr(avd.ApplicationGroupProperties_ApplicationGroupType_Desktop),
		}}, prefix + "applicationGroups/desktop"},
		{&avd.Workspace{ObjectMeta: meta("workspace"), Spec: avd.Workspace_Spec{
			Owner: owner("rg"), Location: ptr("westus"), FriendlyName: ptr("Contoso"),
			ApplicationGroupReferencesReferences: []genruntime.ResourceReference{desktopRef},
		}}, prefix + "workspaces/workspace"},
		{plan, planID},
		{schedule, scheduleID},
	}
	for _, o := range objs {
		if err := k8s.Create(ctx, o.obj); err != nil {
			t.Fatal(err)
		}
	}
	for _, o := range objs {
		eventually(t, timeout, o.id+" Ready", ready(o.obj))
	}
	expectResource(t, prefix+"applicationGroups/desktop", func(r map[string]any) error {
		if got, _ := properties(r)["hostPoolArmPath"].(string); !strings.EqualFold(got, prefix+"hostPools/pool") {
			return fmt.Errorf("hostPoolArmPath %q", got)
		}
		return nil
	})
	expectResource(t, prefix+"workspaces/workspace", func(r map[string]any) error {
		groups, _ := properties(r)["applicationGroupReferences"].([]any)
		if len(groups) != 1 || !strings.EqualFold(fmt.Sprint(groups[0]), prefix+"applicationGroups/desktop") {
			return fmt.Errorf("applicationGroupReferences %v", groups)
		}
		return nil
	})

	if err := change(t, plan, func(p *avd.ScalingPlan) { p.Spec.FriendlyName = ptr("Weekdays") }); err != nil {
		t.Fatal(err)
	}
	expectResource(t, planID, func(r map[string]any) error {
		if properties(r)["friendlyName"] != "Weekdays" {
			return fmt.Errorf("resource: %v", r)
		}
		return nil
	})
	expectResource(t, scheduleID, func(r map[string]any) error {
		if properties(r)["daysOfWeek"] == nil {
			return fmt.Errorf("the schedule lost its days: %v", r)
		}
		return nil
	})

	for i := len(objs) - 1; i >= 0; i-- {
		if err := k8s.Delete(ctx, objs[i].obj); err != nil {
			t.Fatal(err)
		}
		eventually(t, timeout, objs[i].id+" gone", gone(objs[i].obj))
		if armFake.HasResource(objs[i].id) {
			t.Fatalf("%s is still in Resource Manager", objs[i].id)
		}
	}
}
