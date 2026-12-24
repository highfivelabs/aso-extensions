// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package arm

import (
	"net/http"
	"reflect"
	"testing"
)

// The tag API merges, deletes by name and value, and replaces, whatever the
// case of a name, and refuses a body with anything else in it.
func TestTagsAPI(t *testing.T) {
	a := New(func(string) bool { return true })
	id := "/subscriptions/s/resourceGroups/rg/providers/Microsoft.HDInsight/clusters/c"
	a.AddResource(id)
	a.SetTag(id, "Team", "a")
	a.SetTag(id, "policy", "kept")
	tags := func() any { r, _ := a.Resource(id); return r["tags"] }
	for _, c := range []struct {
		body string
		code int
		want map[string]any
	}{
		{`{"operation":"Merge","properties":{"tags":{"team":"b","env":"dev"}}}`, 200, map[string]any{"Team": "b", "policy": "kept", "env": "dev"}},
		{`{"operation":"Delete","properties":{"tags":{"env":"another"}}}`, 200, map[string]any{"Team": "b", "policy": "kept", "env": "dev"}},
		{`{"operation":"Delete","properties":{"tags":{"env":"dev"}}}`, 200, map[string]any{"Team": "b", "policy": "kept"}},
		{`{"operation":"Merge","tags":{"slot":"a"},"properties":{"tags":{}}}`, 400, map[string]any{"Team": "b", "policy": "kept"}},
		{`{"operation":"Replace","properties":{"tags":{"only":"one"}}}`, 200, map[string]any{"only": "one"}},
	} {
		code, body := do(t, a, http.MethodPatch, id+"/providers/Microsoft.Resources/tags/default", c.body)
		if code != c.code || !reflect.DeepEqual(tags(), any(c.want)) {
			t.Fatalf("%s: %d %v, tags %v, want %d %v", c.body, code, body, tags(), c.code, c.want)
		}
	}
}
