package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestE2EBuildReport(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "good.orna", "# Good\n")
	write(t, dir, "warn.orna", "[x](#gone)\n")
	write(t, dir, "lint.orna", "---\nlint:\n  broken-anchors: error\n---\n[x](#gone) [y](#lost)\n")
	write(t, dir, "lintdeck.orna", "---\nlayout: slides\nlint:\n  broken-anchors: error\n---\n[x](#gone)\n")
	write(t, dir, "bad.orna", "::: nope\n:::\n")
	for _, d := range []string{"site", "badsite"} {
		if err := os.Mkdir(filepath.Join(dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write(t, filepath.Join(dir, "site"), "index.orna", "[x](a.orna#gone) & <b>\n")
	write(t, filepath.Join(dir, "site"), "a.orna", "# A\n")
	write(t, filepath.Join(dir, "site"), "data.csv", "a,b\n")
	write(t, filepath.Join(dir, "badsite"), "a.orna", "::: nope\n:::\n")
	write(t, filepath.Join(dir, "badsite"), "b.orna", "::: nada\n:::\n")
	const gone = "but the page has no heading or id with that name"
	const goneThere = "but that page has no heading or id with that name"

	for _, tt := range []struct {
		name     string
		args     []string
		files    int
		warnings []string
		errors   []string // substrings, one per error
		output   string   // must exist only if the build succeeds
	}{
		{"document", []string{"good.orna", "--output", "g.html"}, 1, nil, nil, "g.html"},
		{"warning", []string{"warn.orna", "-o", "w.html"}, 1, []string{"warn.orna: link to #gone, " + gone}, nil, "w.html"},
		{"strict", []string{"warn.orna", "--strict", "-o", "s.html"}, 0, []string{"warn.orna: link to #gone, " + gone}, []string{"1 warning"}, "s.html"},
		{"lint errors", []string{"lint.orna", "-o", "l.html"}, 0, nil, []string{"lint.orna: link to #gone", "lint.orna: link to #lost"}, "l.html"},
		{"lint error in a deck", []string{"lintdeck.orna", "-editable", "-o", "l.pptx"}, 0, nil, []string{"lintdeck.orna: link to #gone"}, "l.pptx"},
		{"broken", []string{"bad.orna", "-o", "b.html"}, 0, nil, []string{"bad.orna: line 1: unknown block"}, "b.html"},
		{"site", []string{"./site", "--format", "html", "--output", "./dist"}, 3, []string{"index.orna: link to a.orna#gone, " + goneThere}, nil, "dist/index.html"},
		{"strict site", []string{"./site", "--strict", "--format", "html", "--output", "./dist2"}, 0, []string{"index.orna: link to a.orna#gone, " + goneThere}, []string{"1 warning"}, "dist2"},
		{"broken site", []string{"badsite", "-o", "dist3"}, 0, nil, []string{"a.orna: line 1", "b.orna: line 1"}, "dist3"},
		{"bad config", []string{"good.orna", "-config", "nope.yml"}, 0, nil, []string{"nope.yml: not a file"}, "good.html"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := orna(t, dir, "", append([]string{"build", "-json"}, tt.args...)...)
			var got struct {
				Success  *bool
				Files    int
				Warnings []string
				Errors   []string
			}
			dec := json.NewDecoder(strings.NewReader(r.stdout))
			dec.DisallowUnknownFields()
			if err := dec.Decode(&got); err != nil || got.Success == nil {
				t.Fatalf("not a report: %v\n%s%s", err, r.stdout, r.stderr)
			}
			ok := len(tt.errors) == 0
			if *got.Success != ok || (r.code == 0) != ok || got.Files != tt.files || len(got.Errors) != len(tt.errors) {
				t.Errorf("exit %d\n%s", r.code, r.stdout)
			}
			if got.Warnings == nil || got.Errors == nil {
				t.Error("empty lists must be [], not null")
			}
			if !slices.Equal(got.Warnings, tt.warnings) {
				t.Errorf("warnings %q, want %q", got.Warnings, tt.warnings)
			}
			for i, w := range tt.errors {
				if i < len(got.Errors) && !strings.Contains(got.Errors[i], w) {
					t.Errorf("error %q, want %q", got.Errors[i], w)
				}
			}
			if _, err := os.Stat(filepath.Join(dir, tt.output)); (err == nil) != ok {
				t.Errorf("%s: %v", tt.output, err)
			}
		})
	}
}

func TestE2ECheckLint(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, ".ornarc", "lint:\n  broken-anchors: error\n")
	write(t, dir, "a.orna", "[x](#gone)\n")
	if r := orna(t, dir, "", "check", "a.orna"); r.code != 1 || !strings.HasPrefix(r.stdout, "FAIL a.orna: link to #gone") || strings.Contains(r.stdout, "ok ") {
		t.Errorf("exit %d: %s", r.code, r.stdout)
	}
}

