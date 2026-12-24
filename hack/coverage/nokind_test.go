// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"
)

func noKindRows() []*ResRow {
	return []*ResRow{
		{Resource: "Microsoft.A/gone"},
		{Resource: "Microsoft.A/later"},
		{Resource: "Microsoft.A/new"},
		{Resource: "Microsoft.A/served", OursKinds: []string{"a.azure.hfl.dev/Served"}},
		{Service: "Microsoft.B", Resource: "Microsoft.B/one"},
		{Service: "Microsoft.B", Resource: "Microsoft.B/two"},
	}
}

func TestNoKind(t *testing.T) {
	rows := noKindRows()
	n, err := parseNoKind([]byte("noKind:\n- why: retired; gone\n  types: [microsoft.a/Gone]\n- why: an example\n  types: [Microsoft.B/*]\nopen:\n  Microsoft.A/later: a fix\n"), rows)
	if err != nil {
		t.Fatal(err)
	}
	n.note(rows)
	for i, want := range []string{"no kind: retired, gone", "open: a fix", "", "", "no kind: an example", "no kind: an example"} {
		if got := strings.Join(rows[i].Notes, "; "); got != want {
			t.Errorf("%s: notes %q, want %q", rows[i].Resource, got, want)
		}
	}
	got := n.block(rows)
	for _, want := range []string{
		"3 of the resources no kind covers cannot be a kind of their own, and 2 could be one.",
		"| retired; gone | `Microsoft.A/gone` |",
		"| an example | `Microsoft.B` (all 2) |",
		"**Open.** `Microsoft.A/later` (a fix), `Microsoft.A/new`.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the block lacks %q:\n%s", want, got)
		}
	}
}

func TestNoKindRefuses(t *testing.T) {
	for text, want := range map[string]string{
		"noKind:\n- why: retired\n  types: [Microsoft.A/served]\n":                           "has a kind",
		"noKind:\n- why: retired\n  types: [Microsoft.A/unknown]\n":                          "is not a resource",
		"noKind:\n- why: ''\n  types: [Microsoft.A/gone]\n":                                  "has no reason",
		"noKind:\n- why: retired\n":                                                          "names no types",
		"noKind:\n- why: x\n  types: [Microsoft.A/gone]\nopen:\n  Microsoft.A/gone: later\n": "listed twice",
		"noKind:\n- why: x\n  types: [Microsoft.C/*]\n":                                      "names no service",
		"nokind: []\n": "nokind",
	} {
		if _, err := parseNoKind([]byte(text), noKindRows()); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, want an error with %q", text, err, want)
		}
	}
}
