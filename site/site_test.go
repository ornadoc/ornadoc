package site

import (
	"bytes"
	"fmt"
	"hash/crc32"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/ornadoc/ornadoc/blocks"
	_ "github.com/ornadoc/ornadoc/fences"
)

func write(t testing.TB, root, rel, s string) {
	t.Helper()
	p := filepath.Join(root, rel)
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t testing.TB, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestBuild(t *testing.T) {
	src := t.TempDir()
	write(t, src, "_nav.orna", "[Home](/) [Guide](/docs/guide.orna#start) [Ext](https://x.io)\n")
	write(t, src, "index.orna", "---\ntitle: Home\n---\n::: include file:/_nav.orna\n\n::: search\n\nWelcome to **Ornadoc**.\n")
	write(t, src, "docs/guide.md", "::: include file:/_nav.orna\n\n# Guide\n\n## Start\n\n![logo](/img/logo.svg)\n\n```math\n\\frac{a}{b}\n```\n\n```\nflowchart LR\n```\n")
	write(t, src, "img/logo.svg", "<svg/>")
	write(t, src, ".env", "SECRET=1")
	out := filepath.Join(src, "dist") // inside the source: must be skipped
	var log bytes.Buffer
	if err := Build(src, out, &log); err != nil {
		t.Fatal(err)
	}
	guide := read(t, filepath.Join(out, "docs", "guide.html"))
	for _, w := range []string{`href="../index.html"`, `href="../docs/guide.html#start"`, `href="https://x.io"`, `src="../img/logo.svg?v=`,
		`<meta name="orna-root" content="../">`, `<script src="../_orna/fence-math.js?v=`} {
		if !strings.Contains(guide, w) {
			t.Errorf("guide missing %q", w)
		}
	}
	if strings.Contains(guide, "window.MathJax=") {
		t.Error("big scripts should be separate files in site mode")
	}
	index := read(t, filepath.Join(out, "index.html"))
	if !strings.Contains(index, `href="./docs/guide.html#start"`) || !strings.Contains(index, `<script src="_orna/block-search.js?v=`) {
		t.Error("index links or search script wrong")
	}
	math := read(t, filepath.Join(out, "_orna", "fence-math.js"))
	if !strings.Contains(math, "window.MathJax=") {
		t.Error("math script not written")
	}
	if v := fmt.Sprintf(`/fence-math.js?v=%08x"`, crc32.ChecksumIEEE([]byte(math))); !strings.Contains(guide, v) {
		t.Errorf("the script's URL should have the hash of its content: %s", v)
	}
	idx := read(t, filepath.Join(out, "_orna", "search-index.js"))
	if !strings.Contains(idx, `"url":"./docs/guide.html","title":"Guide"`) || !strings.Contains(idx, `"title":"Home"`) || strings.Contains(idx, "flowchart") {
		t.Errorf("search index: %s", idx)
	}
	for _, missing := range []string{"_nav.html", ".env", "dist/index.html"} {
		if _, err := os.Stat(filepath.Join(out, missing)); err == nil {
			t.Errorf("%s should not be in the output", missing)
		}
	}
	if read(t, filepath.Join(out, "img", "logo.svg")) != "<svg/>" {
		t.Error("asset not copied")
	}

	// one broken page fails the build and nothing new is written
	write(t, src, "bad.orna", "::: nope\n")
	write(t, src, "bad2.orna", "::: box\n")
	err := Build(src, filepath.Join(t.TempDir(), "out2"), &log)
	if err == nil || !strings.Contains(err.Error(), "bad.orna: line 1: unknown block") || !strings.Contains(err.Error(), "bad2.orna") {
		t.Fatalf("want both page errors, got %v", err)
	}
	if err := Build(src, src, &log); err == nil {
		t.Error("output == source must be rejected")
	}
	var check bytes.Buffer
	if n, _ := Check(src, &check); n != 2 || !strings.Contains(check.String(), "ok   "+filepath.Join(src, "index.orna")) {
		t.Errorf("check: %d\n%s", n, check.String())
	}
}

// A site folder can hold symlinks (a cloned repo, a shared asset), but a
// build never publishes them, so nothing from outside the folder leaks out.
func TestBuildSkipsSymlinks(t *testing.T) {
	outside := t.TempDir()
	write(t, outside, "secret.txt", "SECRET")
	write(t, outside, "secret.orna", "SECRET")
	src := t.TempDir()
	write(t, src, "index.orna", "# Home")
	if err := os.Symlink(filepath.Join(outside, "secret.txt"), filepath.Join(src, "logo.png")); err != nil {
		t.Skip("symlinks not supported:", err)
	}
	os.Symlink(filepath.Join(outside, "secret.orna"), filepath.Join(src, "evil.orna"))
	out := filepath.Join(t.TempDir(), "out")
	if err := Build(src, out, io.Discard); err != nil {
		t.Fatal(err)
	}
	if read(t, filepath.Join(out, "index.html")) == "" {
		t.Fatal("control: index.html not built")
	}
	filepath.WalkDir(out, func(p string, d fs.DirEntry, _ error) error {
		if d != nil && !d.IsDir() && strings.Contains(read(t, p), "SECRET") {
			t.Errorf("%s holds the outside file", p)
		}
		return nil
	})
}

// Search results link to root+url; with an empty root a page file named
// "javascript:x.orna" must still give a relative link.
func TestSearchIndexURLsAreRelative(t *testing.T) {
	src := t.TempDir()
	write(t, src, "index.orna", "# Home")
	if err := os.WriteFile(filepath.Join(src, "javascript:alert(1).orna"), []byte("# Evil"), 0o644); err != nil {
		t.Skip("file system does not allow ':' in names:", err)
	}
	routes, err := LoadRoutes(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range Index(src, routes) {
		if !strings.HasPrefix(e.URL, "./") {
			t.Errorf("url %q is not relative", e.URL)
		}
	}
}

// A .ornarc at the top of a site styles every page and is never published.
func TestSiteUsesConfig(t *testing.T) {
	t.Setenv("ORNA_CONFIG", "")
	src := t.TempDir()
	write(t, src, ".ornarc", "theme:\n  accent: #be185d\nvars:\n  company: Acme\n")
	write(t, src, "index.orna", "# Home {{company}}")
	write(t, src, "docs/a.orna", "---\ntheme:\n  accent: #2563eb\n---\n# A {{company}}")
	out := filepath.Join(t.TempDir(), "out")
	if err := Build(src, out, io.Discard); err != nil {
		t.Fatal(err)
	}
	if s := read(t, filepath.Join(out, "index.html")); !strings.Contains(s, "--accent:#be185d") || !strings.Contains(s, "Home Acme") {
		t.Error("index: config not applied")
	}
	if s := read(t, filepath.Join(out, "docs", "a.html")); !strings.Contains(s, "--accent:#2563eb") || !strings.Contains(s, "A Acme") {
		t.Error("docs/a: page values must win, config values still apply")
	}
	if _, err := os.Stat(filepath.Join(out, ".ornarc")); err == nil {
		t.Error(".ornarc must not be published")
	}
}

// website: clean-urls writes x.md as x/index.html and links to it as x/;
// permalink: moves one page, and its relative links still find their files.
func TestCleanURLsAndPermalinks(t *testing.T) {
	t.Setenv("ORNA_CONFIG", "")
	src := t.TempDir()
	write(t, src, ".ornarc", "website:\n  clean-urls: true\n")
	write(t, src, "index.md", "[About](about.md) [Post](blog/post.md#top) [Docs](docs/) ![i](img.png)")
	write(t, src, "about.md", "[Home](index.md) [Home2](/) ![i](img.png)")
	write(t, src, "docs/index.md", "[Post](../blog/post.md)")
	write(t, src, "blog/post.md", "---\npermalink: /hello/\n---\n[About](../about.md) ![p](pic.png)")
	write(t, src, "img.png", "x")
	write(t, src, "blog/pic.png", "x")
	out := filepath.Join(t.TempDir(), "out")
	if err := Build(src, out, io.Discard); err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{
		"index.html":       {`href="./about/"`, `href="./hello/#top"`, `href="./docs/"`, `src="img.png?v=`},
		"about/index.html": {`href="../"`, `src="../img.png?v=`},
		"docs/index.html":  {`href="../hello/"`},
		"hello/index.html": {`href="../about/"`, `src="../blog/pic.png?v=`},
	}
	for f, subs := range want {
		page := read(t, filepath.Join(out, f))
		for _, sub := range subs {
			if !strings.Contains(page, sub) {
				t.Errorf("%s: missing %s", f, sub)
			}
		}
	}
	if s := read(t, filepath.Join(out, "about", "index.html")); strings.Count(s, `href="../"`) < 2 {
		t.Error("about: both home links must point to ../")
	}
	if idx := read(t, filepath.Join(out, "_orna", "search-index.js")); !strings.Contains(idx, `"./hello/"`) {
		t.Error("search index must use the permalink")
	}
}

// Without clean-urls a permalink without a slash gets .html.
func TestPermalinkPlain(t *testing.T) {
	t.Setenv("ORNA_CONFIG", "")
	src := t.TempDir()
	write(t, src, "index.md", "[P](docs/p.md)")
	write(t, src, "docs/p.md", "---\npermalink: /p\n---\n# P")
	out := filepath.Join(t.TempDir(), "out")
	if err := Build(src, out, io.Discard); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(read(t, filepath.Join(out, "index.html")), `href="./p.html"`) {
		t.Error("link must follow the permalink")
	}
	read(t, filepath.Join(out, "p.html"))
}

// Permalinks are confined to the output folder, safe in an href and unique.
func TestBadPermalinks(t *testing.T) {
	t.Setenv("ORNA_CONFIG", "")
	for _, p := range []string{"x", "/a\"b", "/a b", "/_orna/x.js", "javascript:x"} {
		src := t.TempDir()
		write(t, src, "index.md", "---\npermalink: '"+p+"'\n---\n# X")
		if _, err := LoadRoutes(src); err == nil {
			t.Errorf("permalink %q accepted", p)
		}
	}
	src := t.TempDir()
	write(t, src, "a.md", "---\npermalink: /../../etc/x.html\n---\n# X")
	routes, err := LoadRoutes(src)
	if err != nil || routes["a.md"] != "etc/x.html" {
		t.Errorf("got %v %v, want etc/x.html inside the site", routes, err)
	}
	write(t, src, "b.md", "---\npermalink: /etc/x.html\n---\n# X")
	if _, err := LoadRoutes(src); err == nil {
		t.Error("two pages at one URL must fail")
	}
}

// A page published at the path of a copied file stops the build, nothing written.
func TestPageClashesWithFile(t *testing.T) {
	t.Setenv("ORNA_CONFIG", "")
	src := t.TempDir()
	write(t, src, "blog/post.md", "---\npermalink: /hello.html\n---\n# Post")
	write(t, src, "hello.html", "<p>static</p>")
	out := filepath.Join(t.TempDir(), "out")
	err := Build(src, out, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "blog/post.md") || !strings.Contains(err.Error(), "hello.html") {
		t.Fatalf("got %v, want a clash naming both", err)
	}
	if _, err := os.Stat(out); err == nil {
		t.Error("nothing must be written on a clash")
	}
}

// orna check reports the same clash, and Clash spots it for one page (preview).
func TestCheckAndClashFindClash(t *testing.T) {
	t.Setenv("ORNA_CONFIG", "")
	src := t.TempDir()
	write(t, src, ".ornarc", "website:\n  clean-urls: true\n")
	write(t, src, "about.md", "# About")
	write(t, src, "about/index.html", "<p>static</p>")
	write(t, src, "ok.md", "# Ok")
	var b bytes.Buffer
	if n, err := Check(src, &b); err != nil || n != 1 || !strings.Contains(b.String(), "about/index.html") {
		t.Errorf("check: %d %v\n%s", n, err, b.String())
	}
	routes, _ := LoadRoutes(src)
	if Clash(src, "about.md", routes) == nil || Clash(src, "ok.md", routes) != nil {
		t.Error("Clash must flag about.md only")
	}
}

// Pages render concurrently: run with -race. Results and errors keep page order.
func TestBuildManyPagesConcurrently(t *testing.T) {
	src := t.TempDir()
	write(t, src, "_part.orna", "Shared {{title}} part.\n")
	for i := range 30 {
		write(t, src, fmt.Sprintf("p%02d.orna", i), fmt.Sprintf("---\ntitle: Page %d\n---\n::: toc\n:::\n\n## Code\n\n```go\nfunc main() { println(%d) }\n```\n\n::: include file:/_part.orna\n\n::: chart bar\nA: 1\nB: %d\n:::\n", i, i, i+1))
	}
	out := filepath.Join(t.TempDir(), "out")
	if err := Build(src, out, io.Discard); err != nil {
		t.Fatal(err)
	}
	if got := read(t, filepath.Join(out, "p07.html")); !strings.Contains(got, "Shared Page 7 part.") || !strings.Contains(got, "<svg") {
		t.Errorf("p07.html is not the page's own render:\n%s", got)
	}
	index := read(t, filepath.Join(out, "_orna", "search-index.js"))
	if strings.Count(index, `"url":`) != 30 {
		t.Errorf("search index should list 30 pages: %s", index)
	}
	write(t, src, "p03.orna", "::: nope\n:::\n")
	write(t, src, "p21.orna", "::: nope\n:::\n")
	err := Build(src, filepath.Join(t.TempDir(), "out2"), io.Discard)
	if err == nil || strings.Index(err.Error(), "p03.orna") > strings.Index(err.Error(), "p21.orna") {
		t.Errorf("errors should list p03 before p21, got %v", err)
	}
}

// Page ids come from source paths; two paths that slug the same are an error,
// so every page of a site keeps a unique id.
func TestPageIDs(t *testing.T) {
	src := t.TempDir()
	write(t, src, "index.orna", "# Home\n")
	write(t, src, "docs/intro.md", "# Intro\n")
	out := filepath.Join(t.TempDir(), "out")
	if err := Build(src, out, io.Discard); err != nil {
		t.Fatal(err)
	}
	if got := read(t, filepath.Join(out, "docs", "intro.html")); !strings.Contains(got, `<main id="page-docs-intro" class="orna-page">`) {
		t.Errorf("docs/intro.html has no page id:\n%s", got)
	}
	if got := read(t, filepath.Join(out, "index.html")); !strings.Contains(got, `<main id="page-index" class="orna-page">`) {
		t.Errorf("index.html has no page id:\n%s", got)
	}
	write(t, src, "docs-intro.orna", "# Clash\n")
	if _, err := LoadRoutes(src); err == nil || !strings.Contains(err.Error(), "page-docs-intro") {
		t.Errorf("want a page id clash, got %v", err)
	}
}

// draft: true pages are rendered (so they still fail on errors) but not
// written, not in the search index and not in ::: pages; preview shows them
// with a Draft badge.
func TestDrafts(t *testing.T) {
	src := t.TempDir()
	write(t, src, "blog/index.orna", "::: pages\n")
	write(t, src, "blog/live.orna", "# Live post\n")
	write(t, src, "blog/wip.orna", "---\ndraft: true\n---\n# Secret plans\n")
	out := t.TempDir()
	var log bytes.Buffer
	if err := Build(src, out, &log); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(out, "blog", "wip.html")); !os.IsNotExist(err) {
		t.Errorf("draft was written: %v", err)
	}
	if index := read(t, filepath.Join(out, "blog", "index.html")); strings.Contains(index, "wip") || !strings.Contains(index, "live") {
		t.Error("::: pages should list live.orna and leave out the draft")
	}
	if strings.Contains(read(t, filepath.Join(out, "_orna", "search-index.js")), "Secret plans") {
		t.Error("draft is in the search index")
	}
	if !strings.Contains(log.String(), "built 2 pages") || !strings.Contains(log.String(), "(1 drafts left out)") {
		t.Errorf("log: %s", log.String())
	}
	if strings.Contains(read(t, filepath.Join(out, "blog", "live.html")), `class="orna-draft"`) {
		t.Error("a live page has the Draft badge")
	}

	routes, err := LoadRoutes(src)
	if err != nil {
		t.Fatal(err)
	}
	res, err := RenderPage(src, "blog/wip.orna", routes)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(res.HTML), `class="orna-draft" role="note"`) {
		t.Error("preview of a draft has no Draft badge")
	}
	if res, err = RenderPage(src, "blog/index.orna", routes); err != nil || !strings.Contains(string(res.HTML), "wip") {
		t.Errorf("preview ::: pages should list the draft (err %v)", err)
	}

	write(t, src, "blog/broken.orna", "---\ndraft: yes\n---\n")
	if err := Build(src, t.TempDir(), io.Discard); err == nil || !strings.Contains(err.Error(), "draft: must be true or false") {
		t.Errorf("draft: yes should fail, got %v", err)
	}
}

