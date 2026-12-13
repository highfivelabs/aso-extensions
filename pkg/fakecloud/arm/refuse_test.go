// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package arm

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestParseRefusal(t *testing.T) {
	got, err := ParseRefusal("acct:location:409:InvalidResourceLocation")
	want := Refusal{Name: "acct", Property: "location", Status: 409, Code: "InvalidResourceLocation"}
	if err != nil || got != want {
		t.Fatalf("got %+v, %v; want %+v", got, err, want)
	}
	for _, bad := range []string{"acct:location:409", "acct:location:200:OK", "acct:location:no:Code"} {
		if _, err := ParseRefusal(bad); err == nil {
			t.Errorf("ParseRefusal(%q): want an error", bad)
		}
	}
}

func TestRefuse(t *testing.T) {
	stored := `{"location":"eastus","kind":"StorageV2"}`
	puts := 0
	fake := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPut:
			puts++
		case strings.HasSuffix(r.URL.Path, "/absent"):
			w.WriteHeader(http.StatusNotFound)
		default:
			_, _ = w.Write([]byte(stored))
		}
	})
	h := Refuse(fake, []Refusal{
		{Name: "acct", Property: "location", Status: 409, Code: "InvalidResourceLocation"},
		{Name: "absent", Property: "location", Status: 409, Code: "InvalidResourceLocation"},
	})
	put := func(name, body string) int {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodPut, "/subscriptions/s/resourceGroups/g/providers/P/t/"+name, strings.NewReader(body)))
		return w.Code
	}
	for _, c := range []struct {
		what, name, body string
		status           int
	}{
		{"the property unchanged", "acct", `{"location":"eastus","kind":"BlobStorage"}`, http.StatusOK},
		{"the property changed", "acct", `{"location":"westus2"}`, http.StatusConflict},
		{"a create", "absent", `{"location":"westus2"}`, http.StatusOK},
		{"a resource with no refusal", "other", `{"location":"westus2"}`, http.StatusOK},
	} {
		if got := put(c.name, c.body); got != c.status {
			t.Errorf("%s: status %d, want %d", c.what, got, c.status)
		}
	}
	if puts != 3 {
		t.Errorf("the fake saw %d PUTs, want 3 (a refused PUT never reaches it)", puts)
	}
}