func TestE2EFormat(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "doc.orna", "# Doc\n")
	write(t, dir, "deck.orna", "---\nlayout: slides\n---\n# One\n")
	for _, tt := range []struct {
		args   []string
		code   int
		stdout string
		stderr string
	}{
		{[]string{"doc.orna", "--format", "html"}, 0, "", "wrote doc.html"},
		{[]string{"deck.orna", "--format", "pptx", "-editable"}, 0, "", "wrote deck.pptx"},
		{[]string{"doc.orna", "--format", "html", "-o", "page"}, 0, "", "wrote page"},
		{[]string{"-", "--format", "html"}, 0, "<h1 id=\"stdin\">", ""},
		{[]string{"doc.orna", "--format", "docx"}, 0, "", "wrote doc.docx"},
		{[]string{"doc.orna", "--format", "odt"}, 1, "", "use html, pdf, docx or pptx"},
		{[]string{"doc.orna", "--format", "pdf", "-o", "x.html"}, 1, "", "does not match"},
		{[]string{".", "--format", "pdf"}, 1, "", "website"},
		{[]string{"-", "--format", "pdf"}, 1, "", "add -o"},
		{[]string{"-", "-json"}, 1, "", "add -o"},
	} {
		r := orna(t, dir, "# Stdin\n", append([]string{"build"}, tt.args...)...)
		if r.code != tt.code || !strings.Contains(r.stdout, tt.stdout) || !strings.Contains(r.stderr, tt.stderr) {
			t.Errorf("%v: exit %d\nstdout: %.300q\nstderr: %.300q", tt.args, r.code, r.stdout, r.stderr)
		}
	}
}

// A second build of a folder renders only what changed, unless a flag or the config says otherwise.
func TestE2EIncrementalBuild(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "a.orna", "# A\n")
	write(t, dir, "b.orna", "# B\n")
	for _, step := range []struct {
		name, config string
		args         []string
		want         string
	}{
		{"first", "", nil, "\n"},
		{"second", "", nil, " (2 pages unchanged)\n"},
		{"flag", "", []string{"--rebuild-all"}, "\n"},
		{"after the flag", "", nil, " (2 pages unchanged)\n"},
		{"turned off", "Build:\n  incremental-build: false\n", nil, "\n"},
		{"turned on", "build:\n  incremental-build: true\n", nil, "\n"}, // the config changed
		{"still on", "build:\n  incremental-build: true\n", nil, " (2 pages unchanged)\n"},
	} {
		write(t, dir, ".ornarc", step.config)
		r := orna(t, dir, "", append([]string{"build", ".", "-o", "dist"}, step.args...)...)
		if r.code != 0 || !strings.HasSuffix(r.stderr, "dist"+step.want) {
			t.Errorf("%s: exit %d: %q, want %q at the end", step.name, r.code, r.stderr, step.want)
		}
	}
}

func TestPruneCaches(t *testing.T) {
	dir := t.TempDir()
	for name, age := range map[string]time.Duration{"gone": cacheAge + time.Hour, ".tmp-1": cacheAge + time.Hour, "used": cacheAge - time.Hour} {
		write(t, dir, name, "x")
		at := time.Now().Add(-age)
		if err := os.Chtimes(filepath.Join(dir, name), at, at); err != nil {
			t.Fatal(err)
		}
	}
	pruneCaches(dir)
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 1 || files[0].Name() != "used" {
		t.Errorf("left %v, %v, want only the cache that is in use", files, err)
	}
	pruneCaches(filepath.Join(dir, "missing")) // the first build
}
