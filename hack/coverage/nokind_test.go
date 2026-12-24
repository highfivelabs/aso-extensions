// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"path/filepath"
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

// Two blocks of one file that change in one run are both written, and a file
// none of whose blocks change is not among the edits.
func TestEditBlocks(t *testing.T) {
	root := t.TempDir()
	for f, text := range map[string]string{"a.md": "<1>\nold\n</1>\nby hand\n<2>\nold\n</2>\n", "b.md": "<1>\nsame\n</1>\n"} {
		if err := os.WriteFile(filepath.Join(root, f), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	same, err := replaceBetween([]byte("<1>\nsame\n</1>\n"), "<1>", "</1>", "same\n")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "b.md"), same, 0o600); err != nil {
		t.Fatal(err)
	}
	edits, err := editBlocks(root, []block{
		{"a.md", "<1>", "</1>", "first\n"}, {"b.md", "<1>", "</1>", "same\n"}, {"a.md", "<2>", "</2>", "second\n"},
	})
	if err != nil {
		t.Fatal(err)
	}
	got := string(edits["a.md"])
	if len(edits) != 1 || !strings.Contains(got, "first") || !strings.Contains(got, "second") || !strings.Contains(got, "by hand") || strings.Contains(got, "old") {
		t.Errorf("edits %q", edits)
	}
}

func TestCannotBeAKind(t *testing.T) {
	for note, want := range map[string]bool{"no kind: retired": true, "open: a fix": false} {
		if got := cannotBeAKind(&ResRow{Notes: []string{"spec_api=1", note}}); got != want {
			t.Errorf("%s: %v", note, got)
		}
	}
}
