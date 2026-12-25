package site

import (
	"io"
	"path/filepath"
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
			[]string{`"./C%23.html"`, `"./100%25.html"`, `"./x%20y/z.html"`}, []string{`"w.html"`, `"i.png"`}},
		"true": {[]string{`"./C%23/"`, `"./100%25/"`, `"./a&amp;b/"`, `"./x%20y/z/#top"`},
			[]string{`"./C%23/"`, `"./100%25/"`, `"./x%20y/z/"`}, []string{`"../../x%20y/w/"`, `"../../x%20y/i.png"`}},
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
