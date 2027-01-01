// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package e2e

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"

	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// The update half of the conformance test: one value that is not the tags,
// picked from the CRD alone, gets a second value. The API server judges each
// candidate (a server-side dry run, so a write-once rule leaves it out), the
// fake may refuse it (the next is tried), must otherwise hold it, and the next
// reconcile must write nothing (but for the kinds in sentAtEveryResync), and a
// change made in the fake to that value is put back. Kinds left without an
// update are listed in updateReport, which the test holds current
// (ASO_EXT_WRITE_UPDATE_REPORT=1 writes it).

const updateReport = "update-test.md"

// noUpdate is why each kind ran without a change of a value, and which values
// were refused before one was taken, by group/Kind.
var noUpdate = struct {
	sync.Mutex
	why     map[string]string
	refused map[string]string
}{why: map[string]string{}, refused: map[string]string{}}

// sentAtEveryResync are the kinds a reconcile with nothing changed writes
// again, by group/Kind, and why it must.
var sentAtEveryResync = map[string]string{
	"operationalinsights.azure.hfl.dev/WorkspacesStorageInsightConfig": "Azure never returns the storage account's key, " +
		"so no read shows that it is still the spec's",
}

// notPutBack are the kinds whose PUT starts work, sent once for each change of
// their object, by group/Kind: a change made in the portal stays there.
var notPutBack = map[string]bool{
	"anyscale.azure.hfl.dev/CloudsProjectsJob":                                         true,
	"appplatform.azure.hfl.dev/SpringBuildServicesBuild":                               true,
	"compute.azure.hfl.dev/VirtualMachineScaleSetsVirtualMachinesDiagnosticRunCommand": true,
	"compute.azure.hfl.dev/VirtualMachineScaleSetsVirtualMachinesRunCommand":           true,
	"compute.azure.hfl.dev/VirtualMachinesDiagnosticRunCommand":                        true,
	"compute.azure.hfl.dev/VirtualMachinesRunCommand":                                  true,
	"hybridcompute.azure.hfl.dev/MachinesRunCommand":                                   true,
	"resources.azure.hfl.dev/TemplateDeployment":                                       true,
}

// checkResent fails when a reconcile with nothing changed wrote a kind that is
// not in sentAtEveryResync, or did not write one that is.
func checkResent(t *testing.T, gvk schema.GroupVersionKind, wrote bool) {
	t.Helper()
	why, listed := sentAtEveryResync[gvk.Group+"/"+gvk.Kind]
	switch {
	case wrote && !listed:
		t.Errorf("%s: a reconcile with nothing changed wrote the resource again", gvk.Kind)
	case !wrote && listed:
		t.Errorf("%s is listed in sentAtEveryResync (%s), but nothing was written: take it off", gvk.Kind, why)
	}
}

// driftPutBack changes, in the fake, the value the update set (as somebody
// would in the portal), and checks that the next reconcile puts it back, or,
// for a kind in notPutBack, that it writes nothing.
func driftPutBack(t *testing.T, gvk schema.GroupVersionKind, obj *unstructured.Unstructured, id string, ch *valueChange) {
	t.Helper()
	edited := false
	armFake.Edit(id, func(r map[string]any) { edited = drift(r, ch) })
	if !edited {
		return
	}
	before := writesTo(id)
	reconcileAgain(t, obj)
	if notPutBack[gvk.Group+"/"+gvk.Kind] {
		if writesTo(id) != before {
			t.Errorf("%s is listed in notPutBack, but was written: take it off", gvk.Kind)
		}
		return
	}
	eventually(t, timeout, gvk.Kind+": "+strings.Join(ch.path, ".")+" put back", func() error {
		got, ok := armFake.Resource(id)
		if !ok {
			return fmt.Errorf("%s is not there", id)
		}
		if writesTo(id) == before {
			return fmt.Errorf("nothing was written")
		}
		return holds(got, ch)
	})
}

