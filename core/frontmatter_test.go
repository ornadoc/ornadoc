package core

import (
	"reflect"
	"strings"
	"testing"
)

func TestNormalizeGroups(t *testing.T) {
	meta, _, _ := SplitFrontMatter("---\ntitle: Q4\nlayout: slides\ntheme:\n  name: ocean\n  accent: \"#0f766e\"\n  --brand: red\npdf:\n  size: letter\n  margin: 20mm\n  footer-right: Page {page}\nvars:\n  company: Acme\n  theme: Winter\nseo:\n  description: d\n---\n")
	got, err := normalize(meta)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"title": "Q4", "layout": "slides", "theme": "ocean", "accent": "#0f766e", "--brand": "red",
		"page-size": "letter", "margin": "20mm", "footer-right": "Page {page}",
		"vars.company": "Acme", "vars.theme": "Winter", "seo.description": "d",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v\nwant %v", got, want)
	}
	if v, ok := Var(got, "theme"); !ok || v != "Winter" {
		t.Errorf("a variable named theme is its own: %q %v", v, ok)
	}
	if v, _ := Var(got, "title"); v != "Q4" {
		t.Errorf("{{title}} falls back to the title: %q", v)
	}
	if _, ok := Var(got, "accent"); ok {
		t.Error("settings are not variables")
	}
}

func TestPluginSettings(t *testing.T) {
	want := map[string]string{
		"title": "T", "plugins.google-analytics.id": "G-1", "plugins.google-analytics.consent-text": "a: b",
		"plugins.other.x": "y", "seo.description": "d",
		"plugins.google-analytics": "", "plugins.other": "", // a plugin's own line
	}
	for name, src := range map[string]string{
		"map":  "---\nplugins:\n  google-analytics:\n    id: G-1\n    consent-text: \"a: b\"\n  other:\n    x: y\nseo:\n  description: d\ntitle: T\n---\n",
		"list": "---\nPlugins:\n  - google-analytics:\n      id: G-1\n      consent-text: \"a: b\"\n  - other:\n      x: y\nseo:\n  description: d\ntitle: T\n---\n",
	} {
		meta, _, _ := SplitFrontMatter(src)
		got, err := normalize(meta)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %v\nwant %v", name, got, want)
		}
	}
}

func TestNormalizeRejectsOldFlatKeys(t *testing.T) {
	for src, want := range map[string]string{
		"theme: ocean":        "theme:\n  name: ocean",
		"accent: red":         "move it under theme:",
		"--brand: red":        "move it under theme:",
		"page-size: A4":       "under pdf: as size:",
		"footer-right: x":     "move it under pdf:",
		"company: Acme":       "under vars:",
		"theme:\n  colour: x": "theme: unknown key colour",
		"pdf:\n  sise: A4":    "pdf: unknown key sise",
		"card:\n  img: x.png": "card: unknown key img",
	} {
		meta, _, _ := SplitFrontMatter("---\n" + src + "\n---\n")
		_, err := normalize(meta)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: got %v, want an error with %q", src, err, want)
		}
	}
}

// The example config (orna config) shows every key of these groups the engine
// accepts, set to its default or commented out, so new keys can't be forgotten.
func TestDefaultConfigListsEveryKey(t *testing.T) {
	for group, keys := range map[string]map[string]string{"theme": pageVars, "pdf": pdfKeys, "seo": seoKeys, "website": websiteKeys, "lint": lintKeys, "build": buildKeys} {
		_, section, ok := strings.Cut(strings.ReplaceAll(DefaultConfig, "\n# "+group+":", "\n"+group+":"), "\n"+group+":")
		section, _, _ = strings.Cut(section, "\n# ---")
		for k := range keys {
			if !ok || !strings.Contains(section, "\n  "+k+":") && !strings.Contains(section, "\n  # "+k+":") && !strings.Contains(section, "\n#   "+k+":") {
				t.Errorf("example config does not show %s: %s", group, k)
			}
		}
	}
	if !strings.Contains(DefaultConfig, "\n  name: light\n") {
		t.Error("example config does not show theme: name")
	}
	meta, _, _ := SplitFrontMatter("---\n" + DefaultConfig + "\n---\n")
	if _, err := normalize(meta); err != nil {
		t.Errorf("example config: %v", err)
	}
}

func TestCommentAfterValue(t *testing.T) {
	for in, want := range map[string]string{
		`light # light or dark`:            `light`,
		"A4\t# paper":                      `A4`,
		`"#db2777"   # brand`:              `#db2777`,
		`#6d28d9 # brand`:                  `#6d28d9`,
		`'a # b' # c`:                      `a # b`,
		`"a # b"`:                          `a # b`,
		`"say "hi"" # c`:                   `say "hi"`,
		`"Inter", sans-serif # font`:       `"Inter", sans-serif`,
		`light #`:                          `light`,
		`# only a comment`:                 ``,
		`#6d28d9`:                          `#6d28d9`,
		`Issue #42`:                        `Issue #42`,
		`C# guide`:                         `C# guide`,
		`linear-gradient(#fff, #eef)`:      `linear-gradient(#fff, #eef)`,
		`https://example.com/#top # start`: `https://example.com/#top`,
		`"unclosed`:                        `"unclosed`,
	} {
		meta, _, _ := SplitFrontMatter("---\nvars: # mine\n  x: " + in + "\n---\n")
		if got := meta["vars.x"]; got != want {
			t.Errorf("%s: got %q, want %q", in, got, want)
		}
	}
}