func TestWarnings(t *testing.T) {
	t.Setenv("ORNA_CONFIG", "")
	src := t.TempDir()
	write(t, src, "index.orna", "[Next](/next.orna) [Live](/live.orna) ![x](gone.png)\n")
	write(t, src, "live.orna", "# Live\n")
	write(t, src, "next.orna", "---\ndraft: true\n---\n[Other](/other.orna)\n")
	write(t, src, "other.orna", "---\ndraft: true\n---\n")
	var log strings.Builder
	if n, err := Check(src, &log); n != 0 || err != nil {
		t.Fatalf("warnings must not fail the check: %d %v", n, err)
	}
	var built strings.Builder
	if err := Build(src, t.TempDir(), &built); err != nil {
		t.Fatal(err)
	}
	for name, out := range map[string]string{"check": log.String(), "build": built.String()} {
		for _, want := range []string{"link to /next.orna, which is a draft", "image gone.png"} {
			if !strings.Contains(out, want) {
				t.Errorf("%s: missing %q in\n%s", name, want, out)
			}
		}
		if n := strings.Count(out, "warn "); n != 2 {
			t.Errorf("%s: %d warnings, want 2:\n%s", name, n, out)
		}
	}
}

// A site someone else made can ship an output folder with symlinks in it: a
// build must not write through them to files outside.
func TestBuildStaysInOutputFolder(t *testing.T) {
	setup := func(t *testing.T) (src, out, outside string) {
		src, outside = t.TempDir(), t.TempDir()
		write(t, src, "index.orna", "# Home\n")
		write(t, src, "a/data.txt", "from the site")
		write(t, outside, "data.txt", "mine")
		out = filepath.Join(src, "dist")
		if err := os.Mkdir(out, 0o755); err != nil {
			t.Fatal(err)
		}
		return src, out, outside
	}
	link := func(t *testing.T, target, name string) {
		if err := os.Symlink(target, name); err != nil {
			t.Skip(err)
		}
	}
	untouched := func(t *testing.T, outside string) {
		if b, _ := os.ReadFile(filepath.Join(outside, "data.txt")); string(b) != "mine" {
			t.Errorf("the file outside became %q", b)
		}
	}
	t.Run("file link", func(t *testing.T) {
		src, out, outside := setup(t)
		os.Mkdir(filepath.Join(out, "a"), 0o755)
		link(t, filepath.Join(outside, "data.txt"), filepath.Join(out, "a", "data.txt"))
		if err := Build(src, out, io.Discard); err == nil {
			t.Error("want an error")
		}
		untouched(t, outside)
	})
	t.Run("folder link", func(t *testing.T) {
		src, out, outside := setup(t)
		link(t, outside, filepath.Join(out, "a"))
		if err := Build(src, out, io.Discard); err == nil {
			t.Error("want an error")
		}
		untouched(t, outside)
	})
	t.Run("control: the output folder is a link", func(t *testing.T) {
		src, _, outside := setup(t)
		out := filepath.Join(t.TempDir(), "www")
		link(t, outside, out)
		if err := Build(src, out, io.Discard); err != nil {
			t.Fatal(err)
		}
		if b, _ := os.ReadFile(filepath.Join(outside, "a", "data.txt")); string(b) != "from the site" {
			t.Errorf("got %q", b)
		}
	})
}
