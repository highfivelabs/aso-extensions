// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

// Package crds holds checks over every CRD this repository ships.
package crds

import (
	"bufio"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"sigs.k8s.io/yaml"
)

const (
	crdDir    = "../../config/crds"
	allowList = "status-names.txt"
)

type jsonSchema = apiextensionsv1.JSONSchemaProps

// credentialName is a property name that says its value is a credential.
var credentialName = regexp.MustCompile(`(?i)(password|passphrase|connectionstrings?|sharedaccesskey|accountkey|accesskey|privatekey|secretkey|clientsecret|sas(token|uri|url|key)|apikey|instrumentationkey|validationkey|decryptionkey)$|sas(key|token)`)

// credentialText is a description that says the value is a shared access
// signature, or a link with one.
var credentialText = regexp.MustCompile(`(?i)\bSAS (key|token|ur[il])\b|shared access signature`)

// protectedName is a property that Azure itself calls protected, an extension's
// settings or a script's parameters, whatever its type.
var protectedName = regexp.MustCompile(`(?i)protected(settings|parameters)$`)

// A user may read an object without the right to read Secrets, so no status
// shows a value that the spec takes from a Secret, nor one whose name or
// description says it is a credential. One that only looks like one is in
// status-names.txt.
func TestStatusHoldsNoCredential(t *testing.T) {
	allowed := readAllowList(t)
	files, err := filepath.Glob(filepath.Join(crdDir, "*.yaml"))
	if err != nil || len(files) < 100 {
		t.Fatalf("%d CRD files in %s (%v)", len(files), crdDir, err)
	}
	used := map[string]bool{}
	for _, file := range files {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		crd := &apiextensionsv1.CustomResourceDefinition{}
		if err := yaml.Unmarshal(raw, crd); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		if crd.Kind != "CustomResourceDefinition" {
			continue // kustomization.yaml
		}
		for _, v := range crd.Spec.Versions {
			if v.Schema == nil || v.Schema.OpenAPIV3Schema == nil {
				continue
			}
			root := v.Schema.OpenAPIV3Schema.Properties
			spec, status := root["spec"], root["status"]
			for _, path := range credentials(&spec, &status, "") {
				id := crd.Spec.Group + "/" + crd.Spec.Names.Kind + " " + path
				if _, ok := allowed[id]; ok {
					used[id] = true
					continue
				}
				t.Errorf("%s (%s): the status shows it; remove it with a rule on its _STATUS type in generator/azure-arm/, or add it to test/crds/%s with the reason it is no credential", id, v.Name, allowList)
			}
		}
	}
	for id := range allowed {
		if !used[id] {
			t.Errorf("%s: %s is listed and no longer needed", allowList, id)
		}
	}
}

// The check finds what it is for: a value the spec reads from a Secret
// (always, or by a FromSecret twin), in a list or a map too, and a telling name
// or description.
func TestCredentialsFindsEachForm(t *testing.T) {
	str := jsonSchema{Type: "string"}
	secret := jsonSchema{Type: "object", Properties: map[string]jsonSchema{
		"name": {Type: "string", Description: "Name is the name of the Kubernetes secret being referenced."},
		"key":  str,
	}}
	list := func(p map[string]jsonSchema) jsonSchema {
		return jsonSchema{Type: "array", Items: &apiextensionsv1.JSONSchemaPropsOrArray{Schema: &jsonSchema{Type: "object", Properties: p}}}
	}
	stringMap := jsonSchema{Type: "object", AdditionalProperties: &apiextensionsv1.JSONSchemaPropsOrBool{Schema: &str}}
	spec := jsonSchema{Properties: map[string]jsonSchema{
		"token":             secret,
		"headers":           stringMap,
		"headersFromSecret": secret,
		"items":             list(map[string]jsonSchema{"value": secret}),
		"location":          str,
	}}
	status := jsonSchema{Properties: map[string]jsonSchema{
		"token":               str,
		"headers":             stringMap,
		"items":               list(map[string]jsonSchema{"value": str}),
		"location":            str,
		"adminPassword":       str,
		"sasKeyForLabel":      str,
		"scriptLink":          {Type: "string", Description: "A storage blob with SAS URI, or a public one."},
		"protectedSettings":   {},
		"protectedParameters": list(map[string]jsonSchema{"name": str, "value": str}),
	}}
	got := strings.Join(credentials(&spec, &status, ""), " ")
	if want := "adminPassword headers items[].value protectedParameters protectedSettings sasKeyForLabel scriptLink token"; got != want {
		t.Fatalf("found %q, want %q", got, want)
	}
}

// credentials lists the status properties below path that hold a credential.
func credentials(spec, status *jsonSchema, path string) []string {
	var found []string
	for name, st := range status.Properties {
		if path == "" && name == "conditions" {
			continue
		}
		at := path + name
		sp := spec.Properties[name]
		_, twin := spec.Properties[name+"FromSecret"]
		if protectedName.MatchString(name) || holdsText(&st) && (twin || isSecretReference(&sp) || credentialName.MatchString(name) || credentialText.MatchString(st.Description)) {
			found = append(found, at)
			continue
		}
		found = append(found, credentials(&sp, &st, at+".")...)
		if st.Items != nil && st.Items.Schema != nil {
			found = append(found, credentials(itemsOf(&sp), st.Items.Schema, at+"[].")...)
		}
		if st.AdditionalProperties != nil && st.AdditionalProperties.Schema != nil {
			found = append(found, credentials(valuesOf(&sp), st.AdditionalProperties.Schema, at+"{}.")...)
		}
	}
	sort.Strings(found)
	return found
}

// holdsText says whether s is a string, or a list or map of strings.
func holdsText(s *jsonSchema) bool {
	switch {
	case s.Type == "string":
		return true
	case s.Items != nil && s.Items.Schema != nil:
		return s.Items.Schema.Type == "string"
	case s.AdditionalProperties != nil && s.AdditionalProperties.Schema != nil:
		return s.AdditionalProperties.Schema.Type == "string"
	}
	return false
}

// isSecretReference says whether s names a Kubernetes Secret, or a key of one.
func isSecretReference(s *jsonSchema) bool {
	name, ok := s.Properties["name"]
	if !ok || !strings.Contains(strings.ToLower(name.Description), "secret") {
		return false
	}
	for p := range s.Properties {
		if p != "name" && p != "key" {
			return false
		}
	}
	return true
}

func itemsOf(s *jsonSchema) *jsonSchema {
	if s.Items != nil && s.Items.Schema != nil {
		return s.Items.Schema
	}
	return &jsonSchema{}
}

func valuesOf(s *jsonSchema) *jsonSchema {
	if s.AdditionalProperties != nil && s.AdditionalProperties.Schema != nil {
		return s.AdditionalProperties.Schema
	}
	return &jsonSchema{}
}

// readAllowList reads "group/Kind path: reason" lines.
func readAllowList(t *testing.T) map[string]string {
	t.Helper()
	f, err := os.Open(allowList)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	out := map[string]string{}
	for s := bufio.NewScanner(f); s.Scan(); {
		line := strings.TrimSpace(s.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		id, reason, ok := strings.Cut(line, ": ")
		if !ok || strings.TrimSpace(reason) == "" {
			t.Fatalf("%s: %q has no reason", allowList, line)
		}
		out[id] = reason
	}
	return out
}
