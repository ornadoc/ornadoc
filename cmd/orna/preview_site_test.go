package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSitePreview(t *testing.T) {
	root := t.TempDir()
	write(t, root, "index.orna", "# Home\n\n::: search\n")
	os.MkdirAll(filepath.Join(root, "docs"), 0o755)
	write(t, filepath.Join(root, "docs"), "guide.md", "# Guide\n\n[home](/)\n")
	write(t, filepath.Join(root, "docs"), "bad.orna", "::: nope\n")
	write(t, root, "_nav.orna", "nav")
	write(t, root, ".env", "SECRET=1")
	write(t, root, "data.csv", "a,b\n")
	h := sitePreviewHandler(root)
	tests := []struct {
		path string
		code int
		want string
	}{
		{"/", 200, "<h1 id=\"home\">Home</h1>"},
		{"/index.html", 200, "/__orna/version"},
		{"/docs/guide.html", 200, `href="../index.html"`},
		{"/docs/bad.html", 200, "unknown block"},
		{"/_orna/search-index.js", 200, `"title":"Guide"`},
		{"/_orna/block-search.js", 200, "orna-search"},
		{"/_orna/nope.js", 404, ""},
		{"/data.csv", 200, "a,b"},
		{"/_nav.html", 404, ""},
		{"/.env", 404, ""},
		{"/docs/../.env", 307, `href="/.env"`}, // cleaned by the mux, then refused above
	}
	for _, tt := range tests {
		code, body := get(t, h, "127.0.0.1:4321", tt.path)
		if code != tt.code || !strings.Contains(body, tt.want) {
			t.Errorf("%s: got %d %.120q", tt.path, code, body)
		}
	}
	if v := dirVersion(root); v == "" || v == dirVersion(t.TempDir()) {
		t.Errorf("version %q", v)
	}
}

// renderInput is the HTML of renderDoc.
func renderInput(in, base, root string) ([]byte, error) {
	r, err := renderDoc(in, base, root)
	if err != nil {
		return nil, err
	}
	return r.HTML, nil
}

func TestRootFlag(t *testing.T) {
	root := t.TempDir()
	write(t, root, "_nav.orna", "NAV")
	docs := filepath.Join(root, "docs")
	os.MkdirAll(docs, 0o755)
	page := write(t, docs, "p.orna", "::: include file:/_nav.orna\n")
	if _, err := renderInput(page, "", ""); err == nil || !strings.Contains(err.Error(), "file not found") {
		t.Fatalf("without root: %v", err)
	}
	if out, err := renderInput(page, "", root); err != nil || !strings.Contains(string(out), "NAV") {
		t.Fatalf("with root: %v", err)
	}
	// stdin text of the same page: -base docs, -root site
	r, w, _ := os.Pipe()
	stdin := os.Stdin
	os.Stdin = r
	defer func() { os.Stdin = stdin }()
	w.WriteString("::: include file:/_nav.orna\n\n::: include file:../_nav.orna\n")
	w.Close()
	if out, err := renderInput("-", docs, root); err != nil || strings.Count(string(out), "NAV") != 2 {
		t.Fatalf("stdin with base and root: %v", err)
	}
	if code, body := get(t, previewHandler(page, root), "127.0.0.1:4321", "/"); code != 200 || !strings.Contains(body, "NAV") {
		t.Errorf("preview with root: %d", code)
	}
}

// Both preview servers serve files from the folder, but never a file a
// symlink points to outside it.
func TestPreviewKeepsInsideFolder(t *testing.T) {
	outside := t.TempDir()
	write(t, outside, "secret.txt", "SECRET")
	write(t, outside, "secret.orna", "SECRET")
	root := t.TempDir()
	page := write(t, root, "index.orna", "# Home")
	write(t, root, "real.txt", "fine")
	if err := os.Symlink(filepath.Join(outside, "secret.txt"), filepath.Join(root, "leak.txt")); err != nil {
		t.Skip("symlinks not supported:", err)
	}
	os.Symlink("real.txt", filepath.Join(root, "alias.txt")) // relative: os.Root refuses absolute targets
	os.Symlink(filepath.Join(outside, "secret.orna"), filepath.Join(root, "evil.orna"))
	for name, h := range map[string]http.Handler{"site": sitePreviewHandler(root), "page": previewHandler(page, "")} {
		for _, tt := range []struct {
			path string
			code int
			want string
		}{{"/leak.txt", 0, ""}, {"/evil.html", 0, ""}, {"/real.txt", 200, "fine"}, {"/alias.txt", 200, "fine"}} {
			code, body := get(t, h, "127.0.0.1:4321", tt.path)
			if tt.code == 0 && code == 200 && !strings.Contains(body, "Cannot render") { // refused: any error status or the error page
				t.Errorf("%s %s: served %.80q", name, tt.path, body)
			}
			if tt.code != 0 && code != tt.code || !strings.Contains(body, tt.want) || strings.Contains(body, "SECRET") {
				t.Errorf("%s %s: got %d %.80q", name, tt.path, code, body)
			}
		}
	}
}

