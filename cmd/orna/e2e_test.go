package main

// End-to-end tests: they build the real orna binary and run it the way a user
// does, comparing the output with the expected files in testdata/e2e.
// After an intended change in the output, refresh those files with
//
//	go test ./cmd/orna -run E2E -update
//
// and review the diff before committing it.

import (
	"archive/zip"
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var update = flag.Bool("update", false, "rewrite the expected files in testdata/e2e")

const e2eData = "testdata/e2e"

var (
	ornaBin   string // built once by TestMain
	cacheHome string // where the binary keeps its build caches
)

func TestMain(m *testing.M) {
	flag.Parse()
	dir, err := os.MkdirTemp("", "orna-e2e")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	ornaBin, cacheHome = filepath.Join(dir, "orna"), filepath.Join(dir, "cache")
	if out, err := exec.Command("go", "build", "-o", ornaBin, ".").CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "build orna: %v\n%s", err, out)
		os.Exit(1)
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

type result struct {
	stdout, stderr string
	code           int
}

// orna runs the binary in dir with stdin, isolated from the user's plugins and config.
func orna(t *testing.T, dir, stdin string, args ...string) result {
	t.Helper()
	cmd := exec.Command(ornaBin, args...)
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(stdin)
	cmd.Env = append(os.Environ(), "ORNA_CONFIG=", "ORNA_PLUGINS="+filepath.Join(t.TempDir(), "plugins"), "XDG_CACHE_HOME="+cacheHome)
	if p := os.Getenv("E2E_PLUGINS"); p != "" {
		cmd.Env = append(cmd.Env, "ORNA_PLUGINS="+p)
	}
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatalf("run orna %v: %v", args, err)
	}
	return result{out.String(), errb.String(), cmd.ProcessState.ExitCode()}
}

// golden compares got with the expected file, or rewrites it with -update.
func golden(t *testing.T, want string, got []byte) {
	t.Helper()
	if *update {
		if err := os.MkdirAll(filepath.Dir(want), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(want, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	exp, err := os.ReadFile(want)
	if err != nil {
		t.Fatalf("%v (run with -update to create it)", err)
	}
	if bytes.Equal(exp, got) {
		return
	}
	el, gl := strings.Split(string(exp), "\n"), strings.Split(string(got), "\n")
	for i := 0; i < len(el) || i < len(gl); i++ {
		var e, g string
		if i < len(el) {
			e = el[i]
		}
		if i < len(gl) {
			g = gl[i]
		}
		if e != g {
			t.Fatalf("%s differs at line %d:\nwant: %.300q\ngot:  %.300q\n(run with -update if the change is intended)", want, i+1, e, g)
		}
	}
}

// TestE2EGoldenDocs builds every page in testdata/e2e/docs and ornarc and
// compares it with the .html next to it.
func TestE2EGoldenDocs(t *testing.T) {
	var pages []string
	for _, dir := range []string{"docs", "ornarc"} {
		filepath.WalkDir(filepath.Join(e2eData, dir), func(p string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() && filepath.Ext(p) == ".orna" && !strings.HasPrefix(d.Name(), "_") {
				pages = append(pages, p)
			}
			return err
		})
	}
	if len(pages) < 7 {
		t.Fatalf("found only %d pages: %v", len(pages), pages)
	}
	for _, page := range pages {
		t.Run(page, func(t *testing.T) {
			out := filepath.Join(t.TempDir(), "out.html")
			r := orna(t, ".", "", "build", page, "-o", out)
			if r.code != 0 || !strings.Contains(r.stderr, "wrote "+out) {
				t.Fatalf("exit %d: %s", r.code, r.stderr)
			}
			got, err := os.ReadFile(out)
			if err != nil {
				t.Fatal(err)
			}
			golden(t, strings.TrimSuffix(page, ".orna")+".html", got)
		})
	}
}

// TestE2EGoldenSite builds testdata/e2e/site and compares every output file
// with testdata/e2e/site.golden, including that no file is missing or extra.
func TestE2EGoldenSite(t *testing.T) {
	dist := filepath.Join(t.TempDir(), "dist")
	r := orna(t, ".", "", "build", filepath.Join(e2eData, "site"), "-o", dist)
	if r.code != 0 {
		t.Fatalf("exit %d: %s", r.code, r.stderr)
	}
	want := filepath.Join(e2eData, "site.golden")
	if *update {
		os.RemoveAll(want)
	}
	got := map[string]bool{}
	filepath.WalkDir(dist, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(dist, p)
		if rel == ".orna-files" { // holds a hash of the source folder's path
			return nil
		}
		got[rel] = true
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		golden(t, filepath.Join(want, rel), data)
		return nil
	})
	filepath.WalkDir(want, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if rel, _ := filepath.Rel(want, p); !got[rel] {
				t.Errorf("site build no longer writes %s", rel)
			}
		}
		return err
	})
	for _, f := range []string{"index.html", "docs/guide.html", "docs/raw.csv", "_orna/search-index.js"} {
		if !got[filepath.FromSlash(f)] {
			t.Errorf("missing %s in %v", f, got)
		}
	}
	if got["_nav.html"] {
		t.Error("partial _nav.orna was published")
	}
}

