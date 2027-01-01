// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package e2e

import (
	"context"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync/atomic"
	"testing"

	corev1 "k8s.io/api/core/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/yaml"

	"github.com/Azure/azure-service-operator/v2/pkg/genruntime"

	"github.com/highfivelabs/aso-extensions/pkg/controllers"
)

// The conformance test: every kind ASO's generator wrote here, with no
// test written for it by hand. For each generated CRD in config/crds it
// builds the smallest object the CRD accepts (its required fields filled
// from the schema: an enum's first value, a reference by ARM ID to a
// resource the fake holds, a Secret or ConfigMap key the test makes), owned
// by ARM ID through a parent chain the fake holds (derived from the kind's
// ARM type and scope), and checks what every generated kind must do against
// the fake Resource Manager: the object becomes Ready; the fake holds a
// resource of the kind's ARM type at the ID ASO wrote on the object; a
// change of tags is PUT again; deleting the object deletes the resource
// (or, for a kind Azure cannot delete, the object is detached, as ASO
// requires, and the resource stays).
//
// What it does not show is each kind's own behaviour (keys Azure makes,
// children kept on a parent's PUT, references the fake checks, refusals):
// that is what a kind's own test is for (arm_*_test.go), written when a kind
// has such behaviour. See docs/testing.md.
//
// conformanceFixtures says what a kind needs beyond the smallest object
// (keyed by kind, or by "group/Kind" where two groups share a kind name),
// when the fake's rules for that kind ask for more; a kind listed there with
// skip is not run, with the reason.
func TestGeneratedKindsConformance(t *testing.T) {
	scheme := controllers.CreateScheme()
	kinds := generatedCRDs(t)
	if len(kinds) < 90 {
		t.Fatalf("found %d generated CRDs in config/crds; expected the generated kinds (over 90)", len(kinds))
	}
	// After the parallel runs: the list is whole only when every kind ran.
	var ran atomic.Int32
	t.Cleanup(func() {
		if int(ran.Load()) == len(kinds) && !t.Failed() {
			checkUpdateReport(t)
		}
	})
	// A pull request that changes some services runs their kinds alone
	// (hack/ci/select.sh); the update report is then not checked.
	services := strings.FieldsFunc(os.Getenv("ASO_EXT_CONFORMANCE_SERVICES"), func(r rune) bool { return r == ',' })
	for _, crd := range kinds {
		if service, _, _ := strings.Cut(crd.Spec.Group, "."); len(services) > 0 && !slices.Contains(services, service) {
			continue
		}
		version := crd.Spec.Versions[0]
		gvk := schema.GroupVersionKind{Group: crd.Spec.Group, Version: version.Name, Kind: crd.Spec.Names.Kind}
		t.Run(gvk.Kind, func(t *testing.T) {
			t.Parallel()
			ran.Add(1)
			fix, ok := conformanceFixtures[gvk.Group+"/"+gvk.Kind]
			if !ok {
				fix = conformanceFixtures[gvk.Kind]
			}
			if fix.skip != "" {
				leftWithoutUpdate(gvk.Group, gvk.Kind, "not run: "+fix.skip)
				t.Skip(fix.skip)
			}
			if fix.coveredBy != "" {
				if !testExists(t, fix.coveredBy) {
					t.Fatalf("%s is covered by %s, which is not a test in test/e2e", gvk.Kind, fix.coveredBy)
				}
				leftWithoutUpdate(gvk.Group, gvk.Kind, "run by "+fix.coveredBy+", not here")
				t.Skipf("run by %s (its smallest valid object needs other kinds)", fix.coveredBy)
			}
			typed, err := scheme.New(gvk)
			if err != nil {
				t.Fatalf("%s is not in the manager's scheme: %v", gvk, err)
			}
			meta, ok := typed.(genruntime.ARMMetaObject)
			if !ok {
				t.Fatalf("%s is not an ARM kind", gvk)
			}
			conformance(t, gvk, meta, version.Schema.OpenAPIV3Schema.Properties["spec"], fix)
		})
	}
}

