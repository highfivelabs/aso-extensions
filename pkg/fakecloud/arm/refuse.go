// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package arm

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
)

// Refusal makes the fake refuse a PUT that changes one top-level property of
// an existing resource. The fake checks no immutability of its own, so this
// only stands in for a refusal a test chooses: the status and code say
// nothing about what Azure sends for that property.
type Refusal struct {
	Name     string // the resource's name, the last segment of its ARM ID
	Property string // a top-level property of the body, such as location
	Status   int
	Code     string
}

// ParseRefusal reads <name>:<property>:<status>:<code>.
func ParseRefusal(s string) (Refusal, error) {
	p := strings.Split(s, ":")
	if len(p) != 4 {
		return Refusal{}, fmt.Errorf("refusal %q: want <name>:<property>:<status>:<code>", s)
	}
	status, err := strconv.Atoi(p[2])
	if err != nil || status < 400 || status > 599 {
		return Refusal{}, fmt.Errorf("refusal %q: status must be 400 to 599", s)
	}
	return Refusal{Name: p[0], Property: p[1], Status: status, Code: p[3]}, nil
}

// Refuse wraps next (the fake) with the refusals. It reads the stored
// resource with a GET carrying the PUT's own credentials.
func Refuse(next http.Handler, refusals []Refusal) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			next.ServeHTTP(w, r)
			return
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			writeError(w, http.StatusBadRequest, "BadRequest", err.Error())
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		path := strings.TrimSuffix(r.URL.Path, "/")
		name := path[strings.LastIndex(path, "/")+1:]
		for _, f := range refusals {
			if f.Name != name {
				continue
			}
			get := r.Clone(r.Context())
			get.Method, get.Body, get.ContentLength = http.MethodGet, http.NoBody, 0
			rec := httptest.NewRecorder()
			next.ServeHTTP(rec, get)
			var was, want map[string]any
			if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &was) != nil || json.Unmarshal(body, &want) != nil {
				continue
			}
			if !reflect.DeepEqual(was[f.Property], want[f.Property]) {
				writeError(w, f.Status, f.Code, fmt.Sprintf("fake resource manager: refusing to change %s of %s", f.Property, name))
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
