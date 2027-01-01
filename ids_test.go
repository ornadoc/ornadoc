package ornadoc

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Blocks carry a class per kind (orna-<kind>), not generated ids; only an
// id: the author sets is kept. The page itself has one id, on <main>.
func TestBlockClassesAndIDs(t *testing.T) {
	src := "::: card title:\"Q1 Revenue!\"\nA\n:::\n\n::: box\nB\n:::\n\n::: box id:promo\nC\n:::\n\n::: alert\nD\n:::\n\n" +
		"::: button href:x.html\nGo\n:::\n\n::: columns\nE\n:::\n\n::: pagebreak\n\n```csv\na\n1\n```\n"
	out, err := RenderBody(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{
		`<div class="orna-card">`,                 // already its kind's class: unchanged
		`<div class="orna-box note">`,             // box
		`<div id="promo" class="orna-box note">`,  // id: is kept
		`<div class="orna-box note orna-alert">`,  // alert looks like a box
		`<p class="orna-buttons orna-button">`,    // the wrapper of the button link
		`<a class="orna-button" href="x.html"`,    // the link keeps its own class
		`<div class="orna-grid orna-columns">`,    // columns is a grid
		`<div class="orna-break orna-pagebreak">`, // void block
		`<div class="orna-table orna-csv">`,       // fences get orna-<lang>
	} {
		if !strings.Contains(out, w) {
			t.Errorf("missing %q in\n%s", w, out)
		}
	}
	for _, gone := range []string{`id="card-`, `id="box-`, `id="csv-`, `id="alert-`} {
		if strings.Contains(out, gone) {
			t.Errorf("generated id %q is back in\n%s", gone, out)
		}
	}
	for src, want := range map[string]string{
		"::: box id:a\nx\n:::\n\n::: card id:a\ny\n:::\n": "used twice",
		"::: box id:\"a b\"\nx\n:::\n":                    "use letters",
		"::: box id:\"x\\\"><script>\"\nx\n:::\n":         "use letters",
		"```csv id:1a\na\n1\n```\n":                       "use letters",
	} {
		if _, err := RenderBody(src); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: want error %q, got %v", src, want, err)
		}
	}
}

// class: puts classes of the author's own on a block, for custom.css and plugins.
func TestOwnClasses(t *testing.T) {
	src := "::: section class:no-copy\nA\n:::\n\n::: box class:\"no-copy wide\" id:promo color:red\nB\n:::\n\n::: alert class:x\nC\n:::\n\n" +
		"```csv class:big_1\na\n1\n```\n\n::: card class:orna-card\nD\n:::\n\n::: toc class:side\n\n## One\n"
	out, err := RenderBody(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{
		`class="orna-section no-copy"`,
		`<div id="promo"`,
		`class="orna-box note no-copy wide"`,
		`class="orna-box note orna-alert x"`,
		`class="orna-table orna-csv big_1"`,
		`class="orna-card"`, // not twice
		`class="orna-toc side"`,
		`href="#one"`, // the table of contents is still filled
	} {
		if !strings.Contains(out, w) {
			t.Errorf("missing %q in\n%s", w, out)
		}
	}
	for _, bad := range []string{`1a`, `"a 2b"`, `"x\"><script>"`, `.dot`, `""`} {
		if _, err := RenderBody("::: box class:" + bad + "\nx\n:::\n"); err == nil || !strings.Contains(err.Error(), "use letters") {
			t.Errorf("class:%s: want an error, got %v", bad, err)
		}
	}
}

func TestPageID(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "My Report.orna")
	// The heading slugs to the page id, so it must move aside; the toc with an
	// id of its own still fills.
	os.WriteFile(p, []byte("::: toc id:contents\n:::\n\n## Page My Report\n\n## Next\n"), 0o644)
	out, err := RenderFile(p)
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{
		`<main id="page-my-report" class="orna-page">`,
		`<h2 id="page-my-report-1">`,
		`<nav id="contents" class="orna-toc">`,
		`href="#page-my-report-1"`,
		`href="#next"`,
	} {
		if !strings.Contains(string(out), w) {
			t.Errorf("missing %q in\n%s", w, out)
		}
	}
	// stdin has no file name, so no page id
	if out, _ := Render([]byte("x\n")); !strings.Contains(string(out), `<main class="orna-page">`) {
		t.Errorf("stdin page should have no id:\n%s", out)
	}
}

// A banner that opens a full-width page starts at the top of the window; other pages keep their space.
func TestFullWidthPage(t *testing.T) {
	const banner = "::: section background:red\nx\n:::\n"
	for meta, class := range map[string]string{
		"theme:\n  max-width: none":                 "orna-page orna-full",
		"theme:\n  max-width: NONE":                 "orna-page orna-full",
		"theme:\n  max-width: 960px":                "orna-page",
		"layout: slides\ntheme:\n  max-width: none": "orna-page orna-deck",
	} {
		out, err := Render([]byte("---\n" + meta + "\n---\n" + banner))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(out), `<main class="`+class+`">`) {
			t.Errorf("%q: want class %q", meta, class)
		}
	}
	out, _ := Render([]byte(banner))
	if !strings.Contains(string(out), "@media screen{.orna-full>.orna-section:first-child,") {
		t.Error("the space above the first banner should go on screens only, not in PDFs")
	}
}

// Highlighted code takes id: and class: like every other fence, also in lists
// and quotes. Anything else after the language stays ignored, as in Markdown.
func TestCodeFenceClassesAndIDs(t *testing.T) {
	for src, want := range map[string]string{
		"```go class:\"a b\" id:x\nvar y\n```\n":         `<pre id="x" class="a b" style="`,
		"```orna class:a\n# y\n```\n":                    `<pre class="a" style="`,
		"```nolang class:a\ny\n```\n":                    `<pre class="a"><code class="language-nolang">y`,
		"```nolang id:x\ny\n```\n":                       `<pre id="x"><code class="language-nolang">y`,
		"``` class:a\ny\n```\n":                          `<pre class="a"><code>y`,
		"- item\n\n  ```nolang class:a\n  y\n  ```\n":    "<li>\n<p>item</p>\n<pre class=\"a\">",
		"> ```nolang class:a\n> y\n> ```\n":              "<blockquote>\n<pre class=\"a\">",
		"```nolang title=\"x\" {1,3} id=\"1\"\ny\n```\n": `<pre><code class="language-nolang">y`,
		"```csv class:a\nh\n1\n```\n":                    `<div class="orna-table orna-csv a">`,
		"```math class:a\nx\n```\n":                      `orna-math-block a">`,
	} {
		out, err := RenderBody(src)
		if err != nil || !strings.Contains(out, want) {
			t.Errorf("%q: missing %q in\n%s (%v)", src, want, out, err)
		}
	}
	for src, want := range map[string]string{
		"a\n\n```go class:\"x\\\"><script>\"\ny\n```\n":  "line 3: go: class",
		"a\n\n```go id:1a\ny\n```\n":                     "line 3: go: id",
		"::: box id:x\na\n:::\n\n```go id:x\ny\n```\n":   `line 5: go: id "x" is used twice`,
		"```go id:x\ny\n```\n\n```nolang id:x\ny\n```\n": `line 5: nolang: id "x" is used twice`,
	} {
		if _, err := RenderBody(src); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: want an error with %q, got %v", src, want, err)
		}
	}
}