// generatedCRDs are the CRDs in config/crds whose kinds ASO's generator
// wrote (their Go types are in apis/arm).
func generatedCRDs(t *testing.T) []*apiextensionsv1.CustomResourceDefinition {
	t.Helper()
	scheme := controllers.CreateScheme()
	files, err := filepath.Glob("../../config/crds/*.azure.hfl.dev_*.yaml")
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(files)
	var out []*apiextensionsv1.CustomResourceDefinition
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		crd := &apiextensionsv1.CustomResourceDefinition{}
		if err := yaml.Unmarshal(raw, crd); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		if len(crd.Spec.Versions) != 1 {
			t.Fatalf("%s: %d versions; the CRDs here have one", f, len(crd.Spec.Versions))
		}
		gvk := schema.GroupVersionKind{Group: crd.Spec.Group, Version: crd.Spec.Versions[0].Name, Kind: crd.Spec.Names.Kind}
		obj, err := scheme.New(gvk)
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		if strings.Contains(reflect.TypeOf(obj).Elem().PkgPath(), "/apis/arm/") {
			out = append(out, crd)
		}
	}
	return out
}

// conformanceFixture is what a kind needs beyond the smallest object.
type conformanceFixture struct {
	// spec is merged over the smallest spec (objects merged key by key).
	spec func(c *conformanceContext) map[string]any
	// owner, when set, is the owner's ARM ID instead of the one derived
	// from the kind's type; it must exist in the fake (setup adds it).
	owner func(c *conformanceContext) string
	// setup runs before the object is created (resources the fake should
	// hold first: what a reference names, or the resource itself when
	// something other than a PUT makes it).
	setup func(c *conformanceContext)
	// annotations are put on the object (reconcile-policy, for one).
	annotations map[string]string
	// stays: the resource stays in Azure after the object is deleted (a
	// request Azure cannot delete, so the object is detached).
	stays bool
	// keeps: a PUT on the resource once made changes nothing (Azure says
	// so), so the change of tags is not checked.
	keeps bool
	// once: a PUT creates the resource and cannot update it, so a change
	// of the spec is refused, but for the tags, and no reconcile sends a
	// second PUT.
	once bool
	// propertyTags: the kind's tags are in the resource's properties, not
	// beside them (Dev Center's catalogs and schedules, Device
	// Registry's schemas).
	propertyTags bool
	// coveredBy names the test in test/e2e that runs the kind instead,
	// for a kind whose smallest valid object is a graph of other kinds
	// (the test checks that the named test exists).
	coveredBy string
	// skip is why the kind is not run here.
	skip string
	// namespace, when set, is the namespace to run in instead of the
	// kind's (a second run of the kind, as TestUpjetExamplesOnFake makes).
	namespace string
	// sent are strings the fake's resource must hold after the PUT (the
	// values of an example).
	sent []string
}

// conformanceContext is one kind's run: its namespace and the resource
// group made for it.
type conformanceContext struct {
	ns            string
	resourceGroup string
	// ref is a resource the fake holds that a required reference names
	// when the kind's fixture does not say otherwise.
	ref string
	// owner is the ARM ID of the kind's owner ("" for none).
	owner string
}

// add puts resources in the fake (as if made elsewhere) and returns the
// first.
func (c *conformanceContext) add(ids ...string) string {
	for _, id := range ids {
		armFake.AddResource(id)
	}
	return ids[0]
}

// in is an ID in the kind's resource group.
func (c *conformanceContext) in(rest string) string {
	return c.resourceGroup + "/providers/" + rest
}

// parent is the owner's parent's ARM ID (the owner without its last
// type and name).
func (c *conformanceContext) parent() string {
	return parentOf(c.owner)
}

