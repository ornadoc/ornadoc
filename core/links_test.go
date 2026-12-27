package core

import (
	"regexp"
	"strings"
	"testing"
)

// eachLink must find exactly what the regexp it replaced found.
func TestEachLinkMatchesOldRegexp(t *testing.T) {
	old := regexp.MustCompile(`(href|src)="(/[^/"][^"]*|/|[^":#/][^":]*?)"`)
	mark := func(attr, u string) string { return "[" + attr + "|" + u + "]" }
	for _, in := range []string{
		``,
		`no links here`,
		`<a href="x.orna">x</a> <img src="/img/a.png"> <a href="/">home</a>`,
		`<a href="https://x.io">ext</a> <a href="#top">top</a> <a href="mailto:a@b">m</a>`,
		`<a href="">empty</a> <a href="//cdn.io/x.js">proto-relative</a>`,
		`<img data-src="lazy.png"> <a xhref="odd.orna"> <a href='single.orna'>`,
		`<a title="x" href="docs/a.md#b">a</a><a href="javascript:alert(1)">j</a>`,
		`href="a"src="b" href= "spaced" href="unclosed`,
		`<p>ends with href="</p>`, `src="`, `="x"`, `href="/`,
	} {
		want := old.ReplaceAllStringFunc(in, func(a string) string {
			m := old.FindStringSubmatch(a)
			return m[1] + `="` + mark(m[1], m[2]) + `"`
		})
		got := eachLink(in, mark)
		if got != want {
			t.Errorf("%q:\n got %q\nwant %q", in, got, want)
		}
	}
	if s := strings.Repeat("x", 100); eachLink(s, mark) != s {
		t.Error("a page without links must come back unchanged")
	}
}

// replaceSubmatches must give what ReplaceAllStringFunc + FindStringSubmatch gave.
func TestReplaceSubmatchesMatchesOld(t *testing.T) {
	fn := func(m []string) string { return "<" + strings.Join(m[1:], "|") + ">" }
	for _, re := range []*regexp.Regexp{headingRe, tocRe} {
		for _, in := range []string{
			``, `none`, `<h2 id="a">A <em>b</em></h2>x<h3 id="">e</h3><h1 id="z">Z</h1>`,
			TOC(3, "On <this> page") + `<nav id="t" class="orna-toc" data-depth="2" data-title=""></nav>`,
		} {
			want := re.ReplaceAllStringFunc(in, func(a string) string { return fn(re.FindStringSubmatch(a)) })
			if got := replaceSubmatches(re, in, fn); got != want {
				t.Errorf("%s on %q:\n got %q\nwant %q", re, in, got, want)
			}
		}
	}
}

func TestScheme(t *testing.T) {
	for u, want := range map[string]string{
		"https://a.b/c:d": "https", "mailto:a@b.c": "mailto", "JaVaScRiPt:alert(1)": "javascript", "java\nscript:x": "javascript",
		" \x01javascript:x": "javascript", "&#106;avascript:x": "javascript", "javascript&colon;x": "javascript", "a1+.-:x": "a1+.-",
		"": "", ":x": "", "1a:b": "", "+a:b": "", "a/b:c": "", "a?b:c": "", "#a:b": "", "page.md": "", "é:x": "", "aé:x": "",
	} {
		if got := scheme(u); got != want {
			t.Errorf("scheme(%q) = %q, want %q", u, got, want)
		}
	}
}