// drift replaces ch's value in r, where r holds it as a string, a number or a
// boolean.
func drift(r map[string]any, ch *valueChange) bool {
	want := jsonRound(ch.value)
	var other any
	switch v := want.(type) {
	case string:
		other = v + "-portal"
	case float64:
		other = v + 1
	case bool:
		other = !v
	default:
		return false
	}
	last := ch.path[len(ch.path)-1]
	for _, of := range []map[string]any{r, properties(r)} {
		parent, ok := valueAt(of, ch.path[:len(ch.path)-1]).(map[string]any)
		if ok && reflect.DeepEqual(jsonRound(parent[last]), want) {
			parent[last] = other
			return true
		}
	}
	return false
}

// refusedFirst keeps the refusals of a kind a later value worked for, so a
// value that stops being taken shows in the diff of updateReport.
func refusedFirst(group, kind string, refusals []string) {
	noUpdate.Lock()
	defer noUpdate.Unlock()
	noUpdate.refused[group+"/"+kind] = strings.Join(refusals, "; ")
}

func leftWithoutUpdate(group, kind, why string) {
	noUpdate.Lock()
	defer noUpdate.Unlock()
	noUpdate.why[group+"/"+kind] = why
}

// checkUpdateReport fails when updateReport is stale.
func checkUpdateReport(t *testing.T) {
	var lines []string
	for kind, why := range noUpdate.why {
		lines = append(lines, "| "+kind+" | "+why+" |")
	}
	sort.Strings(lines)
	var refused []string
	for kind, values := range noUpdate.refused {
		refused = append(refused, "| "+kind+" | "+values+" |")
	}
	sort.Strings(refused)
	want := "# Kinds the conformance test does not update\n\n" +
		"Generated by TestGeneratedKindsConformance (arm_conformance_update_test.go);\n" +
		"write it again with ASO_EXT_WRITE_UPDATE_REPORT=1. A change of tags is still\n" +
		"checked for a kind here that has them and is run by that test, unless its\n" +
		"fixture says keeps.\n\n" +
		"| Kind | Why no other value is changed |\n| --- | --- |\n" + strings.Join(lines, "\n") + "\n" +
		"\n## Values refused before one was taken\n\n" +
		"| Kind | Refused |\n| --- | --- |\n" + strings.Join(refused, "\n") + "\n"
	if os.Getenv("ASO_EXT_WRITE_UPDATE_REPORT") == "1" {
		if err := os.WriteFile(updateReport, []byte(want), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	if have, err := os.ReadFile(updateReport); err != nil || string(have) != want {
		t.Errorf("test/e2e/%s is stale; write it again with ASO_EXT_WRITE_UPDATE_REPORT=1", updateReport)
	}
}

// reconcileAgain makes a new generation that changes nothing Azure is sent
// (what is ours in operatorSpec may change; what names a part of the ARM ID
// stays), and waits until it is reconciled.
func reconcileAgain(t *testing.T, obj *unstructured.Unstructured) {
	t.Helper()
	kind := obj.GetKind()
	eventually(t, timeout, kind+" Ready", readyUnstructured(obj))
	before := obj.GetGeneration()
	if err := change(t, obj, func(obj *unstructured.Unstructured) {
		ours, set, err := unstructured.NestedMap(obj.Object, "spec", "operatorSpec")
		if err != nil {
			t.Fatal(err)
		}
		switch {
		case !set:
			ours = map[string]any{}
		case ours["secretExpressions"] != nil:
			delete(ours, "secretExpressions")
		default:
			ours["secretExpressions"] = []any{}
		}
		if err := unstructured.SetNestedMap(obj.Object, ours, "spec", "operatorSpec"); err != nil {
			t.Fatal(err)
		}
	}); err != nil {
		t.Fatal(err)
	}
	if obj.GetGeneration() == before {
		t.Fatalf("%s: no new generation to reconcile", kind)
	}
	eventually(t, timeout, kind+" Ready after another reconcile", readyUnstructured(obj))
}

// valueChange is one value of a spec and its second value.
type valueChange struct {
	path  []string // below spec; "0" is a list's first element
	value any
	spec  map[string]any // the whole spec with the value in it
	// variants are the places in path that name a variant, ascending.
	variants []int
	rank     int
}

// maxTries is how many second values are tried for a kind.
const maxTries = 6

// pickChanges are the changes of obj's spec the API server accepts, best
// first, up to maxTries.
func pickChanges(c *conformanceContext, s apiextensionsv1.JSONSchemaProps, obj *unstructured.Unstructured, id string) ([]valueChange, error) {
	ctx := context.Background()
	if err := k8s.Get(ctx, client.ObjectKeyFromObject(obj), obj); err != nil {
		return nil, err
	}
	spec, _, err := unstructured.NestedMap(obj.Object, "spec")
	if err != nil {
		return nil, err
	}
	var found, out []valueChange
	for _, name := range azureFields(s) {
		// A resource does not move; type and id are Azure's.
		if name == "location" || name == "extendedLocation" || name == "type" || name == "id" {
			continue
		}
		secondValues(c, s.Properties[name], spec[name], []string{name}, 0, &found)
	}
	slices.SortStableFunc(found, func(a, b valueChange) int {
		return cmp.Or(cmp.Compare(a.rank, b.rank), cmp.Compare(len(a.path), len(b.path)), slices.Compare(a.path, b.path))
	})
	resource, _ := armFake.Resource(id)
	for _, ch := range found {
		changed := runtime.DeepCopyJSON(spec)
		setValue(c, s, changed, ch.path, ch.value)
		dry := obj.DeepCopy()
		if err := unstructured.SetNestedMap(dry.Object, changed, "spec"); err != nil {
			return nil, err
		}
		err := k8s.Update(ctx, dry, client.DryRunAll)
		for apierrors.IsConflict(err) {
			// The controller wrote the object: judge against what it is now.
			if err = k8s.Get(ctx, client.ObjectKeyFromObject(obj), obj); err != nil {
				return nil, err
			}
			dry.SetResourceVersion(obj.GetResourceVersion())
			err = k8s.Update(ctx, dry, client.DryRunAll)
		}
		// The CRD's rules and the webhooks refuse; anything else is a failure.
		if apierrors.IsInvalid(err) || apierrors.IsForbidden(err) || apierrors.IsBadRequest(err) {
			continue
		} else if err != nil {
			return nil, err
		}
		// The API server prunes what its schema does not have.
		if now, _, _ := unstructured.NestedMap(dry.Object, "spec"); reflect.DeepEqual(jsonRound(now), jsonRound(spec)) {
			continue
		}
		ch.spec, ch.variants = changed, variantsOn(s, ch.path)
		// A value Azure already has would prove nothing.
		if holds(resource, &ch) == nil {
			continue
		}
		if out = append(out, ch); len(out) == maxTries {
			break
		}
	}
	return out, nil
}

// refusedReason is the reason obj's current generation was refused, or "".
func refusedReason(obj *unstructured.Unstructured) string {
	if err := k8s.Get(context.Background(), client.ObjectKeyFromObject(obj), obj); err != nil {
		return ""
	}
	conds, _, _ := unstructured.NestedSlice(obj.Object, "status", "conditions")
	for _, raw := range conds {
		cond, _ := raw.(map[string]any)
		gen, _ := cond["observedGeneration"].(int64)
		if cond["type"] == "Ready" && cond["status"] == "False" && cond["severity"] != "Info" && gen == obj.GetGeneration() {
			// A union with no variant set does not marshal.
			if message, _ := cond["message"].(string); strings.Contains(message, "unexpected end of JSON input") {
				return "an incomplete polymorphic object"
			}
			reason, _ := cond["reason"].(string)
			return reason
		}
	}
	return ""
}

// secondValues collects the values at and below s that can have a second
// one. was is the object's value there (nil when unset); made counts the
// objects on the way that the spec does not have yet, which rank last: a
// new object may be one alternative too many.
func secondValues(c *conformanceContext, s apiextensionsv1.JSONSchemaProps, was any, path []string, made int, out *[]valueChange) {
	name := path[len(path)-1]
	if name == "0" {
		name = path[len(path)-2]
	}
	// Azure writes these, whatever the schema says.
	if name == "systemData" || name == "provisioningState" {
		return
	}
	// A reference, a Secret or a ConfigMap names something else.
	if strings.HasSuffix(name, "Reference") || strings.HasSuffix(name, "References") || strings.HasSuffix(name, "FromConfig") ||
		name == "armId" || name == "reference" || len(path) > 6 {
		return
	}
	add := func(rank int, v any) {
		*out = append(*out, valueChange{path: slices.Clone(path), value: v, rank: 10*made + rank})
	}
	switch s.Type {
	case "boolean":
		b, _ := was.(bool)
		add(1, !b)
	case "integer", "number":
		n := int64(0)
		switch w := was.(type) {
		case int64:
			n = w
		case float64:
			n = int64(w)
		case nil:
			if s.Minimum != nil {
				n = int64(*s.Minimum) - 1
			}
		}
		if s.Maximum == nil || float64(n+1) <= *s.Maximum {
			add(3, n+1)
		} else if s.Minimum == nil || float64(n-1) >= *s.Minimum {
			add(3, n-1)
		}
	case "string":
		if len(s.Enum) > 0 {
			// One value is a discriminator: it has no second.
			if len(s.Enum) < 2 {
				return
			}
			for _, e := range s.Enum {
				var v string
				if json.Unmarshal(e.Raw, &v) == nil && v != was {
					add(5, v)
					return
				}
			}
			return
		}
		lower := strings.ToLower(name)
		switch {
		case s.Format == "date-time" || strings.Contains(lower, "date") || strings.Contains(lower, "time"):
			add(4, "2031-01-01T00:00:00Z")
		case s.Pattern == "" && s.Format == "" && s.MaxLength == nil && s.MinLength == nil:
			rank := 2
			if name == "description" || name == "displayName" {
				rank = 0
			}
			add(rank, "conformance-changed")
			// For what Azure parses (an address, a URL), one like the
			// value it has.
			if w, ok := was.(string); ok {
				if v := like(w); v != "" {
					add(rank, v)
				}
			}
		default:
			for _, v := range []string{"conformance2", "c2", "00000000-0000-0000-0000-000000000002", "2", "10.0.1.0/24", "y", "changed@example.com", "https://changed.example"} {
				if v != was && matches(s, v) {
					add(4, v)
					return
				}
			}
		}
	case "array":
		if list, ok := was.([]any); ok && len(list) > 0 && s.Items != nil && s.Items.Schema != nil {
			secondValues(c, *s.Items.Schema, list[0], append(path, "0"), made, out)
		}
	case "object":
		if s.AdditionalProperties != nil && s.AdditionalProperties.Schema != nil && len(s.Properties) == 0 {
			if s.AdditionalProperties.Schema.Type == "string" {
				m, _ := was.(map[string]any)
				m = runtime.DeepCopyJSON(orEmpty(m))
				m["changed"] = "1"
				add(3, m)
			}
			return
		}
		// A Secret's or ConfigMap's key.
		if _, ok := s.Properties["key"]; ok && len(s.Properties) == 2 && s.Properties["name"].Type == "string" {
			return
		}
		m, isSet := was.(map[string]any)
		if !isSet {
			made++
		}
		for _, k := range sortedNames(s.Properties) {
			// A second variant, or a new union with none set, is not a
			// valid value.
			if m[k] == nil && anotherVariant(s, m, k) || !isSet && union(s) && !variant(s.Properties[k]) {
				continue
			}
			secondValues(c, s.Properties[k], m[k], append(slices.Clip(path), k), made, out)
		}
	}
}

// variant is whether s is a variant of a polymorphic object: it has a
// discriminator, an enum of one value.
func variant(s apiextensionsv1.JSONSchemaProps) bool {
	for _, p := range s.Properties {
		if p.Type == "string" && len(p.Enum) == 1 {
			return true
		}
	}
	return false
}

// union is whether s is a polymorphic object: its fields are variants.
func union(s apiextensionsv1.JSONSchemaProps) bool {
	for _, p := range s.Properties {
		if variant(p) {
			return true
		}
	}
	return false
}

// like is a value of the same shape as v, or "": a URL with a longer path, or
// v with its last digit changed (an address, a prefix, a BGP community).
func like(v string) string {
	if strings.Contains(v, "://") {
		return v + "-changed"
	}
	if i := strings.LastIndexAny(v, "0123456789"); i >= 0 {
		return v[:i] + string('0'+(v[i]-'0'+1)%10) + v[i+1:]
	}
	return ""
}

// variantsOn are the places in path, but the last, that name a variant.
func variantsOn(s apiextensionsv1.JSONSchemaProps, path []string) []int {
	var out []int
	for i, k := range path[:len(path)-1] {
		if k == "0" {
			s = *s.Items.Schema
			continue
		}
		s = s.Properties[k]
		if variant(s) {
			out = append(out, i)
		}
	}
	return out
}

// anotherVariant is whether k is a variant of a polymorphic object of which
// the object m already sets one.
func anotherVariant(s apiextensionsv1.JSONSchemaProps, m map[string]any, k string) bool {
	if !variant(s.Properties[k]) {
		return false
	}
	for name := range m {
		if variant(s.Properties[name]) {
			return true
		}
	}
	return false
}

// setValue puts value at path in spec, making the objects on the way with
// their required fields.
func setValue(c *conformanceContext, s apiextensionsv1.JSONSchemaProps, spec map[string]any, path []string, value any) {
	var at any = spec
	for i, k := range path {
		if k == "0" {
			s = *s.Items.Schema
			list := at.([]any)
			if i == len(path)-1 {
				list[0] = value
				return
			}
			at = list[0]
			continue
		}
		s = s.Properties[k]
		m := at.(map[string]any)
		if i == len(path)-1 {
			m[k] = value
			return
		}
		next := m[k]
		if next == nil {
			next = conformanceValue(c, k, s)
			m[k] = next
		}
		at = next
	}
}

// holds is nil when the resource has the change. Azure's body differs from
// the spec in two ways: ASO's generator lifts the fields of properties into
// the spec, and it makes each variant of a polymorphic object a field of its
// own, which the body does not have.
func holds(r map[string]any, ch *valueChange) error {
	path, value := ch.path, ch.value
	// Each variant on the way may be a level the body leaves out.
	paths := [][]string{path}
	for _, at := range ch.variants {
		for _, p := range paths {
			paths = append(paths, slices.Delete(slices.Clone(p), at-(len(path)-len(p)), at-(len(path)-len(p))+1))
		}
	}
	for _, p := range paths {
		for _, of := range []map[string]any{r, properties(r)} {
			if reflect.DeepEqual(jsonRound(valueAt(of, p)), jsonRound(value)) {
				return nil
			}
		}
	}
	at := valueAt(r, path)
	if at == nil {
		at = valueAt(properties(r), path)
	}
	return fmt.Errorf("%s is %v, want %v", strings.Join(path, "."), at, value)
}

func valueAt(r map[string]any, path []string) any {
	var at any = r
	for _, k := range path {
		switch a := at.(type) {
		case map[string]any:
			at = a[k]
		case []any:
			at = nil
			if k == "0" && len(a) > 0 {
				at = a[0]
			}
		default:
			return nil
		}
	}
	return at
}

// matches is whether the schema's length and pattern accept v.
func matches(s apiextensionsv1.JSONSchemaProps, v string) bool {
	if s.MinLength != nil && int64(len(v)) < *s.MinLength || s.MaxLength != nil && int64(len(v)) > *s.MaxLength {
		return false
	}
	if s.Pattern == "" {
		return true
	}
	re, err := regexp.Compile(s.Pattern)
	return err == nil && re.MatchString(v)
}

// jsonRound is v as JSON reads it back (one type for a number).
func jsonRound(v any) any {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	var out any
	if err := json.Unmarshal(b, &out); err != nil {
		return err
	}
	return out
}

func orEmpty(m map[string]any) map[string]any {
	if m == nil {
		return map[string]any{}
	}
	return m
}
