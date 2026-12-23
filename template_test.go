package ornadoc

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestTemplates(t *testing.T) {
	const fm = "---\ntitle: Report\nvars:\n  env: prod\n  draft: false\n  regions: EU, US\n---\n"
	tests := []struct {
		name, src string
		want, not []string
	}{
		{"if/else", "{{ if eq .env \"prod\" }}Live{{ else }}Test{{ end }}", []string{"Live"}, []string{"Test"}},
		{"false is false", "{{ if .draft }}DRAFT{{ end }}ok", []string{"ok"}, []string{"DRAFT"}},
		{"missing is empty", "[{{ .nope }}] {{ if .nope }}X{{ end }}", []string{"[]"}, []string{"no value", "X"}},
		{"range over split", "{{ range split \",\" .regions }}\n- {{ . }}{{ end }}", []string{"<li>EU</li>", "<li>US</li>"}, nil},
		{"functions", "{{ .env | upper }} {{ default \"none\" .nope }}", []string{"PROD none"}, nil},
		{"plain vars still work", "{{ title }} {{title}} {{ if .env }}y{{ end }}", []string{"Report Report y"}, nil},
		{"wraps blocks", "{{ if .env }}\n::: box warning\nOnly in {{ .env }}\n:::\n{{ end }}", []string{"orna-box", "Only in prod"}, nil},
		{"code is left alone", "{{ if .env }}x{{ end }}\n\n`{{ if .a }}`\n\n```yaml\nname: {{ .Values.name }}\n{{- if .x }}\n```\n",
			[]string{"{{ if .a }}", ".Values.name", "if .x"}, nil},
		{"default over false and empty list", "[{{ default \"off\" .draft }}] [{{ default \"none\" (split \",\" \"\") }}] [{{ if empty .nope }}E{{ end }}]", []string{"[off] [none] [E]"}, nil},
		{"no template logic: untouched", "Vue: {{ count }} and {{ x + 1 }}", []string{"{{ count }}", "{{ x + 1 }}"}, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			out, err := Render([]byte(fm + tc.src + "\n"))
			if err != nil {
				t.Fatal(err)
			}
			s := strings.ReplaceAll(string(out), "&#34;", `"`)
			for _, w := range tc.want {
				if !strings.Contains(s, w) {
					t.Errorf("missing %q", w)
				}
			}
			for _, w := range tc.not {
				if strings.Contains(s, w) {
					t.Errorf("unexpected %q", w)
				}
			}
		})
	}
}

func TestTemplateValuesAreEscaped(t *testing.T) {
	out, err := Render([]byte("---\nvars:\n  x: \"<script>alert(1)</script>\"\n---\n{{ if .x }}{{ .x }}{{ end }}\n"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), "<script>alert") {
		t.Error("template value rendered as raw HTML")
	}
}

func TestTemplateLimits(t *testing.T) {
	big := strings.Repeat("a,", 1500)
	tests := map[string]string{
		"range over a number":  "{{ range 1000000000 }}{{ end }}",
		"range over len":       "{{ range len .x }}{{ end }}",
		"nested three deep":    `{{ range split "," .x }}{{ range split "," .x }}{{ range split "," .x }}{{ end }}{{ end }}{{ end }}`,
		"define":               `{{ define "a" }}x{{ end }}{{ if .x }}{{ end }}`,
		"template call":        `{{ if .x }}{{ template "orna" . }}{{ end }}`,
		"printf width":         `{{ if .x }}{{ printf "%999999999d" 1 }}{{ end }}`,
		"split too many items": `{{ range split "," "` + big + `" }}{{ end }}`,
		"replace blowup":       `{{ if .x }}{{ replace "a" "` + strings.Repeat("b", 20000) + `" "` + strings.Repeat("a", 20000) + `" }}{{ end }}`,
		"output cap":           `{{ range split "," .x }}{{ $.x }}{{ end }}`,
		"syntax error line":    "{{ if .x }}\n\n{{ end",
	}
	x := strings.TrimSuffix(strings.Repeat("abcdefghij,", 1000), ",")
	for name, body := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := Render([]byte("---\nvars:\n  x: " + x + "\n---\n" + body + "\n"))
			if err == nil {
				t.Fatal("want error")
			}
			if testing.Verbose() {
				t.Log(err)
			}
			if name == "syntax error line" && !strings.Contains(err.Error(), "line 8:") {
				t.Errorf("want line 8, got %v", err)
			}
		})
	}
}

func TestTemplatesInIncludes(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "_part.orna"), []byte("{{ if eq .env \"prod\" }}LIVE{{ else }}TEST{{ end }}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	doc := filepath.Join(dir, "doc.orna")
	if err := os.WriteFile(doc, []byte("---\nvars:\n  env: prod\n---\n::: include file:_part.orna\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := RenderFile(doc)
	if err != nil {
		t.Fatal(err)
	}
	if s := string(out); !strings.Contains(s, "LIVE") || strings.Contains(s, "TEST") {
		t.Error("included file's template did not run with the page's values")
	}
}

// Loops that write nothing are still limited: by the work functions do, the
// items all ranges share, and the size of range bodies.
func TestTemplateWorkLimits(t *testing.T) {
	x := strings.TrimSuffix(strings.Repeat("a,", 1000), ",")
	big := strings.Repeat("b", 200000)
	tests := map[string]string{
		"contains in nested loops":       `{{ range split "," .x }}{{ range split "," $.x }}{{ if contains "zz" $.big }}{{ end }}{{ end }}{{ end }}`,
		"eq in nested loops":             `{{ range split "," .x }}{{ range split "," $.x }}{{ if eq $.big $.big }}{{ end }}{{ end }}{{ end }}`,
		"replace in nested loops":        `{{ range split "," .x }}{{ range split "," $.x }}{{ $_ := replace "a" "b" $.big }}{{ end }}{{ end }}`,
		"many items in all":              `{{ range split "," .x }}{{ range split "," $.x }}{{ end }}{{ end }}`,
		"long range body":                `{{ range split "," .x }}` + strings.Repeat(`{{ if $.x }}{{ end }}`, 600) + `{{ end }}`,
		"builtins that can't be counted": `{{ if .x }}{{ print .big .big }}{{ end }}`,
	}
	for name, body := range tests {
		t.Run(name, func(t *testing.T) {
			start := time.Now()
			_, err := Render([]byte("---\nx: " + x + "\nbig: " + big + "\n---\n" + body + "\n"))
			if err == nil {
				t.Fatal("want error")
			}
			if d := time.Since(start); d > 2*time.Second {
				t.Errorf("took %v", d)
			}
		})
	}
	// Normal use stays well inside the limits.
	ok := `{{ range split "," .x }}{{ if eq . "a" }}{{ upper . }}{{ end }}{{ end }}`
	if _, err := Render([]byte("---\nvars:\n  x: " + strings.Repeat("a,", 999) + "a\n---\n" + ok + "\n")); err != nil {
		t.Errorf("normal loop: %v", err)
	}
}

func TestTemplateTriggerIgnoresCode(t *testing.T) {
	// Helm in a code block and Vue-like prose: no template mode, no error.
	src := "Vue: {{ x + 1 }}\n\n```yaml\n{{ if .Values.on }}x{{ end }}\n```\n"
	if _, err := Render([]byte(src)); err != nil {
		t.Fatal(err)
	}
}
