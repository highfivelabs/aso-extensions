// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package drift

import (
	"encoding/json"
	"reflect"
	"testing"
)

func object(t *testing.T, s string) map[string]any {
	t.Helper()
	out := map[string]any{}
	if err := json.Unmarshal([]byte(s), &out); err != nil {
		t.Fatalf("%s: %v", s, err)
	}
	return out
}

// Only what the PUT body sets is compared; what Azure adds (read-only
// properties, defaults, systemData) is no difference.
func TestCompare(t *testing.T) {
	for _, c := range []struct {
		name, body, live string
		want             []string
	}{
		{"same", `{"name":"a","location":"westus","properties":{"n":1,"s":"x"}}`,
			`{"id":"/x","name":"a","type":"T","location":"westus","properties":{"n":1,"s":"x","provisioningState":"Succeeded"},"systemData":{}}`, nil},
		{"a scalar differs", `{"properties":{"n":1,"s":"x"}}`, `{"properties":{"n":2,"s":"x"}}`, []string{"properties.n"}},
		{"a field Azure does not return", `{"properties":{"password":"p"}}`, `{"properties":{}}`, []string{"properties.password"}},
		{"a type differs", `{"properties":{"n":"1"}}`, `{"properties":{"n":1}}`, []string{"properties.n"}},
		{"an object Azure does not return", `{"properties":{"a":{"b":true}}}`, `{"properties":{}}`, []string{"properties.a.b"}},
		{"an empty object sets nothing", `{"properties":{}}`, `{}`, nil},
		{"null sets nothing", `{"properties":{"n":null}}`, `{"properties":{"n":3}}`, nil},
		{"an empty list is no list", `{"properties":{"l":[]}}`, `{"properties":{}}`, nil},
		{"an empty list against a list", `{"properties":{"l":[]}}`, `{"properties":{"l":["a"]}}`, []string{"properties.l"}},
		{"a list of another length", `{"properties":{"l":["a"]}}`, `{"properties":{"l":["a","b"]}}`, []string{"properties.l"}},
		{"a list element differs", `{"properties":{"l":["a","b"]}}`, `{"properties":{"l":["a","c"]}}`, []string{"properties.l[1]"}},
		{"list elements compared as bodies", `{"properties":{"l":[{"name":"x","port":1}]}}`,
			`{"properties":{"l":[{"name":"x","port":1,"etag":"e"}]}}`, nil},
		{"a list element's field differs", `{"properties":{"l":[{"name":"x","port":1}]}}`,
			`{"properties":{"l":[{"name":"x","port":2}]}}`, []string{"properties.l[0].port"}},
		{"tags compared key by key", `{"tags":{"a":"1"}}`, `{"tags":{"a":"1","b":"2"}}`, nil},
		{"a tag differs", `{"tags":{"a":"1"}}`, `{"tags":{"a":"2"}}`, []string{"tags.a"}},
		{"location as Azure writes it", `{"location":"West US 2"}`, `{"location":"westus2"}`, nil},
		{"another location", `{"location":"westus"}`, `{"location":"eastus"}`, []string{"location"}},
		{"ARM IDs ignore case", `{"properties":{"subnet":{"id":"/subscriptions/s/resourceGroups/RG/providers/Microsoft.Network/virtualNetworks/v/subnets/a"}}}`,
			`{"properties":{"subnet":{"id":"/subscriptions/s/resourcegroups/rg/providers/Microsoft.Network/virtualNetworks/v/subnets/a"}}}`, nil},
		{"another ARM ID", `{"properties":{"subnet":{"id":"/subscriptions/s/resourceGroups/rg/providers/Microsoft.Network/virtualNetworks/v/subnets/a"}}}`,
			`{"properties":{"subnet":{"id":"/subscriptions/s/resourceGroups/rg/providers/Microsoft.Network/virtualNetworks/v/subnets/b"}}}`, []string{"properties.subnet.id"}},
		{"other strings keep their case", `{"properties":{"mode":"Enabled"}}`, `{"properties":{"mode":"enabled"}}`, []string{"properties.mode"}},
		{"the name is the URL's", `{"name":"a"}`, `{"name":"parent/a"}`, nil},
		{"a flat body is the properties", `{"name":"default","blocked":true}`, `{"name":"default","properties":{"blocked":true}}`, nil},
		{"a flat body differs", `{"blocked":true}`, `{"properties":{"blocked":false}}`, []string{"properties.blocked"}},
		{"a flat body sets what live lost", `{"blocked":true,"mode":"a"}`, `{"properties":{"blocked":true}}`, []string{"properties.mode"}},
		{"a flat body's nested value", `{"scope":{"id":"a"}}`, `{"properties":{"scope":{"id":"b"}}}`, []string{"properties.scope.id"}},
		{"a body live holds a key of is not flat", `{"location":"x","sku":"s"}`, `{"location":"x","properties":{"sku":"s"}}`, []string{"sku"}},
		{"a body with tags is not flat", `{"tags":{"a":"1"}}`, `{"properties":{"tags":{"a":"1"}}}`, []string{"tags.a"}},
		{"a body with properties is not flat", `{"mode":"a","properties":{}}`, `{"properties":{"mode":"a"}}`, []string{"mode"}},
		{"paths sorted", `{"tags":{"b":"1","a":"1"},"location":"x"}`, `{"tags":{"b":"2","a":"2"},"location":"y"}`, []string{"location", "tags.a", "tags.b"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := Compare(object(t, c.body), object(t, c.live))
			if !reflect.DeepEqual(got, c.want) {
				t.Fatalf("Compare = %q, want %q", got, c.want)
			}
		})
	}
}

// Summary names the first fields and how many more there are.
func TestSummary(t *testing.T) {
	if got := Summary([]string{"a", "b"}, 5); got != "a, b" {
		t.Fatalf("Summary = %q", got)
	}
	if got := Summary([]string{"a", "b", "c", "d"}, 2); got != "a, b and 2 more" {
		t.Fatalf("Summary = %q", got)
	}
}