func parentOf(id string) string {
	parts := strings.Split(id, "/")
	return strings.Join(parts[:len(parts)-2], "/")
}

func armRef(id string) map[string]any   { return map[string]any{"armId": id} }
func embedRef(id string) map[string]any { return map[string]any{"reference": armRef(id)} }

var conformanceFixtures = map[string]conformanceFixture{}

func conformance(t *testing.T, gvk schema.GroupVersionKind, meta genruntime.ARMMetaObject, specSchema apiextensionsv1.JSONSchemaProps, fix conformanceFixture) {
	ctx := context.Background()
	nsName := conformanceNamespace(gvk)
	if fix.namespace != "" {
		nsName = fix.namespace
	}
	ns := namespace(t, nsName)
	strictCredential(t, ns, clientA)
	trustNamespace(ns)
	c := &conformanceContext{ns: ns, resourceGroup: "/subscriptions/" + subID + "/resourceGroups/" + ns + "-rg"}
	armFake.AddResource(c.resourceGroup)
	c.ref = c.resourceGroup + "/providers/Microsoft.Storage/storageAccounts/" + strings.ReplaceAll(ns, "-", "")
	armFake.AddResource(c.ref)
	for _, kind := range []client.Object{
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "conformance"}, StringData: map[string]string{"value": "conformance-secret-value"}},
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "conformance"}, Data: map[string]string{"value": "conformance-value"}},
	} {
		if err := k8s.Create(ctx, kind); err != nil {
			t.Fatal(err)
		}
	}
	c.owner = conformanceOwner(t, c, meta, fix)
	if fix.owner != nil {
		c.owner = fix.owner(c)
	}
	if fix.setup != nil {
		fix.setup(c)
	}

	spec := map[string]any{}
	for name, prop := range specSchema.Properties {
		if name == "owner" || !required(specSchema, name) {
			continue
		}
		spec[name] = conformanceValue(c, name, prop)
	}
	if _, ok := specSchema.Properties["location"]; ok {
		spec["location"] = "westus"
	}
	if hasTagMap(specSchema) {
		spec["tags"] = map[string]any{"conformance": "1"}
	}
	if c.owner != "" {
		spec["owner"] = map[string]any{"armId": c.owner}
	}
	if fix.spec != nil {
		merge(spec, fix.spec(c))
	}

	obj := &unstructured.Unstructured{Object: map[string]any{"spec": spec}}
	obj.SetGroupVersionKind(gvk)
	obj.SetNamespace(ns)
	obj.SetName("conformance")
	annotations := map[string]string{}
	for k, v := range fix.annotations {
		annotations[k] = v
	}
	stays := fix.stays
	if !deletable(meta) {
		// Azure has no DELETE for it: ASO refuses to delete the object
		// until it is detached (DeleteActionNotPossibleInAzure), as a
		// user must; the resource stays.
		annotations["serviceoperator.azure.com/reconcile-policy"] = "detach-on-delete"
		stays = true
	}
	obj.SetAnnotations(annotations)
	if err := k8s.Create(ctx, obj); err != nil {
		t.Fatalf("creating %s: %v\nspec: %v", gvk.Kind, err, spec)
	}
	eventually(t, timeout, gvk.Kind+" Ready", readyUnstructured(obj))

	id, _, _ := unstructured.NestedString(obj.Object, "metadata", "annotations", genruntime.ResourceIDAnnotation)
	if id == "" {
		t.Fatalf("%s has no %s annotation", gvk.Kind, genruntime.ResourceIDAnnotation)
	}
	got, ok := armFake.Resource(id)
	if !ok {
		t.Fatalf("%s is Ready but the fake has no resource %s", gvk.Kind, id)
	}
	if typ, _ := got["type"].(string); !strings.EqualFold(typ, meta.GetType()) {
		t.Fatalf("%s: the fake holds %s of type %q; the kind's ARM type is %q", gvk.Kind, id, typ, meta.GetType())
	}
	if len(fix.sent) > 0 {
		body, err := json.Marshal(got)
		if err != nil {
			t.Fatal(err)
		}
		for _, v := range fix.sent {
			q, _ := json.Marshal(v)
			if !strings.Contains(string(body), string(q)) {
				t.Errorf("%s: the fake's resource does not hold %s, which the spec set: %s", gvk.Kind, q, body)
			}
		}
	}

	// A resync with nothing changed (here a new generation that changes
	// nothing Azure is sent) writes nothing.
	resynced := writesTo(id)
	reconcileAgain(t, obj)
	checkResent(t, gvk, writesTo(id) != resynced)
	// A kind with a HEAD and no read: one removed in the portal is made again.
	if headOnly(meta) && !fix.once {
		armFake.RemoveResource(id)
		reconcileAgain(t, obj)
		eventually(t, timeout, gvk.Kind+" made again", func() error {
			if !armFake.HasResource(id) {
				return fmt.Errorf("%s is not there", id)
			}
			return nil
		})
	}
	if fix.once {
		spec, _, err := unstructured.NestedMap(obj.Object, "spec")
		if err != nil {
			t.Fatal(err)
		}
		if path, value := onceChange(c, specSchema, spec); len(path) > 0 {
			refused(t, change(t, obj, func(obj *unstructured.Unstructured) {
				if err := unstructured.SetNestedField(obj.Object, value, append([]string{"spec"}, path...)...); err != nil {
					t.Fatal(err)
				}
			}), "changed "+strings.Join(path, "."), "spec."+path[0]+" cannot be changed")
		} else if fields := azureFields(specSchema); len(fields) > 0 {
			t.Fatalf("%s: no change to try in %v", gvk.Kind, fields)
		}
		reconcileAgain(t, obj)
		if n := requests("PUT", id); n != 1 {
			t.Fatalf("%s: %d PUTs, want 1", gvk.Kind, n)
		}
	}
	updateAndResync(t, c, gvk, specSchema, fix, obj, id)

	if err := k8s.Delete(ctx, obj); err != nil {
		t.Fatal(err)
	}
	eventually(t, timeout, gvk.Kind+" gone", func() error {
		err := k8s.Get(ctx, client.ObjectKeyFromObject(obj), &unstructured.Unstructured{Object: map[string]any{"apiVersion": obj.GetAPIVersion(), "kind": obj.GetKind()}})
		if errors.IsNotFound(err) {
			return nil
		}
		return fmt.Errorf("still there: %v", err)
	})
	if stays {
		if !armFake.HasResource(id) {
			t.Fatalf("%s detached, but %s is gone from the fake", gvk.Kind, id)
		}
	} else if armFake.HasResource(id) {
		t.Fatalf("%s deleted, but %s is still in the fake", gvk.Kind, id)
	}
}

