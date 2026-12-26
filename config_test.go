package ornadoc

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ornadoc/ornadoc/core"
)

// A .ornarc holds front matter shared by many documents: the nearest one
// above a document applies, ORNA_CONFIG (or Options.Config) picks one
// explicitly, and a document's own front matter wins key by key.
func TestSharedConfig(t *testing.T) {
	t.Setenv("ORNA_CONFIG", "")
	base := t.TempDir()
	brand := "# Shared brand\ntheme:\n  accent: #be185d\n  --brand: #0f766e\nvars:\n  company: Acme Corp\npdf:\n  footer: {{company}} - {page}\n"
	os.WriteFile(filepath.Join(base, ".ornarc"), []byte(brand), 0o644)
	other := filepath.Join(t.TempDir(), "print.ornarc")
	os.WriteFile(other, []byte("theme:\n  accent: #111111\n"), 0o644)
	doc := filepath.Join(base, "projects", "q4", "report.orna")
	os.MkdirAll(filepath.Dir(doc), 0o755)

	render := func(t *testing.T, src string, o Options) string {
		t.Helper()
		os.WriteFile(doc, []byte(src), 0o644)
		if o.Dir == "" {
			o.Dir = filepath.Dir(doc)
		}
		r, err := RenderWith([]byte(src), o)
		if err != nil {
			t.Fatal(err)
		}
		return string(r.HTML)
	}
	tests := []struct {
		name, src, env string
		opts           Options
		want, notWant  []string
	}{
		{name: "nearest file above the document", src: "Made by {{company}}.\n",
			want: []string{"--accent:#be185d", "--brand:#0f766e", "Made by Acme Corp.", `content:"Acme Corp - " counter(page)`}},
		{name: "front matter wins key by key", src: "---\ntheme:\n  accent: #2563eb\n---\n{{company}}\n",
			want: []string{"--accent:#2563eb", "--brand:#0f766e", "Acme Corp"}, notWant: []string{"--accent:#be185d"}},
		{name: "ORNA_CONFIG replaces the nearest file", src: "x\n", env: other,
			want: []string{"--accent:#111111"}, notWant: []string{"--brand:#0f766e"}},
		{name: "Options.Config wins over ORNA_CONFIG", src: "x\n", env: filepath.Join(base, ".ornarc"), opts: Options{Config: other},
			want: []string{"--accent:#111111"}},
		{name: "comment lines are not keys", src: "x\n", notWant: []string{"Shared brand"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("ORNA_CONFIG", tt.env)
			out := render(t, tt.src, tt.opts)
			for _, w := range tt.want {
				if !strings.Contains(out, w) {
					t.Errorf("missing %q", w)
				}
			}
			for _, w := range tt.notWant {
				if strings.Contains(out, w) {
					t.Errorf("unexpected %q", w)
				}
			}
		})
	}

	t.Run("no file reference: no config", func(t *testing.T) {
		out, err := Render([]byte("{{company}}\n"))
		if err != nil || strings.Contains(string(out), "Acme") {
			t.Fatalf("stdin without a folder must not pick up a config: %v", err)
		}
	})
	t.Run("errors name the config file", func(t *testing.T) {
		bad := filepath.Join(t.TempDir(), ".ornarc")
		os.WriteFile(bad, []byte("theme:\n  accent: red;}\n"), 0o644)
		_, err := RenderWith([]byte("x"), Options{Config: bad})
		if err == nil || !strings.Contains(err.Error(), bad) || !strings.Contains(err.Error(), "unsafe CSS value") {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("missing explicit config is an error", func(t *testing.T) {
		_, err := RenderWith([]byte("x"), Options{Config: filepath.Join(base, "nope")})
		if err == nil || !strings.Contains(err.Error(), "nope") {
			t.Fatalf("got %v", err)
		}
	})
}

// The config file is optional: without one, a document renders exactly as
// it did before configs existed.
func TestConfigIsOptional(t *testing.T) {
	t.Setenv("ORNA_CONFIG", "")
	dir := t.TempDir()
	if p := core.ConfigPath("", dir); p != "" {
		t.Skipf("a %s above the test folder is in the way: %s", ".ornarc", p)
	}
	src := []byte("---\ntheme:\n  accent: #2563eb\n---\n# Hi\n")
	with, err := RenderWith(src, Options{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	without, _ := RenderWith(src, Options{})
	if string(with.HTML) != string(without.HTML) {
		t.Error("a document without any config must render the same as before")
	}
}

func TestCustomCSS(t *testing.T) {
	t.Setenv("ORNA_CONFIG", "")
	root := t.TempDir()
	sub := filepath.Join(root, "docs")
	brand := filepath.Join(t.TempDir(), "brand")
	for _, d := range []string{sub, brand} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	write := func(p, s string) {
		t.Helper()
		if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	doc := filepath.Join(sub, "a.orna")
	write(doc, "::: card title:Revenue\nx\n:::\n")
	render := func(o Options) string {
		t.Helper()
		r, err := RenderWith([]byte("::: card title:Revenue\nx\n:::\n"), o)
		if err != nil {
			t.Fatal(err)
		}
		return string(r.HTML)
	}
	if s := render(Options{Dir: sub}); strings.Contains(s, "#card-revenue{") {
		t.Fatal("no custom.css: nothing added")
	}
	// Next to the .ornarc in use (a shared brand folder).
	write(filepath.Join(brand, ".ornarc"), "theme:\n  accent: #123456\n")
	write(filepath.Join(brand, "custom.css"), "#card-revenue{border:3px solid red}")
	if s := render(Options{Dir: sub, Config: filepath.Join(brand, ".ornarc")}); !strings.Contains(s, "#card-revenue{border:3px solid red}") {
		t.Error("custom.css next to the .ornarc not used")
	}
	// The website's top folder, then the document's own folder wins.
	write(filepath.Join(root, "custom.css"), ".root-css{}")
	if s := render(Options{Dir: sub, Root: root}); !strings.Contains(s, ".root-css{}") {
		t.Error("site root custom.css not used")
	}
	write(filepath.Join(sub, "custom.css"), "body{x:y}</style><script>alert(1)</script>")
	s := render(Options{Dir: sub, Root: root})
	if strings.Contains(s, ".root-css") || !strings.Contains(s, "body{x:y}") {
		t.Error("document folder custom.css should win")
	}
	if strings.Contains(s, "</style><script>") {
		t.Error("custom.css closed the style element")
	}
	// Last in the page's styles, so it overrides Ornadoc's.
	if i, j := strings.Index(s, ".orna-card{"), strings.Index(s, "body{x:y}"); i < 0 || j < i {
		t.Error("custom.css must come after Ornadoc's CSS")
	}
	// A symlink could point at any file: refused.
	if err := os.Remove(filepath.Join(sub, "custom.css")); err != nil {
		t.Fatal(err)
	}
	secret := filepath.Join(t.TempDir(), "secret.txt")
	write(secret, "TOPSECRET")
	if err := os.Symlink(secret, filepath.Join(sub, "custom.css")); err != nil {
		t.Skip("no symlinks:", err)
	}
	if s := render(Options{Dir: sub}); strings.Contains(s, "TOPSECRET") {
		t.Error("symlinked custom.css was read")
	}
	write(filepath.Join(root, "custom.css"), strings.Repeat("a", 1<<20+1))
	if _, err := RenderWith([]byte("x\n"), Options{Dir: root}); err == nil || !strings.Contains(err.Error(), "larger than 1 MB") {
		t.Errorf("want size error, got %v", err)
	}
}

// The default config parses, lists every page setting (commented or not),
// and its active values match the built-in defaults.
func TestDefaultConfig(t *testing.T) {
	p := filepath.Join(t.TempDir(), ".ornarc")
	os.WriteFile(p, []byte(core.DefaultConfig), 0o644)
	meta, err := core.LoadConfig(p)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"theme": "", "pdf": "", "lint": "", "build": "", // the group lines
		"build.incremental-build": "true",
		"lint.broken-links":       "warn", "lint.broken-anchors": "warn",
		"theme.name": "light", "theme.max-width": "820px", "pdf.size": "A4", "pdf.margin": "16mm 18mm",
		"theme.background-size": "cover", "theme.background-position": "center", "theme.background-repeat": "no-repeat", "theme.background-attachment": "fixed",
		"theme.font-family": "system-ui, -apple-system, 'Segoe UI', Roboto, sans-serif"}
	for k, v := range want {
		if meta[k] != v {
			t.Errorf("%s = %q, want %q", k, meta[k], v)
		}
	}
	if len(meta) != len(want) {
		t.Errorf("active keys %v, want only %v", meta, want)
	}
	for _, k := range []string{"website:", "  name:", "  favicon:"} {
		if !strings.Contains(core.DefaultConfig, "\n# "+k) {
			t.Errorf("default config does not document website %s", k)
		}
	}
	for _, k := range []string{"seo:", "  description:", "  keywords:", "  author:", "  image:", "  url:", "  lang:", "  robots:"} {
		if !strings.Contains(core.DefaultConfig, "\n# "+k) {
			t.Errorf("default config does not document seo %s", k)
		}
	}
	for _, k := range []string{"title", "layout", "vars"} {
		if !strings.Contains(core.DefaultConfig, "\n# "+k+":") {
			t.Errorf("default config does not document %s", k)
		}
	}
	for _, k := range []string{"background", "color", "accent", "background-image", "--brand", // under theme:
		"header-left", "header", "header-right", "footer-left", "footer", "footer-right"} { // under pdf:
		if !strings.Contains(core.DefaultConfig, "\n  # "+k+":") {
			t.Errorf("default config does not document %s", k)
		}
	}
}
