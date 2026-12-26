package main

import (
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// With -root, "/" paths work in the preview as they do in the built page.
func TestPreviewRootFiles(t *testing.T) {
	t.Setenv("ORNA_CONFIG", "")
	const host = "127.0.0.1:4321"
	root := t.TempDir()
	docs := filepath.Join(root, "docs")
	if err := os.Mkdir(docs, 0o755); err != nil {
		t.Fatal(err)
	}
	page := write(t, docs, "p.orna", "::: include file:/_nav.orna\n![a](/a.txt)\n")
	write(t, docs, "own.txt", "own")
	write(t, root, "a.txt", "root")
	write(t, root, ".env", "SECRET")
	write(t, root, "_nav.orna", "nav")
	h := localOnly(previewHandler(page, root))
	for path, want := range map[string]int{"/a.txt": 200, "/own.txt": 200, "/.env": 404, "/nope.txt": 404} {
		if code, _ := get(t, h, host, path); code != want {
			t.Errorf("%s: got %d, want %d", path, code, want)
		}
	}
	if code, _ := get(t, previewHandler(page, ""), host, "/a.txt"); code != 404 {
		t.Errorf("without -root, files above the document are not served: got %d", code)
	}
	_, before := get(t, h, host, "/__orna/version")
	write(t, root, "_nav.orna", "changed nav")
	if _, after := get(t, h, host, "/__orna/version"); after == before {
		t.Error("a change to a file of the root must reload the page")
	}
}

func TestBuildNeverReplacesItsSource(t *testing.T) {
	t.Setenv("ORNA_CONFIG", "")
	src := "---\nlayout: slides\n---\n# Hi\n"
	doc := write(t, t.TempDir(), "deck.pptx", src)
	if err := build(doc, buildOptions{out: doc}, newReport(io.Discard)); err == nil {
		t.Error("want an error")
	}
	if b, _ := os.ReadFile(doc); string(b) != src {
		t.Error("the document was replaced")
	}
}

// The redirect to a clean URL keeps the escapes of the address.
func TestCleanURLRedirect(t *testing.T) {
	t.Setenv("ORNA_CONFIG", "")
	root := t.TempDir()
	write(t, root, ".ornarc", "website:\n  clean-urls: true\n")
	write(t, root, "C#.md", "# C")
	w := httptest.NewRecorder()
	sitePreviewHandler(root).ServeHTTP(w, httptest.NewRequest("GET", "/C%23", nil))
	if got := w.Header().Get("Location"); w.Code != 301 || got != "/C%23/" {
		t.Errorf("got %d to %q, want /C%%23/", w.Code, got)
	}
}
