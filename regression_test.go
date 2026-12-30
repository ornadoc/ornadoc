package ornadoc

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const fence = "```"

// Each case was once rendered wrong, or accepted without a word.
func TestRenderRegressions(t *testing.T) {
	bom := "\ufeff"
	tests := []struct{ name, src, wantErr, want, not string }{
		{"scatter ticks on huge numbers end", "::: chart scatter\nA: 100000000000000000 1, 100000000000000016 2\n:::\n", "", "<svg", ""},
		{"extra values need labels", "::: chart bar\nA: 1, 2, 3\n:::\n", "labels", "", ""},
		{"commas inside a color", "::: chart bar colors:\"rgb(1,2,3),#fff\"\nA: 1\nB: 2\n:::\n", "", "rgb(1,2,3)", ""},
		{"open parenthesis in a theme value", "---\ntheme:\n  accent: \"rgb(1,2,3\"\n---\nx\n", "accent", "", ""},
		{"BOM before front matter", bom + "---\ntitle: Hi\n---\nx\n", "", "<title>Hi", "title: Hi"},
		{"BOM in csv", fence + "csv\n" + bom + "\"A\",B\n1,2\n" + fence + "\n", "", ">A<", bom},
		{"one-line backticks are not a fence", fence + " code " + fence + "\n\n::: box\nin\n:::\n", "", "orna-box", ":::"},
		{"block id and heading id differ", "::: box id:intro\nx\n:::\n\n# Intro\n", "", "<h1 id=\"intro-", "<h1 id=\"intro\""},
		{"typo in a word", "::: nav stikcy\n[a](b)\n:::\n", "stikcy", "", ""},
		{"word on a card", "::: card Revenue\nx\n:::\n", "Revenue", "", ""},
		{"unknown option on toc", "::: toc foo:bar\n", "foo", "", ""},
		{"variables in blocks and links", "---\nvars:\n  p: Acme\n---\n::: details title:\"{{p}} info\"\nx\n:::\n[l](https://x.io/{{p}})\n", "", "https://x.io/Acme", "{{p}}"},
		{"typed <no value> stays", "{{ if true }}{{ end }}a `<no value>` b\n", "", "&lt;no value&gt;", ""},
		{"custom scheme", "[a](vscode://x) <vscode://y>\n", "", "vscode://y", "href=\"vscode"},
		{"scheme behind an entity", "[a](java&#9;script&#58;alert(1))\n", "", "<a href=\"\"", "alert"},
		{"control: safe links", "[a](tel:1) [b](x.html?t=1:2)\n", "", "href=\"x.html?t=1:2\"", "href=\"\""},
		{"phone button", "::: button href:tel:+401\nCall\n:::\n", "", "href=\"tel:+401\"", ""},
		{"colon in a query", "::: button href:\"/s?t=10:30\"\nx\n:::\n", "", "href=\"/s?t=10:30\"", ""},
		{"button with a scheme behind an entity", "::: button href:\"&#106;avascript:alert(1)\"\nx\n:::\n", "unsafe link", "", ""},
		{"button with a scheme behind a tab", "::: button href:\"java\tscript:alert(1)\"\nx\n:::\n", "unsafe link", "", ""},
		{"figure is not mail", "::: figure src:mailto:a@b.c\n", "unsafe link", "", ""},
		{"chart sums past the number range", "::: chart bar stacked\nlabels: a\nx: 1e308\ny: 1e308\n:::\n", "1e308", "", ""},
		{"OpenAPI 3.1 types and version", fence + "openapi\nopenapi: 3.1.0\ninfo: {title: T, version: 1.10}\npaths:\n  /a:\n    get:\n      parameters:\n        - {name: q, in: query, schema: {type: [string, \"null\"]}}\n      responses: {\"200\": {description: ok}}\n" + fence + "\n", "", "string | null", "[string"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, err := Render([]byte(tt.src))
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("want an error with %q, got %v", tt.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			_, body, _ := strings.Cut(string(out), "<title>") // skips the comments and styles before it
			body = "<title>" + body
			if !strings.Contains(body, tt.want) || tt.not != "" && strings.Contains(body, tt.not) {
				t.Errorf("want %q, not %q, in:\n%s", tt.want, tt.not, body)
			}
		})
	}
}

func TestPrintServerRoot(t *testing.T) {
	root := t.TempDir()
	if _, _, err := printServer(nil, filepath.Dir(root), root); err == nil {
		t.Error("a document outside the root must be refused")
	}
	if err := os.WriteFile(filepath.Join(root, "old.pdf"), []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ORNA_CHROME", "/bin/true") // exits 0 without writing a PDF
	if _, err := os.Stat("/bin/true"); err != nil {
		t.Skip("no /bin/true")
	}
	if err := HTMLToPDF([]byte("x"), root, filepath.Join(root, "old.pdf")); err == nil {
		t.Error("an old PDF left untouched must not count as success")
	}
}

func TestFindChromePrefersHeadlessShell(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("executables need an extension on Windows")
	}
	dir := t.TempDir()
	for _, name := range []string{"google-chrome", "chrome-headless-shell"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	ownConfigDir(t)
	t.Setenv("PATH", dir)
	if got, err := findChrome(); err != nil || got != filepath.Join(dir, "chrome-headless-shell") {
		t.Errorf("findChrome() = %q, %v", got, err)
	}
	t.Setenv("ORNA_CHROME", "/my/chrome")
	if got, _ := findChrome(); got != "/my/chrome" {
		t.Errorf("ORNA_CHROME must win, got %q", got)
	}
}

// A variable works in an inline label, and its value is still escaped there.
func TestVariableInInlineLabel(t *testing.T) {
	out, err := Render([]byte("---\nvars:\n  won: \"$5 <b>\"\n---\n:span[{{won}} of {{nope}}]{font-size:2rem}\n"))
	if err != nil {
		t.Fatal(err)
	}
	if want := ">$5 &lt;b&gt; of {{nope}}</span>"; !strings.Contains(string(out), want) {
		t.Errorf("want %q in %s", want, out)
	}
}

// Front matter keys are lowercased, so {{wonN}} must find wonN: too.
func TestVariableWithCapitals(t *testing.T) {
	out, err := Render([]byte("---\ntitle: T\nvars:\n  wonN: 6\n---\n{{wonN}} :span[{{wonN}}] {{Title}} {{ if gt .wonN 5 }}yes{{ end }}{{ if .noN }}no{{ end }} {{ $.wonN }}\n"))
	if err != nil {
		t.Fatal(err)
	}
	if want := `<p>6 <span class="orna-span">6</span> {{Title}} yes 6</p>`; !strings.Contains(string(out), want) {
		t.Errorf("want %q in %s", want, out)
	}
}
