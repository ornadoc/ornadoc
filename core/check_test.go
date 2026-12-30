package core

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestUnknownSettingsFail(t *testing.T) {
	t.Setenv("ORNA_CONFIG", "")
	for in, want := range map[string]string{
		"seo:\n  descripton: x":          "seo: unknown key descripton",
		"website:\n  bogus: 1":           "website: unknown key bogus",
		"layout: slidez":                 "layout: must be slides",
		"lint:\n  broken: warn":          "lint: unknown key broken",
		"lint:\n  broken-links: fatal":   "lint broken-links: must be warn or error",
		"build:\n  incremental: true":    "build: unknown key incremental",
		"build:\n  incremental-build: 1": "build incremental-build: must be true or false",
		"build:\n  asset-hash: img, js":  "build asset-hash: must be true, false or a list of images, fonts, css and js",
	} {
		if _, err := Render([]byte("---\n" + in + "\n---\n")); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: got %v, want %q", in, err, want)
		}
	}
	ok := "layout:\nseo:\n  description: d\n  keywords: k\n  author: a\n  image: i.png\n  url: https://a.test/\n  lang: en\n  robots: noindex\n" +
		"website:\n  name: n\n  favicon: /f.svg\n  description: d\n  keywords: k\n  author: a\n  image: i.png\n  lang: en\n  robots: noindex\n  url: https://a.test\n  noindex: x/\n  clean-urls: true\n" +
		"Lint:\n  Broken-links: error\n  Broken-anchors: warn\nBuild:\n  incremental-build: false\n  asset-hash: false\n"
	if _, err := Render([]byte("---\n" + ok + "---\n")); err != nil {
		t.Errorf("documented keys: %v", err)
	}
}

func TestMissingImages(t *testing.T) {
	t.Setenv("ORNA_CONFIG", "")
	top := t.TempDir()
	root := filepath.Join(top, "site")
	dir := filepath.Join(root, "docs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"outside.png", "site/root.png", "site/docs/a b.png"} {
		if err := os.WriteFile(filepath.Join(top, f), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	src := "![x](<a b.png>) ![x](/root.png?v=1) ![x](../root.png) ![x](https://a.test/x.png) `src=\"code.png\"`\n\n" +
		"![x](gone.png) ![x](gone.png) ![x](/gone.png) ![x](../../outside.png)\n"
	want := []string{"gone.png", "/gone.png", "../../outside.png"}
	for _, site := range []bool{false, true} {
		r, err := RenderWith([]byte(src), Options{Dir: dir, Root: root, Site: site, SiteRoot: "../", Page: "docs/x.orna"})
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(r.MissingFiles, want) {
			t.Errorf("site %v: got %q, want %q", site, r.MissingFiles, want)
		}
	}
	r, err := RenderWith([]byte(src), Options{})
	if err != nil || r.MissingFiles != nil {
		t.Errorf("without a folder nothing can be checked: %q, %v", r.MissingFiles, err)
	}
}