// TestE2EStdin checks that stdin gives the same page as the file, with -base
// resolving the include, and prints it to stdout.
func TestE2EStdin(t *testing.T) {
	docs := filepath.Join(e2eData, "docs")
	src, err := os.ReadFile(filepath.Join(docs, "include.orna"))
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(filepath.Join(docs, "include.html"))
	if err != nil {
		t.Skip("expected file not created yet: run with -update")
	}
	// stdin has no file name, so no page id; otherwise the page is the same
	want = bytes.Replace(want, []byte(`<main id="page-include" class=`), []byte(`<main class=`), 1)
	r := orna(t, ".", string(src), "build", "-", "-base", docs)
	if r.code != 0 || r.stdout != string(want) {
		t.Fatalf("exit %d, stdout differs from include.html: %s", r.code, r.stderr)
	}
	if r = orna(t, ".", string(src), "build", "-"); r.code != 1 || !strings.Contains(r.stderr, "_part.orna") {
		t.Errorf("without -base the include must fail: %d %s", r.code, r.stderr)
	}
}

func TestE2ECLI(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "good.orna", "# Good\n")
	write(t, dir, "bad.orna", "# Bad\n\n::: nope\n:::\n")
	write(t, dir, "brand.yml", "theme:\n  accent: \"#abcdef\"\n")
	write(t, dir, "_nav.orna", "ROOTNAV\n")
	os.MkdirAll(filepath.Join(dir, "sub"), 0o755)
	write(t, filepath.Join(dir, "sub"), "page.orna", "::: include file:/_nav.orna\n")
	write(t, dir, "deck.orna", "---\nlayout: slides\n---\n# One\n\n---\n\n## Two\n")

	tests := []struct {
		name   string
		args   []string
		code   int
		stdout string
		stderr string
	}{
		{"version", []string{"version"}, 0, "orna ", ""},
		{"no args", nil, 2, "", "Usage:"},
		{"unknown command", []string{"nope", "x"}, 2, "", "Usage:"},
		{"build default output", []string{"build", "good.orna"}, 0, "", "wrote good.html"},
		{"build missing file", []string{"build", "missing.orna"}, 1, "", "missing.orna"},
		{"build broken doc", []string{"build", "bad.orna"}, 1, "", "bad.orna: line 3: unknown block"},
		{"build bad extension", []string{"build", "good.orna", "-o", "good.txt"}, 1, "", "unsupported output"},
		{"build -config", []string{"build", "-", "-config", "brand.yml"}, 0, "#abcdef", ""},
		{"build -config missing", []string{"build", "good.orna", "-config", "nope.yml"}, 1, "", "-config nope.yml: not a file"},
		{"build -root", []string{"build", "sub/page.orna", "-root", ".", "-o", "page.html"}, 0, "", "wrote page.html"},
		{"build without -root", []string{"build", "sub/page.orna", "-o", "page.html"}, 1, "", "file not found"},
		{"build pptx", []string{"build", "deck.orna", "-o", "deck.pptx"}, 0, "", "wrote deck.pptx"},
		{"build pptx of a non-deck", []string{"build", "good.orna", "-o", "good.pptx"}, 1, "", "layout: slides"},
		{"build docx", []string{"build", "good.orna", "-o", "good.docx"}, 0, "", "wrote good.docx"},
		{"-editable with docx", []string{"build", "good.orna", "-editable", "-o", "e.docx"}, 1, "", "add -o deck.pptx"},
		{"build editable pptx", []string{"build", "deck.orna", "-editable", "-o", "edit.pptx"}, 0, "", "wrote edit.pptx"},
		{"-editable without pptx", []string{"build", "deck.orna", "-editable"}, 1, "", "add -o deck.pptx"},
		{"-editable with a folder", []string{"build", ".", "-editable", "-o", "dist"}, 1, "", "not folders"},
		{"site into its own folder", []string{"build", ".", "-o", "."}, 1, "", "must not be the source folder"},
		{"check ok", []string{"check", "good.orna", "deck.orna"}, 0, "ok   good.orna\nok   deck.orna\n", ""},
		{"check fails", []string{"check", "good.orna", "bad.orna"}, 1, "FAIL bad.orna: line 3: unknown block", ""},
		{"check -root", []string{"check", "-root", ".", "sub/page.orna"}, 0, "ok   sub/page.orna", ""},
		{"check nothing", []string{"check"}, 2, "", "Usage:"},
		{"config print", []string{"config"}, 0, "  margin: 16mm 18mm", ""},
		{"new with type after name", []string{"new", "talk", "-type", "slides"}, 0, "", "wrote talk.orna"},
		{"new with type first", []string{"new", "-type", "report", "q3.orna"}, 0, "", "wrote q3.orna"},
		{"new never overwrites", []string{"new", "good.orna"}, 1, "", "exists"},
		{"new unknown type", []string{"new", "x.orna", "-type", "poster"}, 1, "", "unknown type"},
		{"help", []string{"help"}, 0, "Usage:", ""},
		{"build -h", []string{"build", "-h"}, 0, "", "-root"},
		{"build two documents", []string{"build", "good.orna", "deck.orna"}, 2, "", "unexpected argument"},
		{"build with flags first", []string{"build", "-o", "first.html", "good.orna"}, 0, "", "wrote first.html"},
		{"build onto itself", []string{"build", "good.orna", "-o", "./good.orna"}, 1, "", "would replace the document"},
		{"new without a name", []string{"new"}, 2, "", "Usage:"},
		{"new with two names", []string{"new", "a.orna", "b.orna"}, 2, "", "Usage:"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := orna(t, dir, "# Stdin\n", tt.args...)
			if r.code != tt.code || !strings.Contains(r.stdout, tt.stdout) || !strings.Contains(r.stderr, tt.stderr) {
				t.Errorf("exit %d (want %d)\nstdout: %.400q\nstderr: %.400q", r.code, tt.code, r.stdout, r.stderr)
			}
		})
	}

	if b, err := os.ReadFile(filepath.Join(dir, "page.html")); err != nil || !strings.Contains(string(b), "ROOTNAV") {
		t.Errorf("-root page: %v", err)
	}
	z, err := zip.OpenReader(filepath.Join(dir, "deck.pptx"))
	if err != nil {
		t.Fatalf("deck.pptx is not a zip: %v", err)
	}
	slides := 0
	for _, f := range z.File {
		if strings.HasPrefix(f.Name, "ppt/slides/slide") && strings.HasSuffix(f.Name, ".xml") {
			slides++
		}
	}
	z.Close()
	if slides != 2 {
		t.Errorf("want 2 slides in deck.pptx, got %d", slides)
	}

	// config -o writes once and never overwrites.
	if r := orna(t, dir, "", "config", "-o", ".ornarc"); r.code != 0 || !strings.Contains(r.stderr, "wrote .ornarc") {
		t.Fatalf("config -o: %d %s", r.code, r.stderr)
	}
	if r := orna(t, dir, "", "config", "-o", ".ornarc"); r.code != 1 {
		t.Errorf("config -o overwrote an existing file: %d", r.code)
	}
}