// Another website open in the browser can load the preview's scripts with
// <script src>, and read the search index (every page's text) from it.
// Browsers mark such requests Sec-Fetch-Site: cross-site, and pages cannot
// change that header.
func TestPreviewRefusesOtherSites(t *testing.T) {
	root := t.TempDir()
	write(t, root, "index.orna", "# Private\n\n::: search\n")
	h := localOnly(sitePreviewHandler(root))
	for _, tt := range []struct {
		site string
		code int
	}{{"cross-site", 403}, {"same-site", 403}, {"same-origin", 200}, {"none", 200}, {"", 200}} {
		req := httptest.NewRequest("GET", "/_orna/search-index.js", nil)
		req.Host = "127.0.0.1:4321"
		if tt.site != "" {
			req.Header.Set("Sec-Fetch-Site", tt.site)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != tt.code {
			t.Errorf("Sec-Fetch-Site %q: got %d, want %d", tt.site, rec.Code, tt.code)
		}
	}
}

func TestWithReloadAfterInlineScripts(t *testing.T) {
	if !strings.Contains(string(withReload([]byte("<body></body>"))), "setTimeout(check,250)") {
		t.Error("pages must check every 250 ms by default")
	}
	got := string(withReload([]byte(`<body><script>x="</body>"</script></body></html>`)))
	if !strings.HasPrefix(got, `<body><script>x="</body>"</script><script>`) || !strings.HasSuffix(got, "</script></body></html>") {
		t.Errorf("got %.120s", got)
	}
}

// -config points every page at one shared file, and the preview reloads when
// that file changes, even though it is hidden or outside the folder.
func TestConfigFlag(t *testing.T) {
	t.Setenv("ORNA_CONFIG", "")
	dir := t.TempDir()
	cfg := write(t, t.TempDir(), "brand.ornarc", "theme:\n  accent: #be185d\n")
	page := write(t, dir, "p.orna", "# P\n")
	if err := useConfig(cfg); err != nil {
		t.Fatal(err)
	}
	out, err := renderInput(page, "", "")
	if err != nil || !strings.Contains(string(out), "--accent:#be185d") {
		t.Fatalf("config not applied: %v", err)
	}
	before := pageVersion(dir)
	time.Sleep(20 * time.Millisecond)
	write(t, filepath.Dir(cfg), "brand.ornarc", "theme:\n  accent: #2563eb\n")
	if pageVersion(dir) == before {
		t.Error("version must change when the config changes")
	}
	if err := useConfig(filepath.Join(dir, "missing")); err == nil {
		t.Error("a missing config file must be an error")
	}
}

// The preview caches routes and the search index, and drops them when the site changes.
func TestSitePreviewCacheFollowsEdits(t *testing.T) {
	root := t.TempDir()
	write(t, root, "index.orna", "# Home\n")
	h := sitePreviewHandler(root)
	if _, body := get(t, h, "127.0.0.1:4321", "/_orna/search-index.js"); strings.Contains(body, "Fresh") {
		t.Fatalf("index has a page that does not exist yet: %s", body)
	}
	write(t, root, "new.orna", "# Fresh\n")
	if code, body := get(t, h, "127.0.0.1:4321", "/new.html"); code != 200 || !strings.Contains(body, "Fresh") {
		t.Errorf("new page: got %d %.120q", code, body)
	}
	if _, body := get(t, h, "127.0.0.1:4321", "/_orna/search-index.js"); !strings.Contains(body, `"title":"Fresh"`) {
		t.Errorf("search index not refreshed: %s", body)
	}
}
