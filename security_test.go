package ornadoc

import (
	"archive/zip"
	"bytes"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Front matter keys become CSS variable names inside <style>, so a key must
// not be able to close the rule or the element.
func TestFrontMatterVariableNames(t *testing.T) {
	tests := []struct{ name, key, wantErr, want string }{
		{"closes style element", "--a}</style><x-pwn>", "invalid variable name", ""},
		{"closes rule", "--a}body{display", "invalid variable name", ""},
		{"space", "--a b", "invalid variable name", ""},
		{"empty name", "--", "invalid variable name", ""},
		{"control: plain name", "--brand-2", "", "--brand-2:red"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, err := Render([]byte("---\ntheme:\n  " + tt.key + ": red\n---\nx\n"))
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("want error %q, got %v", tt.wantErr, err)
				}
				return
			}
			if err != nil || !strings.Contains(string(out), tt.want) {
				t.Fatalf("want %q, got err %v", tt.want, err)
			}
		})
	}
}

// Documents may read files under their folder, but never hidden ones
// (.env, .git, .ssh): those hold secrets and would end up in the page.
func TestHiddenFilesNotReadable(t *testing.T) {
	dir := t.TempDir()
	for rel, s := range map[string]string{".env": "SECRET=1", ".git/config": "a,b", "sub/.hidden.csv": "a,b",
		"part.orna": "included", "data.csv": "a,b\n1,2"} {
		os.MkdirAll(filepath.Join(dir, filepath.Dir(rel)), 0o755)
		os.WriteFile(filepath.Join(dir, rel), []byte(s), 0o644)
	}
	os.Symlink(filepath.Join(dir, ".env"), filepath.Join(dir, "visible.orna"))
	tests := []struct{ name, src, wantErr, want string }{
		{"include dotfile", "::: include file:.env\n", "hidden", ""},
		{"root-relative dotfile", "::: include file:/.env\n", "hidden", ""},
		{"dot folder", "```csv src:.git/config\n```\n", "hidden", ""},
		{"nested dotfile", "```csv src:sub/.hidden.csv\n```\n", "hidden", ""},
		{"through parent", "::: include file:sub/../.env\n", "hidden", ""},
		{"symlink to dotfile", "::: include file:visible.orna\n", "hidden", ""},
		{"control: include", "::: include file:part.orna\n", "", "included"},
		{"control: csv", "```csv src:data.csv\n```\n", "", ">1</td>"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := filepath.Join(dir, "doc.orna")
			os.WriteFile(p, []byte(tt.src), 0o644)
			out, err := RenderFile(p)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) || strings.Contains(string(out), "SECRET") {
					t.Fatalf("want error %q, got %v", tt.wantErr, err)
				}
				return
			}
			if err != nil || !strings.Contains(string(out), tt.want) {
				t.Fatalf("want %q, got err %v", tt.want, err)
			}
		})
	}
}

// Includes are capped in depth and in total: six files that each include the
// next one ten times would otherwise render a million times.
func TestIncludeFanOutLimit(t *testing.T) {
	dir := t.TempDir()
	for i := range 6 {
		os.WriteFile(filepath.Join(dir, fmt.Sprintf("p%d.orna", i)), []byte(strings.Repeat(fmt.Sprintf("::: include file:p%d.orna\n\n", i+1), 10)), 0o644)
	}
	os.WriteFile(filepath.Join(dir, "p6.orna"), []byte("leaf"), 0o644)
	done := make(chan error, 1)
	go func() { _, err := RenderFile(filepath.Join(dir, "p0.orna")); done <- err }()
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "too many includes") {
			t.Fatalf("want too many includes, got %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("render did not stop")
	}
	if out, err := RenderFile(filepath.Join(dir, "p5.orna")); err != nil || strings.Count(string(out), "leaf") != 10 {
		t.Fatalf("control: 10 includes must work: %v", err)
	}
}