// TestE2EPlugin installs, uses, updates and removes a plugin, each step in a
// new process as a user would run it.
func TestE2EPlugin(t *testing.T) {
	t.Setenv("E2E_PLUGINS", filepath.Join(t.TempDir(), "plugins"))
	src, dir := t.TempDir(), t.TempDir()
	write(t, src, "plugin.yaml", "name: e2e-demo\nversion: 0.1.0\ndescription: Demo\nblocks:\n  shout: {template: \"**${body}**\"}\n")
	write(t, dir, "doc.orna", "::: shout\nhello\n:::\n")

	steps := []struct {
		args   []string
		code   int
		output string
	}{
		{[]string{"plugin", "list"}, 0, "no plugins installed"},
		{[]string{"check", "doc.orna"}, 1, "unknown block"},
		{[]string{"plugin", "add", src}, 0, "installed e2e-demo"},
		{[]string{"plugin", "list"}, 0, "e2e-demo 0.1.0\tDemo"},
		{[]string{"build", "doc.orna", "-o", "doc.html"}, 0, "wrote doc.html"},
		{[]string{"plugin", "update", "e2e-demo"}, 0, "updated e2e-demo 0.1.0 -> 0.2.0"},
		{[]string{"plugin", "list"}, 0, "e2e-demo 0.2.0"},
		{[]string{"plugin", "remove", "../x"}, 1, ""},
		{[]string{"plugin", "remove", "e2e-demo"}, 0, "removed e2e-demo"},
		{[]string{"check", "doc.orna"}, 1, "unknown block"},
	}
	for i, s := range steps {
		if i == 5 {
			write(t, src, "plugin.yaml", "name: e2e-demo\nversion: 0.2.0\nblocks:\n  shout: {template: \"**${body}**\"}\n")
		}
		r := orna(t, dir, "", s.args...)
		if r.code != s.code || !strings.Contains(r.stdout+r.stderr, s.output) {
			t.Fatalf("orna %v: exit %d (want %d)\n%s%s", s.args, r.code, s.code, r.stdout, r.stderr)
		}
		if i == 4 {
			if b, _ := os.ReadFile(filepath.Join(dir, "doc.html")); !strings.Contains(string(b), "<strong>hello</strong>") {
				t.Errorf("plugin block not rendered: %.300s", b)
			}
		}
	}
}

