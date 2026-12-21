package site

import (
	"html"
	"regexp"
	"strings"
	"testing"
)

// mainText and dropElements must give what the regexps they replaced gave.
func TestScansMatchOldRegexps(t *testing.T) {
	mainRe := regexp.MustCompile(`(?s)<main[^>]*>(.*)</main>`)
	skipRe := regexp.MustCompile(`(?s)<(script|style|svg|pre)\b.*?</(script|style|svg|pre)>`)
	for _, in := range []string{
		``, `<main>`, `</main><main>x`, `<main class="p">a</main>b</main>c`,
		"<body><main class=\"orna-page\">\n<h1>T</h1><p>text</p>\n</main><script>x</script></body>",
		`a<script>var x="</p>"</script>b<style>p{}</style>c<svg><g/></svg>d<pre>code</pre>e`,
		`<prefix>keep</prefix> <pre-x>gone</pre> <svgfoo>keep</svgfoo> <PRE>keep</PRE>`,
		`<pre>unclosed <svg>closed</svg> tail`, `<script>`, `<`, `x<`, `<pre class="a">x</pre>`,
		`<svg>a</svg>x<svg>b</svg>y<pre>c</pre>z<script>q</svg>w</script>v<style>`,
		`<pre>1</pre><pre>2</pre><svg><pre>3</pre></svg>4<script>5</script><script>6`,
	} {
		want := ""
		if m := mainRe.FindStringSubmatch(in); m != nil {
			want = m[1]
		}
		if got := mainText(in); got != want {
			t.Errorf("mainText(%q) = %q, want %q", in, got, want)
		}
		if got, want := dropElements(in), skipRe.ReplaceAllString(in, " "); got != want {
			t.Errorf("dropElements(%q)\n got %q\nwant %q", in, got, want)
		}
	}
}

// plain must give what the two regexps and the unescape it replaced gave.
func TestPlainMatchesOldRegexps(t *testing.T) {
	tagRe := regexp.MustCompile(`<[^>]+>`)
	spaceRe := regexp.MustCompile(`\s+`)
	old := func(s string) string {
		return strings.TrimSpace(spaceRe.ReplaceAllString(html.UnescapeString(tagRe.ReplaceAllString(s, " ")), " "))
	}
	for _, in := range []string{
		``, `  `, `plain`, `<p>a</p><p>b</p>`, "a\t\n\r\f\vb  c", `a&amp;b &lt;tag&gt; &nbsp;x&#160;y`,
		`<>`, `a<b`, `a<b>c<`, `<a href="x">link</a> text`, `caf\u00e9 \u00a0 \u2003 end`, "\u0085x",
		`&lt;script&gt;`, `x&#32;&#32;y`, `&#9;tab`, `<br/>line<br/>`,
	} {
		if got, want := plain(in), old(in); got != want {
			t.Errorf("plain(%q) = %q, want %q", in, got, want)
		}
	}
}