// In a website, "/x" links become relative to the page. On a top-level page
// the prefix is empty, so "/javascript:..." must not turn into "javascript:...".
func TestSiteLinksStayRelative(t *testing.T) {
	tests := []struct{ name, src, siteRoot, want, notWant string }{
		{"root page, scheme-like path", "[x](/javascript:alert(1))", "", `href="./javascript:alert(1)"`, `href="javascript:`},
		{"root page, image", "![i](/data:x.png)", "", `src="./data:x.png"`, `src="data:`},
		{"control: root page link", "[d](/docs/a.orna)", "", `href="./docs/a.html"`, ""},
		{"control: nested page link", "[d](/docs/a.orna)", "../", `href="../docs/a.html"`, ""},
		{"control: home", "[h](/)", "", `href="./index.html"`, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, err := RenderWith([]byte(tt.src), Options{Site: true, SiteRoot: tt.siteRoot})
			if err != nil {
				t.Fatal(err)
			}
			s := string(res.HTML)
			if !strings.Contains(s, tt.want) || tt.notWant != "" && strings.Contains(s, tt.notWant) {
				t.Fatalf("want %s, got %s", tt.want, s[strings.Index(s, "<main"):])
			}
		})
	}
}

// Header and footer text becomes a quoted CSS string. A CR or form feed ends a
// CSS string just like a newline, so it must not let the text add rules.
func TestHeaderTextStaysInString(t *testing.T) {
	for _, ch := range []string{"\r", "\f"} {
		out, err := Render([]byte("---\npdf:\n  header: a" + ch + "}body{display:none\n---\nx\n"))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(out), ch) {
			t.Errorf("raw %q reached the stylesheet", ch)
		}
	}
	out, _ := Render([]byte("---\npdf:\n  header: Page {page}\n---\nx\n"))
	if !strings.Contains(string(out), `content:"Page " counter(page)`) {
		t.Error("control: header placeholder")
	}
}

func writePNG(t *testing.T, path string, w int) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, 40))
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Exporting a document someone else wrote must not put files from outside its
// folder into the PDF, nor write this computer's paths into its links.
func TestPDFKeepsInsideFolder(t *testing.T) {
	if _, err := findChrome(); err != nil {
		t.Skip(err)
	}
	base := t.TempDir()
	dir := filepath.Join(base, "doc")
	os.MkdirAll(filepath.Join(dir, ".secret"), 0o755)
	writePNG(t, filepath.Join(base, "outside.png"), 41)     // must not be printed
	writePNG(t, filepath.Join(dir, ".secret", "x.png"), 42) // hidden: must not be printed
	writePNG(t, filepath.Join(dir, "ok.png"), 40)           // control
	src := "# Doc\n\n![a](" + filepath.ToSlash(filepath.Join(base, "outside.png")) + ")\n\n![b](../outside.png)\n\n" +
		"![c](.secret/x.png)\n\n![ok](ok.png)\n\n[local](other.orna) [web](https://example.com/)\n"
	page, err := RenderWith([]byte(src), Options{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "doc.pdf")
	if err := HTMLToPDF(page.HTML, dir, out); err != nil {
		t.Fatal(err)
	}
	pdf, _ := os.ReadFile(out)
	for _, bad := range []string{"/Width 41", "/Width 42", "file://", "127.0.0.1", dir} {
		if bytes.Contains(pdf, []byte(bad)) {
			t.Errorf("PDF contains %q", bad)
		}
	}
	for _, good := range []string{"/Width 40", "https://example.com/"} {
		if !bytes.Contains(pdf, []byte(good)) {
			t.Errorf("control: PDF lacks %q", good)
		}
	}
	if left, _ := filepath.Glob(filepath.Join(dir, ".orna-*")); len(left) > 0 {
		t.Errorf("temporary files left: %v", left)
	}
}

func TestBeforeBodyEnd(t *testing.T) {
	got := string(BeforeBodyEnd([]byte(`<body><script>x="</body>"</script></body></html>`), "<i>"))
	if got != `<body><script>x="</body>"</script><i></body></html>` {
		t.Errorf("got %s", got)
	}
}

// A line end inside url("...") ends the CSS string: with the rest of the page's
// styles in a comment, header text could then add rules of its own.
func TestImageAddressStaysInString(t *testing.T) {
	for _, ch := range []string{"\r", "\f", "\v", "\x00"} {
		for name, src := range map[string]string{
			"front matter": "---\ntheme:\n  background-image: http://a/x" + ch + "/*\npdf:\n  header: \"*/)}body{color:red}\"\n---\nx\n",
			"block":        "::: card background-image:\"http://a/x" + ch + ";position:fixed\"\nx\n:::\n",
		} {
			if _, err := Render([]byte(src)); err == nil || !strings.Contains(err.Error(), "unsafe image URL") {
				t.Errorf("%s with %q: want unsafe image URL, got %v", name, ch, err)
			}
		}
	}
	out, err := Render([]byte("::: card background-image:\"url('my photo.jpg')\"\nx\n:::\n"))
	if err != nil || !strings.Contains(string(out), "url(&#34;my photo.jpg&#34;)") {
		t.Errorf("control: %v", err)
	}
}

// Text that a document writes once and shows many times must not grow a small
// document into gigabytes of HTML.
func TestSmallDocumentStaysSmall(t *testing.T) {
	long := strings.Repeat("a", 100_000)
	var props strings.Builder
	for i := range 3000 {
		fmt.Fprintf(&props, "        p%d: {description: *a}\n", i)
	}
	vars := "---\nvars:\n  x: " + long + "\n---\n"
	tests := []struct{ name, src, wantErr string }{
		{"variables", vars + strings.Repeat("{{x}} ", 3000), "too much work"},
		{"variables in link addresses", vars + strings.Repeat("[a]({{x}}) ", 3000), "too much work"},
		{"variables in one title", vars + "::: tab title:\"" + strings.Repeat("{{x}}", 3000) + "\"\nx\n:::\n", ""},
		{"tables of contents", strings.Repeat("::: toc\n", 1500) + strings.Repeat("## heading\n", 2000), "too much work"},
		{"yaml aliases", "```openapi\nopenapi: 3.0.0\ninfo: {title: x, description: &a " + long + "}\ncomponents:\n  schemas:\n    S:\n      properties:\n" + props.String() + "```\n", "too large"},
		{"control: a variable used often", "---\nvars:\n  x: Acme\n---\n" + strings.Repeat("{{x}} [a](/{{x}})\n\n::: toc\n", 300), ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, err := Render([]byte(tt.src))
			if tt.wantErr == "" && err != nil || tt.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErr)) {
				t.Fatalf("want error %q, got %v", tt.wantErr, err)
			}
			if len(out) > 40<<20 {
				t.Errorf("%d KB of source became %d MB", len(tt.src)>>10, len(out)>>20)
			}
		})
	}
}

