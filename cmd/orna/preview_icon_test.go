package main

import (
	"net/url"
	"strings"
	"testing"
)

// Pages without a favicon show their file extension in the browser tab.
func TestPreviewIcon(t *testing.T) {
	const generated = `<link rel="icon" href="data:image/svg+xml,`
	label := func(ext string) string { return url.PathEscape(">" + ext + "</text>") }
	root := t.TempDir()
	write(t, root, "index.orna", "# Home\n")
	write(t, root, "guide.md", "# Guide\n")
	write(t, root, "bad.md", "::: nope\n")
	own := write(t, root, "own.md", "---\nwebsite:\n  favicon: /my.svg\n---\n# Own\n")
	h := sitePreviewHandler(root)
	const host = "127.0.0.1:4321"
	for path, ext := range map[string]string{"/": ".orna", "/guide.html": ".md", "/bad.html": ".md"} {
		if _, body := get(t, h, host, path); !strings.Contains(body, generated) || !strings.Contains(body, label(ext)) {
			t.Errorf("%s: no %s icon", path, ext)
		}
	}
	if _, body := get(t, h, host, "/own.html"); strings.Contains(body, generated) || !strings.Contains(body, "my.svg") {
		t.Error("site: the page's own favicon must win")
	}
	if _, body := get(t, previewHandler(own, ""), host, "/"); strings.Contains(body, generated) {
		t.Error("page: the page's own favicon must win")
	}
	doc := previewHandler(write(t, root, "doc.md", "# Doc\n"), "")
	if _, body := get(t, doc, host, "/"); !strings.Contains(body, label(".md")) {
		t.Error("single document: no .md icon")
	}
	write(t, root, "favicon.ico", "x")
	if _, body := get(t, doc, host, "/"); strings.Contains(body, generated) {
		t.Error("a favicon.ico in the folder must win")
	}
}
