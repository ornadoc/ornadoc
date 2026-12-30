package site

import (
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func buildSite(t *testing.T, files map[string]string) (out, log string) {
	t.Helper()
	t.Setenv("ORNA_CONFIG", "")
	src := t.TempDir()
	out = t.TempDir()
	for name, body := range files {
		write(t, src, name, body)
	}
	var b strings.Builder
	if err := Build(src, out, io.Writer(&b)); err != nil {
		t.Fatal(err)
	}
	return out, b.String()
}

// File names with characters that mean something in a URL need them escaped.
func TestLinksToSpecialNames(t *testing.T) {
	files := map[string]string{
		"index.md": "[c](C%23.md) [p](100%25.md) [a](a&b.md) [s](x%20y/z.md#top)\n\n::: pages\n",
		"C#.md":    "# C\n", "100%.md": "# P\n", "a&b.md": "# A\n",
		"x y/z.md": "[w](w.md) ![i](i.png)\n", "x y/w.md": "# W\n", "x y/i.png": "PNG",
	}
	for clean, want := range map[string]struct{ index, search, nested []string }{
		"false": {[]string{`"C%23.html"`, `"./C%23.html"`, `"100%25.html"`, `"./100%25.html"`, `"./a&amp;b.html"`, `"x%20y/z.html#top"`},
			[]string{`"./C%23.html"`, `"./100%25.html"`, `"./x%20y/z.html"`}, []string{`"w.html"`, `"i.png?v=`}},
		"true": {[]string{`"./C%23/"`, `"./100%25/"`, `"./a&amp;b/"`, `"./x%20y/z/#top"`},
			[]string{`"./C%23/"`, `"./100%25/"`, `"./x%20y/z/"`}, []string{`"../../x%20y/w/"`, `"../../x%20y/i.png?v=`}},
	} {
		files[".ornarc"] = "website:\n  clean-urls: " + clean + "\n"
		out, log := buildSite(t, files)
		if strings.Contains(log, "warn") {
			t.Errorf("clean-urls %s: %s", clean, log)
		}
		nested := "x y/z.html"
		if clean == "true" {
			nested = "x y/z/index.html"
		}
		for file, wants := range map[string][]string{"index.html": want.index, "_orna/search-index.js": want.search, nested: want.nested} {
			page := read(t, filepath.Join(out, filepath.FromSlash(file)))
			for _, w := range wants {
				if !strings.Contains(page, w) {
					t.Errorf("clean-urls %s: %s misses %s in\n%s", clean, file, w, page[max(0, strings.Index(page, "<main")):])
				}
			}
		}
	}
}

// Background images follow the page to its address, as <img> does.
func TestBackgroundImageAddresses(t *testing.T) {
	section := "::: section background-image:%s\nx\n:::\n"
	bg := func(u string) string { return strings.Replace(section, "%s", u, 1) }
	out, _ := buildSite(t, map[string]string{
		".ornarc": "website:\n  clean-urls: true\n",
		"docs (old)/p.md": "---\ntheme:\n  background-image: url(\"paper.jpg\")\n---\n" + bg("hero.jpg") + bg("/img/a.jpg") + bg("https://x.io/b.jpg") +
			"\n```css\na{background-image:url(\"code.jpg\")}\n```\n",
	})
	page := read(t, filepath.Join(out, "docs (old)", "p", "index.html"))
	for _, w := range []string{`--page-image:url("../../docs%20%28old%29/paper.jpg")`, `background-image:url("../../docs%20%28old%29/paper.jpg")`,
		`url(&#34;../../docs%20%28old%29/hero.jpg&#34;)`, `url(&#34;../../img/a.jpg&#34;)`, `url(&#34;https://x.io/b.jpg&#34;)`} {
		if !strings.Contains(page, w) {
			t.Errorf("missing %s", w)
		}
	}
	if strings.Contains(page, "old%29/code.jpg") {
		t.Error("an address in a code sample was changed")
	}
}

// Cards show a heading's text, not its Markdown, and never nest its link.
func TestPagesCardTitle(t *testing.T) {
	out, _ := buildSite(t, map[string]string{
		"index.md": "::: pages\n",
		"a.md":     "# **About** [us](x.html) & `<b>` #\n",
		"b.md":     "---\ntitle: Plain *title*\n---\n",
		"c.md":     "# 1. Costs $x$\n",
	})
	page := read(t, filepath.Join(out, "index.html"))
	for _, w := range []string{`orna-title">About us &amp; &lt;b&gt;</div>`, `orna-title">Plain *title*</div>`, `orna-title">1. Costs `} {
		if !strings.Contains(page, w) {
			t.Errorf("missing %q in %s", w, page[strings.Index(page, "<main"):])
		}
	}
	if strings.Contains(page, "fence-math.js") {
		t.Error("a formula in another page's heading must not load the math library here")
	}
}

func TestBrokenAnchors(t *testing.T) {
	files := map[string]string{
		"index.md":      "[1](docs/a.md#real) [2](docs/a.md#gone) [3](/docs/a.md#%67one2) [4](#here) [5](index.md#self) [6](deck.md#2) [7](docs/#top)\n",
		"docs/a.md":     "## Real\n",
		"deck.md":       "---\nlayout: slides\n---\n## One\n",
		"docs/index.md": "# Docs\n",
	}
	want := []string{
		"index.md: link to #here, but the page has no heading or id with that name",
		"index.md: link to docs/a.md#gone, but that page has no heading or id with that name",
		"index.md: link to /docs/a.md#%67one2, but that page has no heading or id with that name",
		"index.md: link to index.md#self, but that page has no heading or id with that name",
	}
	t.Setenv("ORNA_CONFIG", "")
	src := t.TempDir()
	for name, body := range files {
		write(t, src, name, body)
	}
	var log strings.Builder
	r, err := BuildReport(src, t.TempDir(), BuildOptions{}, &log)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(r.Warnings, want) || r.Files != 4 {
		t.Errorf("%d files, warnings:\n%s", r.Files, strings.Join(r.Warnings, "\n"))
	}
	for _, w := range want {
		if !strings.Contains(log.String(), "warn "+w+"\n") {
			t.Errorf("log misses %q", w)
		}
	}
	log.Reset()
	if n, err := Check(src, &log); n != 0 || err != nil || strings.Count(log.String(), "warn ") != len(want) {
		t.Errorf("check: %d %v\n%s", n, err, log.String())
	}

	out := filepath.Join(t.TempDir(), "dist")
	r, err = BuildReport(src, out, BuildOptions{Strict: true}, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "4 warnings") || len(r.Warnings) != len(want) || r.Files != 0 {
		t.Errorf("strict: %+v %v", r, err)
	}
	if _, err := os.Stat(out); err == nil {
		t.Error("a strict build with warnings must not write anything")
	}
}

// lint: in the .ornarc turns broken links or anchors into errors; a page's own
// front matter wins, and drafts are not finished, so theirs stay warnings.
func TestLintSeverity(t *testing.T) {
	const links, anchors = "index.md: link to gone.md", "index.md: link to #gone"
	for name, tt := range map[string]struct {
		config, page string
		errs, warns  []string
	}{
		"default":        {"", "", nil, []string{links, anchors}},
		"links":          {"lint:\n  broken-links: error\n  broken-anchors: warn\n", "", []string{links}, []string{anchors}},
		"anchors":        {"lint:\n  broken-anchors: error\n", "", []string{anchors}, []string{links}},
		"both":           {"Lint:\n  Broken-links: error\n  Broken-anchors: error\n", "", []string{links, anchors}, nil},
		"page overrides": {"lint:\n  broken-links: error\n", "---\nlint:\n  broken-links: warn\n---\n", nil, []string{links, anchors}},
	} {
		t.Setenv("ORNA_CONFIG", "")
		src, out := t.TempDir(), filepath.Join(t.TempDir(), "dist")
		write(t, src, ".ornarc", tt.config)
		write(t, src, "index.md", tt.page+"[a](gone.md) [b](#gone)\n")
		write(t, src, "draft.md", "---\ndraft: true\n---\n[a](gone.md) [b](#gone)\n")
		r, err := BuildReport(src, out, BuildOptions{}, io.Discard)
		got := ""
		if err != nil {
			got = err.Error()
		}
		if _, statErr := os.Stat(out); (statErr == nil) != (tt.errs == nil) || (err == nil) != (tt.errs == nil) {
			t.Errorf("%s: err %v, output %v", name, err, statErr)
		}
		if strings.Count(got, "link to") != len(tt.errs) || len(r.Warnings) != len(tt.warns) {
			t.Errorf("%s: errors %q, warnings %q", name, got, r.Warnings)
		}
		var log strings.Builder
		failed, _ := Check(src, &log)
		if (failed == 1) != (tt.errs != nil) || strings.Contains(log.String(), "ok   "+filepath.Join(src, "index.md")) != (tt.errs == nil) {
			t.Errorf("%s: check found %d failures\n%s", name, failed, log.String())
		}
		for _, w := range tt.errs {
			if !strings.Contains(got, w) || !strings.Contains(log.String(), "FAIL "+filepath.Join(src, w)) {
				t.Errorf("%s: no error %q in\n%s\n%s", name, w, got, log.String())
			}
		}
		for _, w := range tt.warns {
			if !strings.Contains(strings.Join(r.Warnings, "\n"), w) || !strings.Contains(log.String(), "warn "+filepath.Join(src, w)) {
				t.Errorf("%s: no warning %q in\n%s", name, w, log.String())
			}
		}
	}
}
