package ornadoc

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInlineAndVariables(t *testing.T) {
	src := "---\nvars:\n  company: Acme <Corp>\n---\n" +
		"Hi {{company}} {{missing}} :badge[New] :badge[Beta]{warning} :kbd[Ctrl+C] :mark[hot] :span[red]{color:#dc2626} :icon[rocket] " +
		"Note:[x] `:badge[code]` :smile:\n"
	out, err := Render([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	for _, w := range []string{"Hi Acme &lt;Corp&gt; {{missing}}", `<span class="orna-badge">New</span>`, `<span class="orna-badge warning">Beta</span>`,
		`<kbd class="orna-kbd">Ctrl+C</kbd>`, `<mark class="orna-mark">hot</mark>`, `<span class="orna-span" style="color:#dc2626">red</span>`,
		`<i class="orna-icon">`, "Note:[x]", "<code>:badge[code]</code>", ".orna-badge{"} {
		if !strings.Contains(s, w) {
			t.Errorf("missing %q", w)
		}
	}
	if strings.Contains(s, ":smile:") || strings.Contains(s, ":icon[") {
		t.Error("emoji not rendered")
	}
	if strings.Contains(s, ".orna-table{") {
		t.Error("unused assets included")
	}
	for src, want := range map[string]string{
		":badge[x]{purple}\n":         `unknown option "purple"`,
		":span[x]{colr:red}\n":        `unknown property "colr"`,
		":span[x]{color:\"red;}\"}\n": "unsafe CSS value",
		":icon[not-an-emoji-name]\n":  "unknown icon",
		":badge[<script>]{danger}\n":  "",
	} {
		out, err := RenderBody(src)
		if want == "" {
			if err != nil || strings.Contains(out, "<script>") {
				t.Errorf("%q: %v %s", src, err, out)
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: want %q, got %v", src, want, err)
		}
	}
}

func TestThemesAndPrint(t *testing.T) {
	out, err := Render([]byte("---\ntitle: R\ntheme:\n  name: dark\n  --Brand: #f472b6\npdf:\n  size: A4 landscape\n  margin: 20mm\n" +
		"  header: x\"}body{display:none}</style><script>\n  footer: Page {page} of {pages} - {title}\n  footer-left: {{co}} {{nope}}\nvars:\n  co: Acme\"\n---\n# Hi\n"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	for _, w := range []string{"color-scheme:dark", "--page-bg:#0b1120", "--Brand:#f472b6", "@page{size:A4 landscape;margin:20mm;background:#0b1120;",
		`@top-center{content:"x\"}body{display:none}\3C /style\3E \3C script\3E "`,
		`@bottom-center{content:"Page " counter(page) " of " counter(pages) " - R"`, `<meta name="color-scheme" content="dark">`, `@bottom-left{content:"Acme\" {{nope}}"`} {
		if !strings.Contains(s, w) {
			t.Errorf("missing %q", w)
		}
	}
	if strings.Count(s, "</style>") != 1 {
		t.Error("header text escaped the style element")
	}
	auto, err := Render([]byte("---\ntheme:\n  name: auto\n---\nx\n"))
	if err != nil || !strings.Contains(string(auto), "@media (prefers-color-scheme:dark){:root:not([data-theme=light]){color-scheme:dark;") ||
		!strings.Contains(string(auto), ":root[data-theme=dark]{color-scheme:dark;") || !strings.Contains(string(auto), "orna-theme") {
		t.Errorf("auto theme: %v", err)
	}
	for src, want := range map[string]string{"x\n": `data-theme="light"`, "---\ntheme:\n  name: dark\n---\nx\n": `data-theme="dark"`} {
		out, err := Render([]byte(src))
		if err != nil || !strings.Contains(string(out), want) || strings.Contains(string(out), "orna-theme") {
			t.Errorf("%q: want %s and no theme script: %v", src, want, err)
		}
	}
	for theme, want := range map[string]string{
		"light": `:root[data-theme=dark]{color-scheme:dark;`, "dark": `:root[data-theme=light]{color-scheme:light;`,
		"sepia": `:root[data-theme=dark]{color-scheme:dark;--accent:#d98a5a;`, "ocean": `:root[data-theme=dark]{color-scheme:dark;--accent:#38bdf8;`,
	} {
		out, err := Render([]byte("---\ntheme:\n  name: " + theme + "\n---\n::: theme-toggle\n"))
		if err != nil || !strings.Contains(string(out), want) || !strings.Contains(string(out), "ornaSetTheme") || strings.Contains(string(out), "b.hidden") {
			t.Errorf("theme %s: want %s, the theme script and a visible toggle: %v", theme, want, err)
		}
	}
	RegisterTheme("plain-test", Theme{Vars: map[string]string{"accent": "#123456"}})
	if out, err := Render([]byte("---\ntheme:\n  name: plain-test\n---\nx\n")); err != nil || !strings.Contains(string(out), `:root[data-theme=dark]{color-scheme:dark;--accent:#818cf8;`) {
		t.Errorf("a theme without its own dark mode uses the built-in dark: %v", err)
	}
	toggle, err := Render([]byte("---\ntheme:\n  name: auto\n---\n::: nav\n- [Home](/)\n::: theme-toggle\n:::\n"))
	if err != nil || !strings.Contains(string(toggle), `type="button" class="orna-theme-toggle"`) || !strings.Contains(string(toggle), "ornaSetTheme") {
		t.Errorf("theme-toggle: %v\n%s", err, toggle)
	}
	for src, want := range map[string]string{
		"---\ntheme:\n  name: neon\n---\n":     `unknown theme "neon"`,
		"---\npdf:\n  size: huge\n---\n":       "pdf.size",
		"---\npdf:\n  margin: 1px;}\n---\n":    "unsafe CSS value",
		"---\ntheme:\n  --x: url(evil)\n---\n": "unsafe CSS value",
	} {
		if _, err := Render([]byte(src)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: want %q, got %v", src, want, err)
		}
	}
}

func TestTOCAndHeadings(t *testing.T) {
	out, err := RenderBody("::: toc depth:2 title:\"In <this> doc\"\n\n## Intro\n\n::: box\n## Intro\n:::\n\n### Deep\n")
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{`<div class="orna-toc-title">In &lt;this&gt; doc</div>`, `<a href="#intro">Intro</a>`, `<a href="#intro-1">Intro</a>`, `<h2 id="intro-1">`} {
		if !strings.Contains(out, w) {
			t.Errorf("missing %q in %s", w, out)
		}
	}
	if strings.Contains(out, `href="#deep"`) {
		t.Error("depth 2 should skip ###")
	}
}

func TestBlocksRound3(t *testing.T) {
	tests := []struct{ src, want, wantErr string }{
		{"::: figure src:a.png caption:\"A <b>\" width:50% align:right\n", `<figure class="orna-figure right" style="width:50%"><img src="a.png" alt="A &lt;b&gt;"`, ""},
		{"::: figure src:javascript:alert(1)\n", "", "unsafe link"},
		{"::: figure caption:x\n", "", "missing src"},
		{"::: details title:More open\nhidden\n:::\n", `<details class="orna-details" open><summary>More</summary>`, ""},
		{"::: tabs\n::: tab title:Go\ngo\n:::\n::: tab title:PHP\nphp\n:::\n:::\n", `<section class="orna-tab" data-title="PHP">`, ""},
		{"::: steps\n1. a\n2. b\n:::\n", `<div class="orna-steps"><ol>`, ""},
		{"::: timeline\n- **2024** x\n:::\n", `<div class="orna-timeline"><ul>`, ""},
		{"::: button secondary href:/a\nA\n:::\n", `<a class="orna-button orna-button-secondary" href="/a">A</a>`, ""},
		{"::: button pink href:/a\nA\n:::\n", "", "use new-tab, secondary, small, medium or big"},
		{"::: container\nx\n:::\n", `<div class="orna-container"><p>x</p>`, ""},
		{"::: container max-width:960px\nx\n:::\n", `<div class="orna-container" style="max-width:960px">`, ""},
		{"::: cover background-color:#000\n# Hi\n:::\n", `<div class="orna-cover" style="background-color:#000">`, ""},
		{"::: search placeholder:\"Find <it>\"\n", `placeholder="Find &lt;it&gt;"`, ""},
		{"::: include file:x.orna\n", "", "need a document file"},
		{"::: toc depth:9\n", "", "depth must be 2-6"},
	}
	for _, tt := range tests {
		out, err := RenderBody(tt.src)
		if tt.wantErr != "" {
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("%q: want error %q, got %v", tt.src, tt.wantErr, err)
			}
			continue
		}
		if err != nil || !strings.Contains(out, tt.want) {
			t.Errorf("%q: want %q, got %v\n%s", tt.src, tt.want, err, out)
		}
	}
}

func TestInclude(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "docs"), 0o755)
	write := func(name, s string) string {
		p := filepath.Join(dir, name)
		os.WriteFile(p, []byte(s), 0o644)
		return p
	}
	write("_nav.orna", "---\ntitle: nav\n---\nNAV :badge[x]\n")
	write("_a.orna", "::: include file:_b.orna\n")
	write("_b.orna", "::: include file:_a.orna\n")
	write("_bad.orna", "line1\n::: nope\n")
	os.WriteFile(filepath.Join(filepath.Dir(dir), "outside.orna"), []byte("secret"), 0o644)
	ok := write("ok.orna", "::: include file:_nav.orna\n")
	out, err := RenderFile(ok)
	if err != nil || !strings.Contains(string(out), "NAV") || strings.Contains(string(out), "title: nav") || !strings.Contains(string(out), ".orna-badge{") {
		t.Fatalf("include: %v", err)
	}
	for src, want := range map[string]string{
		"::: include file:_a.orna\n":         "include cycle",
		"::: include file:../outside.orna\n": "outside the document folder",
		"::: include file:_bad.orna\n":       "in _bad.orna: line 2: unknown block",
		"::: include\n":                      "missing file",
		"::: include file:nope.orna\n":       "file not found",
	} {
		if _, err := RenderFile(write("t.orna", src)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: want %q, got %v", src, want, err)
		}
	}
	// An include runs its templates once, like the page: template text in a variable stays text.
	write("_var.orna", "V={{ .x }}\n")
	out, err = RenderFile(write("v.orna", "---\nvars:\n  x: \"{{ if true }}X{{ end }}\"\n---\n{{ if true }}ok{{ end }}\n::: include file:_var.orna\n"))
	if err != nil || !strings.Contains(string(out), "V={{ if true }}X{{ end }}") {
		t.Errorf("include templates ran twice: %v\n%s", err, out)
	}
	// The template budget is per page, includes and all: 11 includes x 1000 items > 10000.
	write("_loop.orna", "{{ range split \",\" .list }}{{ end }}\n")
	src := "---\nvars:\n  list: " + strings.Repeat("a,", 999) + "a\n---\n" + strings.Repeat("::: include file:_loop.orna\n", 11)
	if _, err := RenderFile(write("loop.orna", src)); err == nil || !strings.Contains(err.Error(), "too much work") {
		t.Errorf("includes must share the page's template budget, got %v", err)
	}
	// "/" resolves from the root, also from a subfolder page
	r, err := RenderWith([]byte("::: include file:/_nav.orna\n"), Options{Dir: filepath.Join(dir, "docs"), Root: dir})
	if err != nil || !strings.Contains(string(r.HTML), "NAV") {
		t.Errorf("root include: %v", err)
	}
}

func TestMarginSides(t *testing.T) {
	out, err := Render([]byte("::: card margin-top:1em margin-right:2px margin-bottom:3mm margin-left:auto\nx\n:::\n"))
	if err != nil {
		t.Fatal(err)
	}
	if want := `style="margin-bottom:3mm;margin-left:auto;margin-right:2px;margin-top:1em"`; !strings.Contains(string(out), want) {
		t.Errorf("want %s in\n%s", want, out)
	}
}

func TestSlides(t *testing.T) {
	src := "---\nlayout: slides\n---\n# One\n\n---\n\nSetext\n---\n\n```\n\n---\n```\n\n::: box\n\n---\n:::\n\n---\n\nThree\n"
	out, err := Render([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	if n := strings.Count(s, `<section class="orna-slide">`); n != 3 {
		t.Errorf("want 3 slides, got %d", n)
	}
	if !strings.Contains(s, `<h2 id="setext">Setext</h2>`) || !strings.Contains(s, "@page{size:1280px 720px;margin:0}") {
		t.Error("setext heading or slide page size missing")
	}
	// pdf.size sets the slide size, e.g. a portrait LinkedIn carousel.
	for size, want := range map[string]string{
		`"1080px 1350px"`:  "@page{size:1080px 1350px;margin:0}.orna-slide{aspect-ratio:1080/1350;width:min(100vw,80vh);width:min(100vw,80dvh);font-size:min(3.43vw,2.74vh);font-size:min(3.43vw,2.74dvh);padding:min(5vw,4vh) min(7vw,5.6vh)}@media print{.orna-slide{width:1080px;height:1350px;font-size:37.03px;padding:54px 75.6px}}",
		`"A4 landscape"`:   "@page{size:1122.52px 793.701px;margin:0}",
		`"8.5in 11in"`:     "@page{size:816px 1056px;margin:0}",
		`"1080px 1080 px"`: "error",
	} {
		out, err := Render([]byte("---\nlayout: slides\npdf:\n  size: " + size + "\n---\n# One\n"))
		if want == "error" {
			if err == nil {
				t.Errorf("size %s: want an error", size)
			}
			continue
		}
		if err != nil || !strings.Contains(string(out), want) {
			t.Errorf("size %s: want %q, err %v", size, want, err)
		}
	}
	// ::: pagebreak also starts a slide, but not inside a block.
	out, err = Render([]byte("---\nlayout: slides\n---\nOne\n::: pagebreak\nTwo\n\n::: box\n::: pagebreak\n:::\n"))
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(out), `<section class="orna-slide">`); n != 2 || strings.Count(string(out), `class="orna-break orna-pagebreak"`) != 1 {
		t.Errorf("pagebreak in a deck: want 2 slides and 1 break left inside the box, got %d slides\n%s", n, out)
	}
}

func TestChartCSVAndScatter(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "s.csv"), []byte("Month,Web,App\nJan,1,2\nFeb,3,-1\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "bad.csv"), []byte("Month,Web\nJan,x\n"), 0o644)
	r, err := RenderWith([]byte("::: chart line src:s.csv\n:::\n\n::: chart scatter\nA: 1 2, 2 3.5\nB: -1 0\n:::\n"), Options{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	s := string(r.HTML)
	for _, w := range []string{">Jan<", ">Feb<", ">Web<", ">App<", "<circle"} {
		if !strings.Contains(s, w) {
			t.Errorf("missing %q", w)
		}
	}
	for src, want := range map[string]string{
		"::: chart line src:bad.csv\n:::\n":  "not a number",
		"::: chart scatter\nA: 1\n:::\n":     "x y",
		"::: chart line src:nope.csv\n:::\n": "file not found",
	} {
		if _, err := RenderWith([]byte(src), Options{Dir: dir}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: want %q, got %v", src, want, err)
		}
	}
}

func TestInlineErrorLines(t *testing.T) {
	for src, want := range map[string]string{
		"a\n\nb :span[x]{colr:1}\n": "line 3: :span[x]",
		"---\nvars:\n  t: 1\n---\n# T\n\n| a | b |\n|---|---|\n| x | :badge[x]{purple} |\n": "line 9: :badge[x]",
		"::: box\nok\n\nb :span[x]{colr:1}\n:::\n":                                          "line 1: box: line 4: :span[x]",
		"::: grid\n::: card\nx\n:::\n:::\n\nlater\n\n:kbd[x]{y}\n":                          "line 9: :kbd[x]",
	} {
		if _, err := Render([]byte(src)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: want %q, got %v", src, want, err)
		}
	}
}

func TestWideTablesScroll(t *testing.T) {
	out, err := RenderBody("| a | b |\n|---|---|\n| `-base dir` | x |\n\n```csv\nx,y\n1,2\n```\n")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(out, `<div class="orna-wide"><table>`) != 1 || !strings.Contains(out, "</table>\n</div>") {
		t.Errorf("markdown table should be wrapped once, csv table not at all:\n%s", out)
	}
}

func TestNavAndThemeContrast(t *testing.T) {
	out, err := Render([]byte("---\ntheme:\n  name: dark\n---\n::: nav color:white\n- **[Site](/)**\n- [Docs](docs/index.orna)\n:::\n\n:badge[x]\n"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	for _, w := range []string{`<nav class="orna-nav" aria-label="Site" style="color:white"><ul>`, `<a href="docs/index.orna">Docs</a>`,
		"aria-current", "--on-accent:#0b1120", ".orna-badge{"} {
		if !strings.Contains(s, w) {
			t.Errorf("missing %q", w)
		}
	}
	if _, err := Render([]byte("::: nav colr:red\n- x\n:::\n")); err == nil {
		t.Error("nav must reject unknown properties")
	}
	if out, err := Render([]byte("::: nav sticky\n- x\n:::\n")); err != nil || !strings.Contains(string(out), `<nav class="orna-nav sticky"`) {
		t.Errorf("nav sticky must add the sticky class: %v", err)
	}
}

func TestChartReferenceLines(t *testing.T) {
	out, err := Render([]byte("::: chart bar lines:\"Target: 50\" stats:\"average, median\"\nlabels: A, B, C\nIncome: 10, 20, 60\n:::\n"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	for _, w := range []string{">Target 50<", ">Average 30<", ">Median 20<", `class="orna-ref"`} {
		if !strings.Contains(s, w) {
			t.Errorf("missing %q", w)
		}
	}
	// A target above every value still fits: the axis reaches it.
	high, _ := Render([]byte("::: chart bar lines:\"Goal: 500\"\nlabels: A, B\nX: 1, 2\n:::\n"))
	if !strings.Contains(string(high), `opacity=".7">600<`) {
		t.Error("axis does not reach the marker line")
	}
	// Two series: one stat line each, named.
	two, _ := Render([]byte("::: chart line stats:max\nlabels: A, B\nWeb: 1, 4\nApp: 2, 3\n:::\n"))
	if !strings.Contains(string(two), ">Web max 4<") || !strings.Contains(string(two), ">App max 3<") {
		t.Error("per-series stat lines missing")
	}
	styled, err := Render([]byte("::: chart bar lines:\"Target: 5\" line-color:#ef4444 label-color:#b91c1c label-position:left\nA: 1\n:::\n"))
	if err != nil || !strings.Contains(string(styled), `stroke="#ef4444"`) || !strings.Contains(string(styled), `text-anchor="start"`) || !strings.Contains(string(styled), "fill:#b91c1c") {
		t.Errorf("styled marker line: %v", err)
	}
	center, _ := Render([]byte("::: chart bar lines:\"Target: 5\" label-position:center\nA: 1\n:::\n"))
	if !strings.Contains(string(center), `text-anchor="middle" font-size="11" font-weight="600"`) {
		t.Error("centered label missing")
	}
	for src, want := range map[string]string{
		"::: chart pie lines:\"T: 1\"\nA: 1\n:::\n":                      "pie",
		"::: chart bar lines:\"Target 50\"\nA: 1\n:::\n":                 "Label: value",
		"::: chart bar lines:\"T: x\"\nA: 1\n:::\n":                      "not a number",
		"::: chart bar stats:mode\nA: 1\n:::\n":                          "average, median, min, max",
		"::: chart bar lines:\"T: 1\" label-position:top\nA: 1\n:::\n":   "left, center or right",
		"::: chart bar lines:\"T: 1\" line-color:\"red;}\"\nA: 1\n:::\n": "unsafe CSS value",
	} {
		if _, err := Render([]byte(src)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: want error with %q, got %v", src, want, err)
		}
	}
}

func TestPagesBlock(t *testing.T) {
	dir := t.TempDir()
	for name, src := range map[string]string{
		"index.orna":    "::: pages 2 per-page:2\n",
		"b-report.orna": "---\ntitle: Q1 <Report>\ncard:\n  description: Numbers\n  image: img/q1.png\n  icon: rocket\n---\n# Ignored\n",
		"d-emoji.md":    "---\nseo:\n  description: From SEO\ncard:\n  icon: \"🧪\"\n---\n",
		"a-notes.md":    "# Notes\n",
		"c plain.orna":  "text\n",
		"_partial.orna": "# Partial\n",
		"data.csv":      "a,b\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	out, err := RenderFile(filepath.Join(dir, "index.orna"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	for _, w := range []string{`href="./a-notes.md"><div class="orna-title">Notes</div></a>`,
		`<div class="orna-title">Q1 &lt;Report&gt;</div><p>Numbers</p>`, `href="./c%20plain.orna"><div class="orna-title">c plain</div>`,
		"--cols:2", ".orna-card{", ".orna-grid{", `data-per-page="2"`, ".orna-pager", `<img class="orna-card-image" src="img/q1.png" alt="" loading="lazy">`,
		`<div class="orna-card-icon" aria-hidden="true">&#x1f680;</div>`, `<div class="orna-card-icon" aria-hidden="true">🧪</div>`, "<p>From SEO</p>"} {
		if !strings.Contains(s, w) {
			t.Errorf("missing %q", w)
		}
	}
	if strings.Index(s, "a-notes") > strings.Index(s, "b-report") {
		t.Error("cards not sorted by file name")
	}
	if _, err := RenderFile(filepath.Join(dir, "b-report.orna")); err != nil {
		t.Errorf("a page with card: must render: %v", err)
	}
	os.WriteFile(filepath.Join(dir, "index.orna"), []byte("::: pages sort:desc\n"), 0o644)
	if out, err = RenderFile(filepath.Join(dir, "index.orna")); err != nil || strings.Index(string(out), "a-notes") < strings.Index(string(out), "b-report") {
		t.Errorf("sort:desc: %v", err)
	}
	for _, bad := range []string{"Partial", "data.csv", "index.orna", "Ignored"} {
		if strings.Contains(s, bad) {
			t.Errorf("should not list %q", bad)
		}
	}
	for src, want := range map[string]string{"---\ncard:\n  image: javascript:alert(1)\n---\n": "unsafe link", "": "per-page must be 1-1000", "x": "sort must be asc or desc"} {
		os.WriteFile(filepath.Join(dir, "e.orna"), []byte(src), 0o644)
		index := "::: pages\n"
		if src == "" {
			index = "::: pages per-page:0\n"
		}
		if src == "x" {
			index = "::: pages sort:random\n"
		}
		os.WriteFile(filepath.Join(dir, "index.orna"), []byte(index), 0o644)
		if _, err := RenderFile(filepath.Join(dir, "index.orna")); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want %q, got %v", want, err)
		}
	}
}

func TestChartManyPoints(t *testing.T) {
	var labels, vals, pie []string
	for i := 1; i <= 1000; i++ {
		labels = append(labels, fmt.Sprintf("D%d", i))
		vals = append(vals, fmt.Sprint(i%97))
	}
	for i := 1; i <= 40; i++ {
		pie = append(pie, fmt.Sprint(i))
	}
	data := "labels: " + strings.Join(labels, ", ") + "\nA: " + strings.Join(vals, ", ") + "\nB: " + strings.Join(vals, ", ") + "\n:::\n"
	for _, kind := range []string{"bar", "bar stacked", "line", "area stacked"} {
		out, err := RenderBody("::: chart " + kind + "\n" + data)
		if err != nil {
			t.Fatal(err)
		}
		if n := strings.Count(out, ">D"); n > 40 || n < 5 {
			t.Errorf("%s: want 5-40 x labels for 1000 points, got %d", kind, n)
		}
		if strings.Contains(out, `width="-`) || strings.Contains(out, "<circle") {
			t.Errorf("%s: dense charts need positive bar widths and no point markers", kind)
		}
	}
	out, err := RenderBody("::: chart donut\nlabels: " + strings.Join(labels[:40], ", ") + "\nShare: " + strings.Join(pie, ", ") + "\n:::\n")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "+30 more") || strings.Contains(out, ">D12 (") {
		t.Errorf("donut legend must stop at what fits and count the rest")
	}
}

func TestChartLongLabels(t *testing.T) {
	long := "Q2 with an extraordinarily long label that never seems to end at all"
	out, err := RenderBody("::: chart bar lines:\"" + long + ": 140\"\nlabels: Q1, " + long + ", Q3\n" + long + ": 1, 2, 3\nB: 1, 2, 3\n:::\n\n::: chart donut\nlabels: " + long + ", B\nShare: 1, 2\n:::\n")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(out, ">Q1<")+strings.Count(out, ">Q3<") != 2 || !strings.Contains(out, ">Q2 with") {
		t.Errorf("a few labels must all show, the long one shortened")
	}
	if strings.Contains(out, `">`+long) || strings.Count(out, "<title>"+long+"</title>") != 3 || !strings.Contains(out, "… 140<title>"+long+" 140</title>") {
		t.Errorf("long axis, legend, line and donut labels must be shortened and keep the whole text as a tooltip")
	}
}
