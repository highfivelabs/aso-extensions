// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package controllers

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	rbacv1 "k8s.io/api/rbac/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/util/yaml"
)

// asoSuffix ends every API group of Azure Service Operator's. Ours end in
// azure.hfl.dev.
const asoSuffix = ".azure.com"

// asoTag is an owner or reference field naming a kind of ASO's.
var asoTag = regexp.MustCompile(`group:"([a-z0-9.]+\.azure\.com)"[^\x60]*?kind:"(\w+)"`)

// asoTargets is every kind of ASO's the manager may read: the owner types it
// starts informers for, which are the only ones its cache can read, and any
// kind an owner or reference field of ours names.
func asoTargets(t *testing.T) map[schema.GroupKind]string {
	t.Helper()
	targets := map[schema.GroupKind]string{}
	scheme := CreateScheme()
	for _, st := range OwnerTypes() {
		targets[gvkOf(t, st.Obj, scheme).GroupKind()] = "OwnerTypes " + st.Name
	}
	err := filepath.WalkDir("../../apis", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, m := range asoTag.FindAllStringSubmatch(string(src), -1) {
			targets[schema.GroupKind{Group: m[1], Kind: m[2]}] = path
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return targets
}

// shippedRoles is every ClusterRole and Role under config, by name.
func shippedRoles(t *testing.T) map[string]rbacv1.ClusterRole {
	t.Helper()
	roles := map[string]rbacv1.ClusterRole{}
	err := filepath.WalkDir("../../config", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			if d != nil && d.Name() == "crds" {
				return filepath.SkipDir
			}
			return err
		}
		if !strings.HasSuffix(path, ".yaml") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		dec := yaml.NewYAMLOrJSONDecoder(bytes.NewReader(data), 4096)
		for {
			var r rbacv1.ClusterRole
			err := dec.Decode(&r)
			if errors.Is(err, io.EOF) {
				return nil
			} else if err != nil {
				t.Fatalf("%s: %v", path, err)
			}
			// A Role is kept under its own name, so its writes are checked too.
			switch {
			case r.Kind == "ClusterRole" && len(r.Rules) > 0:
				roles[r.Name] = r
			case r.Kind == "Role" && len(r.Rules) > 0:
				roles["Role "+r.Name] = r
			}
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	return roles
}

// asoResource is a kind's resource name, as ASO's CRDs spell it.
func asoResource(kind string) string {
	k := strings.ToLower(kind)
	switch {
	case k == "redis":
		return k
	case strings.HasSuffix(k, "y") && !strings.ContainsAny(k[len(k)-2:len(k)-1], "aeiou"):
		return strings.TrimSuffix(k, "y") + "ies"
	case strings.HasSuffix(k, "s"):
		return k + "es"
	}
	return k + "s"
}

// Every kind of ASO's the manager may read is one its role (the manager role)
// lets it get, list and watch: envtest has no RBAC, so a missing grant is a
// 403 that only a real install shows, and the cache behind an owner read
// lists and watches.
func TestManagerRoleReadsEveryASOKind(t *testing.T) {
	role, ok := shippedRoles(t)["manager"]
	if !ok {
		t.Fatal("no ClusterRole manager under config")
	}
	for gk, where := range asoTargets(t) {
		resource := asoResource(gk.Kind)
		for _, verb := range []string{"get", "list", "watch"} {
			if !slices.ContainsFunc(role.Rules, func(rule rbacv1.PolicyRule) bool {
				return len(rule.ResourceNames) == 0 && slices.Contains(rule.APIGroups, gk.Group) && slices.Contains(rule.Resources, resource) && slices.Contains(rule.Verbs, verb)
			}) {
				t.Errorf("ClusterRole manager cannot %s %s.%s (%s)", verb, resource, gk.Group, where)
			}
		}
	}
}

// No role writes anything of ASO's, names every group, or reads every kind
// of one, but aso-owner-reader, which got get on every ASO kind before this
// test was written.
func TestRolesNeverWriteASOKinds(t *testing.T) {
	for name, role := range shippedRoles(t) {
		for _, rule := range role.Rules {
			if !slices.ContainsFunc(rule.APIGroups, func(g string) bool { return g == "*" || strings.HasSuffix(g, asoSuffix) }) {
				continue
			}
			ownerReader := name == "aso-owner-reader" && slices.Equal(rule.Verbs, []string{"get"}) && !slices.Contains(rule.APIGroups, "*")
			if !ownerReader && (slices.Contains(rule.APIGroups, "*") || slices.Contains(rule.Resources, "*")) {
				t.Errorf("ClusterRole %s names every group or resource: %v %v %v", name, rule.APIGroups, rule.Resources, rule.Verbs)
			}
			for _, verb := range rule.Verbs {
				if verb != "get" && verb != "list" && verb != "watch" {
					t.Errorf("ClusterRole %s grants %s on %v %v: ASO's kinds are only read", name, verb, rule.APIGroups, rule.Resources)
				}
			}
		}
	}
}