// updateAndResync changes the tags and one other value together, and checks that
// the fake holds both and that the next reconcile sends nothing.
func updateAndResync(t *testing.T, c *conformanceContext, gvk schema.GroupVersionKind, specSchema apiextensionsv1.JSONSchemaProps, fix conformanceFixture, obj *unstructured.Unstructured, id string) {
	t.Helper()
	var tries []valueChange
	if !fix.once && !fix.keeps {
		var err error
		if tries, err = pickChanges(c, specSchema, obj, id); err != nil {
			t.Fatal(err)
		}
	}
	tags := hasTagMap(specSchema)
	was, _, err := unstructured.NestedMap(obj.Object, "spec")
	if err != nil {
		t.Fatal(err)
	}
	var other *valueChange
	var refusals []string
	changed := func(r map[string]any) error {
		if tags {
			of := r
			if fix.propertyTags {
				of = properties(r)
			}
			if got, _ := of["tags"].(map[string]any); got["conformance"] != "2" {
				return fmt.Errorf("tags not changed: %v", of["tags"])
			}
		}
		if other != nil {
			return holds(r, other)
		}
		return nil
	}
	before := writesTo(id)
	for i := 0; ; i++ {
		spec := was
		if other = nil; i < len(tries) {
			other, spec = &tries[i], tries[i].spec
		} else {
			why := "the CRD takes no second value of anything but the tags (write-once, names and references)"
			switch {
			case fix.once:
				why = "Azure creates it once: a change is refused (fixture `once`)"
			case fix.keeps:
				why = "a PUT on it changes nothing in Azure (fixture `keeps`)"
			case len(refusals) > 0:
				why = "every second value tried is refused: " + strings.Join(refusals, "; ")
			}
			leftWithoutUpdate(gvk.Group, gvk.Kind, why)
		}
		before = writesTo(id)
		spec = runtime.DeepCopyJSON(spec)
		if tags {
			spec["tags"] = map[string]any{"conformance": "2"}
		} else if other == nil && i == 0 {
			// Nothing to change: another reconcile still sends nothing.
			if fix.once || fix.keeps {
				return
			}
			reconcileAgain(t, obj)
			checkResent(t, gvk, writesTo(id) != before)
			return
		}
		if err := change(t, obj, func(obj *unstructured.Unstructured) {
			if err := unstructured.SetNestedMap(obj.Object, spec, "spec"); err != nil {
				t.Fatal(err)
			}
		}); err != nil {
			t.Fatal(err)
		}
		if fix.keeps {
			// The fixture says so: hold the fake to it.
			eventually(t, timeout, gvk.Kind+" PUT again", func() error {
				if requests("PUT", id) == before {
					return fmt.Errorf("no PUT yet")
				}
				return nil
			})
			if r, _ := armFake.Resource(id); changed(r) == nil {
				t.Fatalf("%s: the fixture says a PUT changes nothing, but the fake changed", gvk.Kind)
			}
			return
		}
		if !tags && other == nil {
			// Every value was refused: back to what the object was.
			eventually(t, timeout, gvk.Kind+" Ready as before", readyUnstructured(obj))
			return
		}
		refused := ""
		eventually(t, timeout, gvk.Kind+": the change in Resource Manager at "+id, func() error {
			got, ok := armFake.Resource(id)
			if !ok {
				return fmt.Errorf("%s is not there", id)
			}
			err := changed(got)
			if err == nil {
				return nil
			}
			if refused = refusedReason(obj.DeepCopy()); refused != "" && other != nil {
				return nil
			}
			return fmt.Errorf("%w; the object: %v", err, readyUnstructured(obj.DeepCopy())())
		})
		if refused == "" || changed(mustResource(id)) == nil {
			break
		}
		refusals = append(refusals, strings.Join(other.path, ".")+": "+refused)
	}
	eventually(t, timeout, gvk.Kind+" Ready after the change", readyUnstructured(obj))
	sent := writesTo(id)
	if sent == before {
		t.Fatalf("%s: the change is there, but nothing was written", gvk.Kind)
	}
	if other != nil && len(refusals) > 0 {
		refusedFirst(gvk.Group, gvk.Kind, refusals)
	}
	if fix.once {
		if n := requests("PUT", id); n != 1 {
			t.Fatalf("%s: %d PUTs after a change of the tags, want 1", gvk.Kind, n)
		}
		return
	}
	reconcileAgain(t, obj)
	checkResent(t, gvk, writesTo(id) != sent)
	if other != nil {
		driftPutBack(t, gvk, obj, id, other)
	}
}

