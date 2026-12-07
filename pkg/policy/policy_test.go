// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package policy

import (
	"reflect"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/event"

	ipgroups "github.com/highfivelabs/aso-extensions/apis/arm/network/v20260301/storage"
	"github.com/highfivelabs/aso-extensions/pkg/slot"
)

func obj(a map[string]string) *ipgroups.IpGroup {
	return &ipgroups.IpGroup{ObjectMeta: metav1.ObjectMeta{Name: "ips", Annotations: a}}
}

// Each known value is read, absent ones default, and an unknown one (in
// either annotation) is an error naming it, never guessed at.
func TestRead(t *testing.T) {
	for _, c := range []struct {
		a       map[string]string
		want    Policies
		invalid string
	}{
		{nil, Policies{Manage, Delete}, ""},
		{map[string]string{ReconcilePolicyAnnotation: "observe"}, Policies{Observe, Delete}, ""},
		{map[string]string{ReconcilePolicyAnnotation: "pause", DeletionPolicyAnnotation: "abandon"}, Policies{Pause, Abandon}, ""},
		{map[string]string{ReconcilePolicyAnnotation: "manage", DeletionPolicyAnnotation: "delete"}, Policies{Manage, Delete}, ""},
		{map[string]string{ReconcilePolicyAnnotation: "Pause"}, Policies{}, `"Pause"`},
		{map[string]string{ReconcilePolicyAnnotation: ""}, Policies{}, `""`},
		{map[string]string{DeletionPolicyAnnotation: "abandn"}, Policies{}, `"abandn"`},
	} {
		got, err := Read(obj(c.a))
		if c.invalid != "" {
			if err == nil || !contains(err.Error(), c.invalid) {
				t.Errorf("%v: error %v, want one naming %s", c.a, err, c.invalid)
			}
			continue
		}
		if err != nil || got != c.want {
			t.Errorf("%v: %+v, %v; want %+v", c.a, got, err, c.want)
		}
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

// Another slot's tag is a difference to a managed object (so it writes and
// the slot guard decides), never to an observed one.
func TestDifferSlotTag(t *testing.T) {
	body := map[string]any{"tags": map[string]any{"team": "a"}}
	live := map[string]any{"tags": map[string]any{"team": "a", slot.Tag: "blue"}}
	diff := Differ(body, live)
	if !reflect.DeepEqual(diff, []string{"tags." + slot.Tag}) {
		t.Fatalf("Differ = %q, want the slot tag", diff)
	}
	if got := observed(diff); len(got) != 0 {
		t.Fatalf("observed = %q, want nothing", got)
	}
	if got := Differ(body, map[string]any{"tags": map[string]any{"team": "a"}}); len(got) != 0 {
		t.Fatalf("Differ = %q with no slot tag, want nothing", got)
	}
}

// Changed passes an update that adds, changes or removes either annotation,
// and nothing else.
func TestChanged(t *testing.T) {
	p := Changed()
	for _, c := range []struct {
		old, new map[string]string
		want     bool
	}{
		{nil, map[string]string{ReconcilePolicyAnnotation: "observe"}, true},
		{map[string]string{ReconcilePolicyAnnotation: "observe"}, map[string]string{ReconcilePolicyAnnotation: "manage"}, true},
		{map[string]string{ReconcilePolicyAnnotation: "observe"}, nil, true},
		{nil, map[string]string{DeletionPolicyAnnotation: "abandon"}, true},
		{map[string]string{ReconcilePolicyAnnotation: ""}, nil, true},
		{map[string]string{ReconcilePolicyAnnotation: "pause"}, map[string]string{ReconcilePolicyAnnotation: "pause", "x": "y"}, false},
		{nil, map[string]string{"x": "y"}, false},
	} {
		if got := p.Update(event.UpdateEvent{ObjectOld: obj(c.old), ObjectNew: obj(c.new)}); got != c.want {
			t.Errorf("%v -> %v: %v, want %v", c.old, c.new, got, c.want)
		}
	}
	if p.Create(event.CreateEvent{Object: obj(map[string]string{ReconcilePolicyAnnotation: "pause"})}) {
		t.Error("a create passes; the standard predicate already does")
	}
}
