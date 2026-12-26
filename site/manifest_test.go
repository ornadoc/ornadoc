package site

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A rebuild removes what an earlier build published and no longer should, and nothing else.
func TestRebuildRemovesStaleFiles(t *testing.T) {
	src, out, outside := t.TempDir(), t.TempDir(), t.TempDir()
	write(t, src, "index.orna", "# Home\n\n[gone](gone.orna)\n")
	write(t, src, "gone.orna", "# Gone\n")
	write(t, src, "later.orna", "# Later\n")
	write(t, src, "a b.csv", "x")
	write(t, src, "old/deep/page.orna", "# Old\n")
	write(t, src, "mixed/page.orna", "# Mixed\n")
	write(t, out, "CNAME", "example.com")
	write(t, outside, "keep.html", "mine")
	build := func() string {
		t.Helper()
		var log bytes.Buffer
		if err := Build(src, out, &log); err != nil {
			t.Fatal(err)
		}
		return log.String()
	}
	build()
	os.Remove(filepath.Join(src, "gone.orna"))
	os.Remove(filepath.Join(src, "a b.csv"))
	os.RemoveAll(filepath.Join(src, "old"))
	os.RemoveAll(filepath.Join(src, "mixed"))
	write(t, out, "mixed/mine.txt", "x")
	write(t, src, "later.orna", "---\ndraft: true\n---\n# Later\n")
	// A manifest may be edited: it must not lead outside the output folder.
	os.Symlink(outside, filepath.Join(out, "link"))
	m := filepath.Join(out, manifestName)
	write(t, out, manifestName, read(t, m)+"../"+filepath.Base(outside)+"/keep.html\n")
	if log := build(); !strings.Contains(log, "warn index.orna: link to gone.orna") {
		t.Errorf("the broken link is not reported: %s", log)
	}
	for _, f := range []string{"gone.html", "later.html", "a b.csv", "old", "mixed/page.html"} {
		if _, err := os.Stat(filepath.Join(out, f)); err == nil {
			t.Errorf("%s is still published", f)
		}
	}
	read(t, filepath.Join(out, "CNAME"))
	read(t, filepath.Join(out, "mixed", "mine.txt"))
	read(t, filepath.Join(out, "index.html"))
	read(t, filepath.Join(outside, "keep.html"))
}

func TestNotFoundPage(t *testing.T) {
	src, out := t.TempDir(), t.TempDir()
	write(t, src, "docs/a.orna", "# A\n")
	write(t, src, "404.orna", "---\npermalink: /404.html\n---\n# Lost\n\n[A](/docs/a.orna)\n")
	if err := Build(src, out, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if page := read(t, filepath.Join(out, "404.html")); !strings.Contains(page, `href="/docs/a.html"`) {
		t.Error("links of the 404 page must start at the domain root")
	}
	if strings.Contains(read(t, filepath.Join(out, "_orna", "search-index.js")), "Lost") {
		t.Error("the 404 page is in the search index")
	}
}