// writesTo is how many requests wrote the resource: a PUT or PATCH of it, or a
// PATCH of its tags through the tags API.
func writesTo(id string) int {
	return requests("PUT", id) + requests("PATCH", id) + requests("PATCH", id+"/providers/Microsoft.Resources/tags/default")
}

func mustResource(id string) map[string]any {
	r, _ := armFake.Resource(id)
	return r
}

// required is whether name is in the schema's required list.
func required(s apiextensionsv1.JSONSchemaProps, name string) bool {
	for _, r := range s.Required {
		if r == name {
			return true
		}
	}
	return false
}

// deletable is whether Azure deletes the kind's resource (the spec has a
// DELETE).
func deletable(meta genruntime.ARMMetaObject) bool {
	for _, op := range meta.GetSupportedOperations() {
		if op == genruntime.ResourceOperationDelete {
			return true
		}
	}
	return false
}

// headOnly is whether Azure tells that the kind's resource is there (HEAD) and
// returns it neither on its own nor in a list.
func headOnly(meta genruntime.ARMMetaObject) bool {
	ops := meta.GetSupportedOperations()
	return slices.Contains(ops, genruntime.ResourceOperationHead) &&
		!slices.Contains(ops, genruntime.ResourceOperationGet) && !slices.Contains(ops, genruntime.ResourceOperationList)
}

