package core

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHeadHook(t *testing.T) {
	var gotConfig, gotRoot string
	RegisterHeadHook("t", func(config, root string) (string, error) {
		gotConfig, gotRoot = config, root
		return `<script>x</script><a href="/about.orna#a">About</a>`, nil
	})
	defer delete(headHooks, "t")
	rc := filepath.Join(t.TempDir(), ".ornarc")
	if err := os.WriteFile(rc, []byte("title: T\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ORNA_CONFIG", rc)
	pages := map[string]string{"docs/guide.orna": "docs/guide/", "about.orna": "about/"}

	res, err := RenderWith([]byte("# Hi\n"), Options{Root: "/site", Site: true, SiteRoot: "../../", Page: "docs/guide.orna", Pages: pages})
	if err != nil {
		t.Fatal(err)
	}
	if want := `<script>x</script><a href="../../about/#a">About</a></head>`; !strings.Contains(string(res.HTML), want) {
		t.Errorf("hook output: want %s in\n%s", want, res.HTML)
	}
	if gotConfig != rc || gotRoot != "/site" {
		t.Errorf("hook got config %q root %q", gotConfig, gotRoot)
	}

	// Not for single documents (or their PDFs).
	res, err = RenderWith([]byte("# Hi\n"), Options{})
	if err != nil || strings.Contains(string(res.HTML), "<script>x</script>") {
		t.Errorf("single document got the hook: %v", err)
	}

	RegisterHeadHook("t", func(string, string) (string, error) { return "", errors.New("boom") })
	if _, err := RenderWith([]byte("x\n"), Options{Site: true}); err == nil || err.Error() != "boom" {
		t.Errorf("want the hook's error, got %v", err)
	}
}
