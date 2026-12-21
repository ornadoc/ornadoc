package main

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func write(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestCheck(t *testing.T) {
	dir := t.TempDir()
	good := write(t, dir, "good.orna", "# Hi\n::: box\nok\n:::\n")
	bad := write(t, dir, "bad.orna", "# Hi\n::: nope\n:::\n")
	var out bytes.Buffer
	if n := check([]string{good, bad, filepath.Join(dir, "missing.orna")}, "", &out); n != 2 {
		t.Fatalf("want 2 failures, got %d:\n%s", n, out.String())
	}
	for _, w := range []string{"ok   " + good, "FAIL " + bad + ": line 2: unknown block", "FAIL " + filepath.Join(dir, "missing.orna")} {
		if !strings.Contains(out.String(), w) {
			t.Errorf("missing %q in\n%s", w, out.String())
		}
	}
}

func TestBuild(t *testing.T) {
	dir := t.TempDir()
	in := write(t, dir, "doc.orna", "# Hi\n")
	if err := build(in, "", "", ""); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(dir, "doc.html")); err != nil || !strings.Contains(string(b), `<h1 id="hi">`) {
		t.Fatalf("bad html output: %v", err)
	}
	if err := build(in, filepath.Join(dir, "doc.txt"), "", ""); err == nil || !strings.Contains(err.Error(), "unsupported output") {
		t.Fatalf("want unsupported output error, got %v", err)
	}
}

func get(t *testing.T, h http.Handler, host, path string) (int, string) {
	t.Helper()
	req := httptest.NewRequest("GET", path, nil)
	req.Host = host
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	b, _ := io.ReadAll(rec.Body)
	return rec.Code, string(b)
}

func TestPreview(t *testing.T) {
	dir := t.TempDir()
	doc := write(t, dir, "doc.orna", "# Hello\n")
	write(t, dir, "img.svg", "<svg/>")
	write(t, dir, ".env", "SECRET=1")
	h := localOnly(previewHandler(doc, ""))
	const host = "127.0.0.1:4321"

	code, body := get(t, h, host, "/")
	if code != 200 || !strings.Contains(body, `<h1 id="hello">`) || !strings.Contains(body, "/__orna/version") {
		t.Fatalf("page: %d %s", code, body)
	}
	if code, body = get(t, h, host, "/img.svg"); code != 200 || body != "<svg/>" {
		t.Errorf("static file: %d %q", code, body)
	}
	if code, _ = get(t, h, host, "/.env"); code != 404 {
		t.Errorf("dotfile served: %d", code)
	}
	if code, _ = get(t, h, "evil.example:4321", "/"); code != 403 {
		t.Errorf("rebinding host allowed: %d", code)
	}
	if code, _ = get(t, h, "localhost:4321", "/"); code != 200 {
		t.Errorf("localhost rejected: %d", code)
	}

	_, v1 := get(t, h, host, "/__orna/version")
	time.Sleep(10 * time.Millisecond)
	write(t, dir, "doc.orna", "# Hello\n::: nope\n")
	_, v2 := get(t, h, host, "/__orna/version")
	if v1 == v2 {
		t.Error("version did not change after edit")
	}
	_, body = get(t, h, host, "/")
	if !strings.Contains(body, "Cannot render doc.orna") || !strings.Contains(body, "unknown block") || !strings.Contains(body, "/__orna/version") {
		t.Errorf("error page: %s", body)
	}
}

