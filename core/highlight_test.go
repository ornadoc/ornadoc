package core

import (
	"html"
	"regexp"
	"strings"
	"testing"
	"time"
)

// Unknown fence languages render as plain code, as the highlighter does, but
// without chroma's slow filename search on every block.
func TestHighlightUnknownLanguage(t *testing.T) {
	for _, tc := range []struct{ src, want string }{
		{"```nolang\na <b>\n```\n", "<pre><code class=\"language-nolang\">a &lt;b&gt;\n</code></pre>\n"},
		{"```\nplain\n```\n", "<pre><code>plain\n</code></pre>\n"},
		{"```go\nfunc f() {}\n```\n", `<span style="color:#ff7b72">func</span>`},
	} {
		got, err := RenderBody(tc.src)
		if err != nil || !strings.Contains(got, tc.want) {
			t.Errorf("%q:\n got %q\nwant %q (%v)", tc.src, got, tc.want, err)
		}
	}
	src := strings.Repeat("```nolang\nx\n```\n\n", 50)
	start := time.Now()
	if _, err := RenderBody(src); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d > 100*time.Millisecond { // was ~7 ms a block
		t.Errorf("50 unknown-language blocks took %s", d)
	}
}

var tagsRe = regexp.MustCompile(`<[^>]*>`)

// Colors of the github-dark style that code in Markdown and Ornadoc gets.
const (
	markColor  = `<span style="color:#ff7b72">`                  // ###, :::, list bullets and fences
	titleColor = `<span style="color:#79c0ff">`                  // a heading's text
	nameColor  = `<span style="color:#7ee787">`                  // block and element names
	keyColor   = `<span style="color:#79c0ff">`                  // option names
	valueColor = `<span style="color:#a5d6ff">`                  // option values and code
	varColor   = `<span style="color:#ffa657">`                  // {{variables}}
	h1Color    = `<span style="color:#79c0ff;font-weight:bold">` // a page title
)

func TestHighlightMarkdownAndOrna(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		want, not []string
	}{
		{"heading", "### Text", []string{markColor + "###</span>", titleColor + " Text</span>"}, nil},
		{"title", "# Text", []string{markColor + "#</span>", h1Color + " Text</span>"}, nil},
		{"list", "- [x] a `b`", []string{markColor + "-</span>", markColor + "[x]</span>", valueColor + "`b`</span>"}, nil},
		{"bold at line start", "**a** b", []string{`<span style="font-weight:bold">**a**</span>`}, nil},
		{"file patterns", "*.orna and *.md", nil, []string{"italic"}},
		{"block", "::: chart class:abc", []string{markColor + ":::</span>", nameColor + "chart</span>", keyColor + "class</span>", valueColor + "abc</span>"}, nil},
		{"block end", "::: note\nx\n:::", []string{"x\n</span></span>", markColor + ":::</span>"}, nil},
		{"quoted value", `::: card title:"a: b" wide`, []string{keyColor + "title</span>", valueColor + "&#34;a: b&#34;</span> wide"}, nil},
		{"address value", "::: card link:https://a.b/c:d", []string{valueColor + "https://a.b/c:d</span>"}, nil},
		{"inline", ":badge[New]{color:red} {{name}}", []string{nameColor + ":badge</span>", keyColor + "color</span>", valueColor + "red</span>", varColor + "{{name}}</span>"}, nil},
		{"front matter", "---\ntitle: A\n---\n# B", []string{`>title</span>`, markColor + "#</span>"}, nil},
		{"fence options", "```csv title:\"x\"\na,1\n```\n## B", []string{nameColor + "csv</span>", keyColor + "title</span>", valueColor + "a</span>,", markColor + "##</span>"}, nil},
		{"code in a fence", "```bash\n# note\n```", []string{`<span style="color:#8b949e;font-style:italic"># note`}, []string{markColor + "#</span>"}},
		{"markdown in a fence", "```md\n### A\n::: note\n```", []string{markColor + "###</span>", nameColor + "note</span>"}, nil},
		{"open fence", "```csv\n# a", []string{markColor + "```</span>", "# a"}, []string{markColor + "#</span>"}},
	} {
		for _, lang := range []string{"md", "markdown", "orna"} {
			got, err := RenderBody("````" + lang + "\n" + tc.src + "\n````\n")
			if err != nil {
				t.Fatalf("%s, %s: %v", tc.name, lang, err)
			}
			for _, want := range tc.want {
				if !strings.Contains(got, want) {
					t.Errorf("%s, %s: no %q in\n%s", tc.name, lang, want, got)
				}
			}
			for _, not := range tc.not {
				if strings.Contains(got, not) {
					t.Errorf("%s, %s: unwanted %q in\n%s", tc.name, lang, not, got)
				}
			}
			text := html.UnescapeString(tagsRe.ReplaceAllString(got, ""))
			if strings.TrimSpace(text) != tc.src {
				t.Errorf("%s, %s: text changed to %q", tc.name, lang, text)
			}
		}
	}
}

// Documents are untrusted: input made to be slow must not hang a build. Four
// times the input may take about four times as long, not sixteen.
func TestHighlightOrnaIsLinear(t *testing.T) {
	took := func(src string) time.Duration {
		start := time.Now()
		if _, err := RenderBody("~~~~orna\n" + src + "\n~~~~\n"); err != nil {
			t.Fatal(err)
		}
		return time.Since(start)
	}
	for _, unit := range []string{"```a b\n", "<!-- ", "[", "**a ", "*a ", "{{", ":a[", ":a[b]{", "[a](b "} {
		var growth float64
		for range 3 { // a busy machine can spoil one measurement
			growth = float64(took(strings.Repeat(unit, 2000))) / float64(took(strings.Repeat(unit, 500)))
			if growth < 8 {
				break
			}
		}
		if growth >= 8 {
			t.Errorf("%q: 4 times the input took %.1f times as long", unit, growth)
		}
	}
	var nested strings.Builder
	for i := 300; i > 3; i-- {
		nested.WriteString(strings.Repeat("`", i) + "md\n")
	}
	if d := took(nested.String()); d > 2*time.Second {
		t.Errorf("nested fences took %s", d)
	}
}