// TestE2EPDF needs Chrome or Chromium, so it is skipped without one and with -short.
func TestE2EPDF(t *testing.T) {
	if testing.Short() {
		t.Skip("-short")
	}
	found := false
	for _, name := range []string{"chrome-headless-shell", "google-chrome", "google-chrome-stable", "chromium", "chromium-browser"} {
		if _, err := exec.LookPath(name); err == nil {
			found = true
		}
	}
	if !found {
		t.Skip("no Chrome or Chromium on PATH")
	}
	out := filepath.Join(t.TempDir(), "doc.pdf")
	r := orna(t, ".", "", "build", filepath.Join(e2eData, "docs", "frontmatter.orna"), "-o", out)
	if r.code != 0 {
		t.Fatalf("exit %d: %s", r.code, r.stderr)
	}
	if b, err := os.ReadFile(out); err != nil || !bytes.HasPrefix(b, []byte("%PDF-")) {
		t.Fatalf("not a PDF: %v", err)
	} else if !bytes.Contains(b, []byte("/Outlines")) {
		t.Error("the PDF has no bookmarks")
	}
}

// TestE2EPreview starts the preview server and reads the page over HTTP.
func TestE2EPreview(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	l.Close()
	cmd := exec.Command(ornaBin, "preview", filepath.Join(e2eData, "docs", "markdown.orna"), "-addr", addr, "-interval", "50ms")
	cmd.Env = append(os.Environ(), "ORNA_CONFIG=", "ORNA_PLUGINS="+t.TempDir())
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })

	var body string
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		resp, err := http.Get("http://" + addr + "/")
		if err != nil {
			continue
		}
		var b bytes.Buffer
		b.ReadFrom(resp.Body)
		resp.Body.Close()
		body = b.String()
		break
	}
	if !strings.Contains(body, `<h1 id="plain-markdown">`) || !strings.Contains(body, "/__orna/version") {
		t.Fatalf("preview page: %.300q", body)
	}
	if !strings.Contains(body, "setTimeout(check,50)") {
		t.Error("-interval 50ms did not reach the page")
	}
	if r := orna(t, ".", "", "preview", filepath.Join(e2eData, "docs", "markdown.orna"), "-addr", "127.0.0.1:0", "-interval", "0s"); r.code != 1 || !strings.Contains(r.stderr, "at least 1ms") {
		t.Errorf("-interval 0s: exit %d, %s", r.code, r.stderr)
	}
}