// Every level of ::: blocks is read again by the levels around it.
func TestBlockNestingLimit(t *testing.T) {
	nest := func(n int) []byte {
		return []byte(strings.Repeat("::: center\n", n) + "deep\n" + strings.Repeat(":::\n", n))
	}
	if _, err := Render(nest(2000)); err == nil || !strings.Contains(err.Error(), "nested deeper") {
		t.Errorf("want nested deeper, got %.200v", err)
	}
	if out, err := Render(nest(50)); err != nil || !strings.Contains(string(out), "deep") {
		t.Errorf("control: 50 levels: %v", err)
	}
}

// A workbook stores a text once and its cells point to it: 1 KB of zip could
// become gigabytes of HTML.
func TestWorkbookTextLimit(t *testing.T) {
	workbook := func(text string, rows int) string {
		dir := t.TempDir()
		var buf bytes.Buffer
		z := zip.NewWriter(&buf)
		for name, s := range map[string]string{
			"xl/workbook.xml":            `<workbook xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="S" r:id="r1"/></sheets></workbook>`,
			"xl/_rels/workbook.xml.rels": `<Relationships><Relationship Id="r1" Target="worksheets/s.xml"/></Relationships>`,
			"xl/sharedStrings.xml":       `<sst><si><r><t>` + text + `</t></r><r><t>-end</t></r></si></sst>`,
			"xl/worksheets/s.xml":        `<worksheet><sheetData>` + strings.Repeat(`<row><c t="s"><v>0</v></c></row>`, rows) + `</sheetData></worksheet>`,
		} {
			w, err := z.Create(name)
			if err != nil {
				t.Fatal(err)
			}
			w.Write([]byte(s))
		}
		z.Close()
		os.WriteFile(filepath.Join(dir, "b.xlsx"), buf.Bytes(), 0o644)
		doc := filepath.Join(dir, "d.orna")
		os.WriteFile(doc, []byte("```excel src:b.xlsx\n```\n"), 0o644)
		return doc
	}
	if _, err := RenderFile(workbook(strings.Repeat("a", 1<<20), 100)); err == nil || !strings.Contains(err.Error(), "too much text") {
		t.Errorf("want too much text, got %v", err)
	}
	if out, err := RenderFile(workbook("a", 100)); err != nil || strings.Count(string(out), "a-end") != 100 {
		t.Errorf("control: %v", err)
	}
}