// conformanceNamespace is a namespace name for a kind: "conf-", the
// group's first label and the kind in lower case, cut to fit (a resource
// group name is made from it); two groups have a VaultsPrivateEndpointConnection.
func conformanceNamespace(gvk schema.GroupVersionKind) string {
	ns := "conf-" + strings.SplitN(gvk.Group, ".", 2)[0] + "-" + strings.ToLower(gvk.Kind)
	if len(ns) > 55 {
		// Cut, with a hash of the whole name so two long kinds that share
		// a prefix (a Cosmos DB table and its throughput setting) differ.
		h := fnv.New32a()
		_, _ = h.Write([]byte(ns))
		ns = strings.TrimRight(ns[:46], "-") + fmt.Sprintf("-%08x", h.Sum32())
	}
	return strings.TrimRight(ns, "-")
}

// hasTagMap is whether the spec has tags as a map of strings (Log
// Analytics saved searches have a list of name and value pairs instead).
func hasTagMap(s apiextensionsv1.JSONSchemaProps) bool {
	tags, ok := s.Properties["tags"]
	return ok && tags.Type == "object" && tags.AdditionalProperties != nil &&
		tags.AdditionalProperties.Schema != nil && tags.AdditionalProperties.Schema.Type == "string"
}

// onceChange is a change of the spec the schema accepts, so that only a
// write-once rule refuses it: a field the object does not set, at the top or
// within one it does, or else another value of a free string it does.
func onceChange(c *conformanceContext, s apiextensionsv1.JSONSchemaProps, spec map[string]any) ([]string, any) {
	names := azureFields(s)
	for _, name := range names {
		if _, set := spec[name]; !set {
			return []string{name}, conformanceValue(c, name, s.Properties[name])
		}
	}
	for _, name := range names {
		if path, value := unsetField(c, s.Properties[name], spec[name]); path != nil {
			return append([]string{name}, path...), value
		}
	}
	for _, name := range names {
		if path := freeString(s.Properties[name], spec[name]); path != nil {
			return append([]string{name}, path...), "conformance-changed"
		}
	}
	return nil, nil
}

// azureFields are the spec's fields without those that have rules of their own
// (the owner, the name), may always change (the tags) or are not Azure's
// (operatorSpec).
func azureFields(s apiextensionsv1.JSONSchemaProps) []string {
	var names []string
	for _, name := range sortedNames(s.Properties) {
		if name != "owner" && name != "azureName" && name != "operatorSpec" && name != "tags" {
			names = append(names, name)
		}
	}
	return names
}

// unsetField is the path below s of a field that value, which the object has
// at s, does not set, and a value for it; or nil.
func unsetField(c *conformanceContext, s apiextensionsv1.JSONSchemaProps, value any) ([]string, any) {
	object, ok := value.(map[string]any)
	if !ok {
		return nil, nil
	}
	for _, name := range sortedNames(s.Properties) {
		if _, set := object[name]; !set {
			return []string{name}, conformanceValue(c, name, s.Properties[name])
		}
		if path, unset := unsetField(c, s.Properties[name], object[name]); path != nil {
			return append([]string{name}, path...), unset
		}
	}
	return nil, nil
}