func TestBuildPPTX(t *testing.T) {
	dir := t.TempDir()
	deck := filepath.Join(dir, "deck.orna")
	if err := os.WriteFile(deck, []byte("---\nlayout: slides\n---\n# One\n\n---\n\n## Two\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "deck.pptx")
	if err := build(deck, out, "", ""); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(out); err != nil || !bytes.HasPrefix(data, []byte("PK")) {
		t.Fatalf("not a pptx (zip) file: %v", err)
	}
	doc := filepath.Join(dir, "doc.orna")
	if err := os.WriteFile(doc, []byte("# Not a deck\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := build(doc, filepath.Join(dir, "doc.pptx"), "", ""); err == nil || !strings.Contains(err.Error(), "layout: slides") {
		t.Errorf("want layout error, got %v", err)
	}
}

func TestWriteConfig(t *testing.T) {
	var buf bytes.Buffer
	if err := writeConfig("", &buf); err != nil || !strings.Contains(buf.String(), "\n  size: A4") {
		t.Fatalf("print: %v %q", err, buf.String())
	}
	p := filepath.Join(t.TempDir(), ".ornarc")
	if err := writeConfig(p, nil); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(p); string(data) != buf.String() {
		t.Error("written file differs from printed config")
	}
	os.WriteFile(p, []byte("accent: #111111\n"), 0o644)
	if err := writeConfig(p, nil); err == nil {
		t.Error("overwrote an existing config")
	}
	if data, _ := os.ReadFile(p); string(data) != "accent: #111111\n" {
		t.Error("existing config changed")
	}
}

func TestPluginCmd(t *testing.T) {
	t.Setenv("ORNA_PLUGINS", filepath.Join(t.TempDir(), "plugins"))
	src := t.TempDir()
	write(t, src, "plugin.yaml", "name: cli-demo\nversion: 0.1.0\ndescription: Demo\nblocks:\n  clinote: {template: \"**${body}**\"}\nthemes:\n  clitheme: {accent: \"#000\"}\n")
	var out bytes.Buffer
	run := func(args ...string) error { out.Reset(); return pluginCmd(args, &out) }

	if err := run("list"); err != nil || !strings.Contains(out.String(), "no plugins installed") {
		t.Fatalf("empty list: %v %q", err, out.String())
	}
	if err := run("add", src); err != nil || !strings.Contains(out.String(), "installed cli-demo") {
		t.Fatalf("add: %v %q", err, out.String())
	}
	// add loaded it: check now knows the block.
	doc := write(t, t.TempDir(), "doc.orna", "::: clinote\nhi\n:::\n")
	if n := check([]string{doc}, "", io.Discard); n != 0 {
		t.Fatal("plugin block not accepted by check")
	}
	if err := run("list"); err != nil || !strings.Contains(out.String(), "cli-demo 0.1.0\tDemo\n  blocks: clinote  themes: clitheme") {
		t.Fatalf("list: %v %q", err, out.String())
	}
	if !strings.Contains(out.String(), "  from: "+src) {
		t.Errorf("list does not show the source: %q", out.String())
	}
	write(t, src, "plugin.yaml", "name: cli-demo\nversion: 0.2.0\nblocks:\n  clinote: {template: \"**${body}**\"}\n")
	if err := run("update", "cli-demo"); err == nil || !strings.Contains(err.Error(), "already exists") {
		// The block is still registered from add in this process: reloading reports it.
		t.Fatalf("update: want reload clash in-process, got %v %q", err, out.String())
	}
	if !strings.Contains(out.String(), "updated cli-demo 0.1.0 -> 0.2.0") {
		t.Fatalf("update output: %q", out.String())
	}
	if err := run("remove", "../x"); err == nil {
		t.Fatal("remove must reject paths")
	}
	if err := run("remove", "cli-demo"); err != nil || !strings.Contains(out.String(), "removed cli-demo") {
		t.Fatalf("remove: %v %q", err, out.String())
	}
	if err := run("bogus"); err == nil || !strings.Contains(err.Error(), "usage") {
		t.Fatalf("want usage error, got %v", err)
	}
}

// TestPreviewExternalScripts: big block libraries (MathJax) load from cacheable
// files, so a live reload does not re-download and re-parse them.
func TestPreviewExternalScripts(t *testing.T) {
	dir := t.TempDir()
	doc := write(t, dir, "doc.orna", "```math\nx^2\n```\n")
	h := localOnly(previewHandler(doc, ""))
	const host = "127.0.0.1:4321"

	_, body := get(t, h, host, "/")
	if !strings.Contains(body, `<script src="_orna/fence-math.js"></script>`) || len(body) > 200_000 {
		t.Fatalf("math not external (%d bytes)", len(body))
	}
	code, js := get(t, h, host, "/_orna/fence-math.js")
	if code != 200 || len(js) < 1_000_000 {
		t.Fatalf("script: %d, %d bytes", code, len(js))
	}

	req := httptest.NewRequest("GET", "/_orna/fence-math.js", nil)
	req.Host = host
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	req.Header.Set("If-None-Match", rec.Header().Get("ETag"))
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotModified {
		t.Errorf("revalidation: %d, want 304", rec.Code)
	}
	if code, _ = get(t, h, host, "/_orna/nope.js"); code != 404 {
		t.Errorf("unknown script: %d", code)
	}
}
