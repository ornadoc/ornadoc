package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewDoc(t *testing.T) {
	t.Setenv("ORNA_CONFIG", "")
	dir := t.TempDir()
	for _, kind := range starterKinds {
		t.Run(kind, func(t *testing.T) {
			p := filepath.Join(dir, "q3-sales_"+kind)
			if err := newDoc(p, kind); err != nil {
				t.Fatal(err)
			}
			b, err := os.ReadFile(p + ".orna") // the extension is added
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(b), "title: Q3 sales "+kind+"\n") || strings.Contains(string(b), "__") {
				t.Errorf("placeholders not filled:\n%s", b)
			}
			var out bytes.Buffer
			if n := check([]string{p + ".orna"}, "", &out); n != 0 { // every starter is a valid document
				t.Errorf("starter does not check:\n%s", out.String())
			}
		})
	}

	p := write(t, dir, "mine.orna", "keep me")
	if err := newDoc(p, "doc"); err == nil {
		t.Error("overwrote an existing file")
	}
	if b, _ := os.ReadFile(p); string(b) != "keep me" {
		t.Error("existing file changed")
	}
	if err := newDoc(filepath.Join(dir, "x.orna"), "poster"); err == nil || !strings.Contains(err.Error(), "doc, slides, report") {
		t.Errorf("unknown type: %v", err)
	}
	if err := newDoc(filepath.Join(dir, "x.md"), "doc"); err != nil {
		t.Errorf(".md keeps its extension: %v", err)
	}
}

func TestTitleFromName(t *testing.T) {
	tests := map[string]string{
		"q3-report.orna":        "Q3 report",
		"dir/my_big   plan.md":  "My big plan",
		"weird:name#{{x}}.orna": "Weird name x",
		".orna":                 "Untitled",
		"überblick-2026.orna":   "Überblick 2026",
	}
	for in, want := range tests {
		if got := titleFromName(in); got != want {
			t.Errorf("titleFromName(%q) = %q, want %q", in, got, want)
		}
	}
}