// freeString is the path below s of a string that takes any value and that
// value, which the object has at s, sets; or nil.
func freeString(s apiextensionsv1.JSONSchemaProps, value any) []string {
	switch v := value.(type) {
	case string:
		if s.Type == "string" && len(s.Enum) == 0 && s.Pattern == "" && s.Format == "" && s.MaxLength == nil {
			return []string{}
		}
	case map[string]any:
		for _, name := range sortedNames(s.Properties) {
			if path := freeString(s.Properties[name], v[name]); path != nil {
				return append([]string{name}, path...)
			}
		}
	}
	return nil
}

func sortedNames(m map[string]apiextensionsv1.JSONSchemaProps) []string {
	names := make([]string, 0, len(m))
	for name := range m {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// testExists is whether test/e2e has a test function of that name.
func testExists(t *testing.T, name string) bool {
	t.Helper()
	files, err := filepath.Glob("*_test.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(raw), "\nfunc "+name+"(t *testing.T)") {
			return true
		}
	}
	return false
}

// conformanceOwner is the ARM ID of an owner for meta, added to the fake
// with its parents: the resource group for a resource in a resource group
// or an extension resource; for a child resource, the parent chain its ARM
// type names (Microsoft.Network/virtualHubs/routeTables is owned by
// .../providers/Microsoft.Network/virtualHubs/p1); none for a tenant
// resource at the top. A fixed pair of the path is no resource
// (generator/fixed-segments.txt): it is in the ID of an owner below it, and an
// owner is never the pair itself.
func conformanceOwner(t *testing.T, c *conformanceContext, meta genruntime.ARMMetaObject, fix conformanceFixture) string {
	t.Helper()
	parts := strings.Split(meta.GetType(), "/")
	namespace, types := parts[0], parts[1:]
	var root string
	switch meta.GetResourceScope() {
	case genruntime.ResourceScopeResourceGroup:
		root = c.resourceGroup
	case genruntime.ResourceScopeExtension:
		return c.resourceGroup
	case genruntime.ResourceScopeTenant:
		root = ""
	default:
		t.Fatalf("%s: scope %q is not handled here", meta.GetType(), meta.GetResourceScope())
	}
	fixed := map[string]string{}
	if provider, ok := meta.(genruntime.FixedSegmentsProvider); ok {
		for typ, name := range provider.FixedSegments() {
			fixed[strings.ToLower(typ)] = name
		}
	}
	owner, id := root, root+"/providers/"+namespace
	for i, typ := range types[:len(types)-1] {
		name, isFixed := fixed[strings.ToLower(typ)]
		if !isFixed {
			id += fmt.Sprintf("/%s/p%d", typ, i+1)
			armFake.AddResource(id)
			owner = id
			continue
		}
		if path, ok := strings.CutPrefix(name, "{"); ok {
			name = "none"
			if fix.spec != nil && slices.ContainsFunc(types[i+1:len(types)-1], func(below string) bool {
				_, pair := fixed[strings.ToLower(below)]
				return !pair
			}) {
				name, _, _ = unstructured.NestedString(fix.spec(c), strings.Split(strings.TrimSuffix(path, "}"), ".")...)
			}
		}
		id += "/" + typ + "/" + name
	}
	return owner
}

// conformanceValue is the smallest value the schema accepts for a
// required property.
func conformanceValue(c *conformanceContext, name string, s apiextensionsv1.JSONSchemaProps) any {
	switch s.Type {
	case "string":
		if len(s.Enum) > 0 {
			var v any
			_ = yaml.Unmarshal(s.Enum[0].Raw, &v)
			return v
		}
		lower := strings.ToLower(name)
		if s.Format == "date-time" || strings.Contains(lower, "date") || strings.Contains(lower, "time") {
			return "2030-01-01T00:00:00Z"
		}
		return conformanceString(s)
	case "integer", "number":
		if s.Minimum != nil && *s.Minimum > 1 {
			return int64(*s.Minimum)
		}
		return int64(1)
	case "boolean":
		return false
	case "array":
		if s.Items == nil || s.Items.Schema == nil {
			return []any{}
		}
		return []any{conformanceValue(c, name, *s.Items.Schema)}
	}
	// Free-form JSON (no type): a scalar, which survives the typed round
	// trip ({} came back empty on the reconciler's update and a required
	// field was refused).
	if s.Type == "" && len(s.Properties) == 0 {
		return "conformance"
	}
	// A map: one entry (an empty map is dropped as omitempty).
	if s.AdditionalProperties != nil && s.AdditionalProperties.Schema != nil && len(s.Properties) == 0 {
		return map[string]any{"conformance": conformanceValue(c, name, *s.AdditionalProperties.Schema)}
	}
	// An object.
	if _, ok := s.Properties["armId"]; ok {
		return armRef(c.ref)
	}
	if r, ok := s.Properties["reference"]; ok && len(s.Properties) == 1 {
		if _, ok := r.Properties["armId"]; ok {
			return embedRef(c.ref)
		}
	}
	if _, ok := s.Properties["key"]; ok && len(s.Properties) == 2 {
		if _, ok := s.Properties["name"]; ok {
			return map[string]any{"name": "conformance", "key": "value"}
		}
	}
	out := map[string]any{}
	for _, r := range s.Required {
		if p, ok := s.Properties[r]; ok {
			out[r] = conformanceValue(c, r, p)
		}
	}
	return out
}

// conformanceString is a string the schema's length and pattern accept.
func conformanceString(s apiextensionsv1.JSONSchemaProps) string {
	candidates := []string{"conformance", "c1", "00000000-0000-0000-0000-000000000001", "1", "10.0.0.0/24", "x", "conformance@example.com", "https://conformance.example", "00:00:5e:00:53:01", "10G", "US"}
	for _, v := range candidates {
		if s.MinLength != nil && int64(len(v)) < *s.MinLength {
			continue
		}
		if s.MaxLength != nil && int64(len(v)) > *s.MaxLength {
			continue
		}
		if s.Pattern != "" {
			re, err := regexp.Compile(s.Pattern)
			if err != nil || !re.MatchString(v) {
				continue
			}
		}
		return v
	}
	if s.MinLength != nil {
		return strings.Repeat("c", int(*s.MinLength))
	}
	return "conformance"
}

// merge copies src into dst, merging objects key by key.
func merge(dst, src map[string]any) {
	for k, v := range src {
		if sm, ok := v.(map[string]any); ok {
			if dm, ok := dst[k].(map[string]any); ok {
				merge(dm, sm)
				continue
			}
		}
		dst[k] = v
	}
}

// readyUnstructured is nil when obj's Ready condition is True for its
// current generation.
func readyUnstructured(obj *unstructured.Unstructured) func() error {
	return func() error {
		if err := k8s.Get(context.Background(), client.ObjectKeyFromObject(obj), obj); err != nil {
			return err
		}
		conds, _, _ := unstructured.NestedSlice(obj.Object, "status", "conditions")
		for _, raw := range conds {
			cond, _ := raw.(map[string]any)
			if cond["type"] != "Ready" {
				continue
			}
			gen, _ := cond["observedGeneration"].(int64)
			if cond["status"] == "True" && gen == obj.GetGeneration() {
				return nil
			}
			return fmt.Errorf("Ready=%v reason=%v: %v", cond["status"], cond["reason"], cond["message"])
		}
		return fmt.Errorf("no Ready condition yet")
	}
}
