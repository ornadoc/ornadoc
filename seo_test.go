package ornadoc

import (
	"strings"
	"testing"
)

// SEO front matter keys become <meta> tags, escaped, with unsafe URLs refused.
func TestSEOFrontMatter(t *testing.T) {
	tests := []struct {
		name, front, wantErr string
		want, notWant        []string
	}{
		{"all keys", `title: Pricing
Seo:
  Description: "Plans & prices"
  keywords: pdf, slides
  author: Ana
  image: https://ex.com/card.png
  url: https://ex.com/pricing.html
  lang: de
  robots: noindex
theme:
  name: light`, "", []string{
			`<html lang="de"`,
			`<meta name="description" content="Plans &amp; prices">`,
			`<meta name="keywords" content="pdf, slides">`,
			`<meta name="author" content="Ana">`,
			`<meta name="robots" content="noindex">`,
			`<link rel="canonical" href="https://ex.com/pricing.html">`,
			`<meta property="og:title" content="Pricing">`,
			`<meta property="og:description" content="Plans &amp; prices">`,
			`<meta property="og:image" content="https://ex.com/card.png">`,
			`<meta property="og:url" content="https://ex.com/pricing.html">`,
			`<meta name="twitter:card" content="summary_large_image">`,
		}, nil},
		{"none set: no extra tags", "title: X", "", []string{`<html lang="en"`, `<meta property="og:title" content="X">`},
			[]string{`name="description"`, `og:image`, `canonical`, `twitter:card`}},
		{"escapes quotes", "seo:\n  description: 'a\"><script>x'", "", []string{`content="a&#34;&gt;&lt;script&gt;x"`}, []string{"<script>x"}},
		{"bad image scheme", "seo:\n  image: javascript:alert(1)", "unsafe", nil, nil},
		{"bad url scheme", "seo:\n  url: data:text/html,x", "unsafe", nil, nil},
		{"flat keys are not seo", "description: x\nimage: https://ex.com/a.png", "under vars:", nil, nil},
		{"vars are not seo", "vars:\n  description: x\n  image: https://ex.com/a.png", "", nil, []string{`name="description"`, "og:image"}},
		{"group ends at an unindented line", "seo:\n  author: Ana\nvars:\n  description: x", "", []string{`name="author"`}, []string{`name="description"`}},
		{"bad lang", "seo:\n  lang: 'en\"><x'", "lang", nil, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, err := Render([]byte("---\n" + tt.front + "\n---\nx\n"))
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("want error %q, got %v", tt.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			for _, w := range tt.want {
				if !strings.Contains(string(out), w) {
					t.Errorf("missing %s", w)
				}
			}
			for _, w := range tt.notWant {
				if strings.Contains(string(out), w) {
					t.Errorf("unexpected %s", w)
				}
			}
		})
	}
}

// The website: group (usually in .ornarc) gives every page a name, a favicon
// and default seo values; a page's own seo: keys win one by one.
func TestWebsiteDefaults(t *testing.T) {
	site := "website:\n  name: Acme\n  favicon: /img/icon.png\n  description: Default text\n  image: https://ex.com/d.png\n  lang: fr\n  url: https://ex.com/\n"
	tests := []struct {
		name, front string
		opts        Options
		want, not   []string
	}{
		{"defaults fill a page without seo", site, Options{}, []string{
			`<html lang="fr"`,
			`<link rel="icon" href="/img/icon.png">`,
			`<meta property="og:site_name" content="Acme">`,
			`<meta name="description" content="Default text">`,
			`<meta property="og:image" content="https://ex.com/d.png">`,
		}, []string{`canonical`, `og:url`}}, // one url for every page would be wrong
		{"page seo wins key by key", site + "seo:\n  description: Own text\n", Options{}, []string{
			`<meta name="description" content="Own text">`,
			`<meta property="og:image" content="https://ex.com/d.png">`,
		}, []string{"Default text"}},
		{"favicon relative to the site root", site, Options{Site: true, SiteRoot: "../"},
			[]string{`<link rel="icon" href="../img/icon.png">`}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, err := RenderWith([]byte("---\n"+tt.front+"---\nx\n"), tt.opts)
			if err != nil {
				t.Fatal(err)
			}
			out := string(res.HTML)
			for _, w := range tt.want {
				if !strings.Contains(out, w) {
					t.Errorf("missing %s", w)
				}
			}
			for _, w := range tt.not {
				if strings.Contains(out, w) {
					t.Errorf("unexpected %s", w)
				}
			}
		})
	}
	if _, err := Render([]byte("---\nwebsite:\n  favicon: javascript:x\n---\nx\n")); err == nil || !strings.Contains(err.Error(), "unsafe") {
		t.Errorf("want unsafe favicon error, got %v", err)
	}
}

// website.noindex marks the listed folders, pages and patterns noindex; a
// page's own seo: robots wins, and a bad pattern is an error.
func TestWebsiteNoindex(t *testing.T) {
	const list = "website:\n  noindex: examples/, /drafts/*.orna, secret.orna\n"
	tests := []struct {
		page, front string
		noindex     bool
	}{
		{"examples/demo.orna", "", true},
		{"examples/deep/a.orna", "", true},
		{"drafts/x.orna", "", true},
		{"secret.orna", "", true},
		{"index.orna", "", false},
		{"examples.orna", "", false},
		{"drafts/sub/x.orna", "", false},
		{"examples/demo.orna", "seo:\n  robots: index, follow\n", false},
	}
	for _, tt := range tests {
		out, err := RenderWith([]byte("---\n"+list+tt.front+"---\nx\n"), Options{Page: tt.page})
		if err != nil {
			t.Fatal(tt.page, err)
		}
		if got := strings.Contains(string(out.HTML), `<meta name="robots" content="noindex">`); got != tt.noindex {
			t.Errorf("%s %q: noindex %v, want %v", tt.page, tt.front, got, tt.noindex)
		}
	}
	if _, err := RenderWith([]byte("---\nwebsite:\n  noindex: \"[\"\n---\nx\n"), Options{Page: "a.orna"}); err == nil || !strings.Contains(err.Error(), "website.noindex") {
		t.Errorf("bad pattern: got %v", err)
	}
}
