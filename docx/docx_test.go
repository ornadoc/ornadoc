package docx

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/ornadoc/ornadoc"
)

// export builds src and returns the file's parts, after checks that every file must pass.
func export(t *testing.T, src string, o ornadoc.Options, draw Draw) map[string]string {
	t.Helper()
	t.Setenv("ORNA_CONFIG", "")
	page, err := ornadoc.RenderWith([]byte(src), o)
	if err != nil {
		t.Fatal(err)
	}
	data, err := Build(page, o, draw)
	if err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	parts := map[string]string{}
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(r)
		if err != nil {
			t.Fatal(err)
		}
		parts[f.Name] = string(b)
		if strings.HasSuffix(f.Name, ".xml") || strings.HasSuffix(f.Name, ".rels") {
			wellFormed(t, f.Name, b)
		}
	}
	checkRules(t, parts)
	return parts
}

func wellFormed(t *testing.T, name string, data []byte) {
	t.Helper()
	d := xml.NewDecoder(bytes.NewReader(data))
	for {
		if _, err := d.Token(); err == io.EOF {
			return
		} else if err != nil {
			t.Fatalf("%s: %v\n%s", name, err, data)
		}
	}
}

var (
	idRe     = regexp.MustCompile(`<(?:w:bookmarkStart w:id|wp:docPr id)="(\d+)"`)
	relRe    = regexp.MustCompile(`r:(?:id|embed)="([^"]+)"`)
	anchorRe = regexp.MustCompile(`w:anchor="([^"]+)"`)
)

// checkRules checks what Word insists on and other programs forgive.
func checkRules(t *testing.T, parts map[string]string) {
	t.Helper()
	doc := parts["word/document.xml"]
	if n := strings.Count(doc, "</w:tc>"); n != strings.Count(doc, "</w:p></w:tc>")+strings.Count(doc, "<w:p/></w:tc>") {
		t.Errorf("a table cell does not end with a paragraph:\n%s", doc)
	}
	if strings.Contains(doc, "</w:tbl><w:tbl>") {
		t.Error("two tables without a paragraph between them become one")
	}
	seen := map[string]bool{}
	for _, m := range idRe.FindAllStringSubmatch(doc, -1) {
		if seen[m[1]] {
			t.Errorf("id %s is used twice", m[1])
		}
		seen[m[1]] = true
	}
	for _, m := range relRe.FindAllStringSubmatch(doc, -1) {
		if !strings.Contains(parts["word/_rels/document.xml.rels"], `Id="`+m[1]+`"`) {
			t.Errorf("%s leads nowhere", m[1])
		}
	}
	for _, m := range anchorRe.FindAllStringSubmatch(doc, -1) {
		if !strings.Contains(doc, `w:name="`+m[1]+`"`) {
			t.Errorf("no bookmark %s", m[1])
		}
	}
}

var textRe = regexp.MustCompile(`<w:t[^>]*>([^<]*)</w:t>|<w:(br|tab)/>|(</w:p>)`)

// words is the text of a document, a line for each paragraph.
func words(doc string) string {
	var b strings.Builder
	for _, m := range textRe.FindAllStringSubmatch(doc, -1) {
		b.WriteString(m[1])
		switch {
		case m[2] == "tab":
			b.WriteString("\t")
		case m[2] == "br", m[3] != "":
			b.WriteString("\n")
		}
	}
	return strings.ReplaceAll(b.String(), " \n", "\n")
}

func TestBuild(t *testing.T) {
	for _, tt := range []struct {
		name, src string
		text      string   // in the document's text
		want, not []string // in document.xml
	}{
		{name: "heading and text", src: "# Hi\n\nA **b** *c* ~~d~~ `e`\nf\n", text: "Hi\nA b c d e f\n",
			want: []string{`<w:pStyle w:val="Heading1"/>`, `<w:b/></w:rPr><w:t xml:space="preserve">b<`, `<w:i/></w:rPr><w:t xml:space="preserve">c<`, `<w:strike/>`, `w:ascii="Consolas"`}},
		{name: "escapes", src: "a < b & \"c\" <script>x</script>\n\n\x08\x0c&copy;\n", text: "a &lt; b &amp; “c” x\n", want: []string{"©"}},
		{name: "lists", src: "- a\n  1. b\n\n     more\n- c\n\ntext\n\n3. d\n", text: "a\nb\nmore\nc\ntext\nd\n",
			want: []string{`<w:ilvl w:val="0"/><w:numId w:val="1"/>`, `<w:ilvl w:val="1"/><w:numId w:val="2"/>`, `<w:ilvl w:val="0"/><w:numId w:val="3"/>`}},
		{name: "tasks", src: "- [x] a\n- [ ] b\n", text: "☑ a\n☐ b\n", not: []string{"<w:numPr>"}},
		{name: "code", src: "```\na\n\n\tb  <c>\n```\n", text: "a\n\n\tb  &lt;c&gt;\n", want: []string{`w:fill="F1F5F9"`}},
		{name: "highlighted code keeps its background", src: "```go\nfunc a()\n```\n", text: "func a()\n", want: []string{`w:fill="0D1117"`}},
		{name: "quote and rule", src: "> a\n\n***\n", text: "a\n", want: []string{`<w:pStyle w:val="Quote"/>`, `<w:pBdr><w:bottom`}},
		{name: "links", src: "[a](https://a.io/?b=1&c=2) [m](mailto:a@b.io) [o](other.orna) [h](#one)\n\n## One\n", text: "a m o h",
			want: []string{`<w:hyperlink r:id="rIdL1">`, `<w:hyperlink r:id="rIdL2">`, `<w:hyperlink w:anchor="link_1">`, `<w:bookmarkStart w:id="1" w:name="link_1"/>`}, not: []string{"rIdL3"}},
		{name: "table", src: "| a | b |\n|---|--:|\n| 1 | **2** |\n| 3 |\n", text: "a\nb\n1\n2\n3\n",
			want: []string{`<w:tblHeader/>`, `<w:jc w:val="right"/>`, `</w:tcPr><w:p/></w:tc>`}},
		{name: "table rows from data, with a total", src: "```csv total:n\nx,n\na,1\nb,2\n```\n", text: "x\nn\na\n1\nb\n2\n", want: []string{`<w:t xml:space="preserve">3</w:t>`}},
		{name: "box", src: "::: box warning title:\"T\"\nx\n:::\n", text: "T\nx\n", want: []string{`w:fill="FEF4E4"`, `<w:left w:val="single" w:sz="36" w:space="0" w:color="F59E0B"/>`, `<w:keepNext/>`}},
		{name: "cards in a grid", src: ":::: grid 2\n::: card title:A\nx\n:::\n::: card\ny\n:::\n::::\n", text: "A\nx\n\ny\n", want: []string{`w:color="E2E8F0"`}},
		{name: "colors", src: "::: section background:\"linear-gradient(90deg, navy, red)\" color:white\nx :badge[y]{color:rgb(1,2,3) background:gold}\n:::\n", text: "y",
			want: []string{`w:fill="000080"`, `<w:color w:val="FFFFFF"/></w:rPr><w:t xml:space="preserve">x`, `<w:color w:val="010203"/><w:shd w:val="clear" w:color="auto" w:fill="FFD700"/>`}},
		{name: "white text without its background is not lost", src: "::: section color:white background-image:a.png\nx\n:::\n", text: "x\n", not: []string{"FFFFFF"}},
		{name: "dark text on a dark box", src: "::: section background:black\nx\n:::\n", text: "x\n", want: []string{`<w:color w:val="FFFFFF"/>`}},
		{name: "variables", src: "---\ntheme:\n  name: dark\n  --brand: \"#abc\"\n---\n:span[x]{color:var(--brand)}\n\ny\n", text: "x\ny\n", want: []string{`<w:color w:val="AABBCC"/>`, `<w:r><w:t xml:space="preserve">y`}},
		{name: "details and tabs", src: "::: details title:D\nx\n:::\n\n:::: tabs\n::: tab title:One\ny\n:::\n::::\n", text: "D\nx\n\nOne\ny\n"},
		{name: "footnote", src: "a[^1]\n\n[^1]: note\n", text: "note", want: []string{`<w:vertAlign w:val="superscript"/>`, `<w:hyperlink w:anchor="link_1">`}, not: []string{"↩"}},
		{name: "page break", src: "a\n\n::: pagebreak\n\n::: card\nb\n:::\n", text: "a\n\nb\n", want: []string{`<w:pageBreakBefore/>`}},
		{name: "contents", src: "::: toc\n\n## A\n\n### B\n", text: "A\nB\n", want: []string{`<w:pStyle w:val="Contents"/>`}, not: []string{"<w:numPr>"}},
		{name: "math", src: "Euler $a_1$\n", text: "Euler a_1\n"},
		{name: "a chart that is not drawn", src: "::: chart bar title:T\nA: 1\nB: 2\n:::\n", text: "[T] A, B: 1, 2\n"},
		{name: "a picture from the web", src: "![Cat](https://a.io/cat.png)\n", text: "Cat\n", want: []string{`<w:hyperlink r:id="rIdL1">`}},
		{name: "slides", src: "---\nlayout: slides\n---\n# A\n\n---\n\n# B\n", text: "A\nB\n", want: []string{`<w:pStyle w:val="Heading1"/><w:pageBreakBefore/>`, `<w:pgSz w:w="11906"`}},
		{name: "nothing on it", src: "", text: ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			doc := export(t, tt.src, ornadoc.Options{}, nil)["word/document.xml"]
			if s := words(doc); !strings.Contains(s, tt.text) {
				t.Errorf("text %q, want %q", s, tt.text)
			}
			for _, s := range tt.want {
				if !strings.Contains(doc, s) {
					t.Errorf("missing %s in\n%s", s, doc)
				}
			}
			for _, s := range tt.not {
				if strings.Contains(doc, s) {
					t.Errorf("unwanted %s in\n%s", s, doc)
				}
			}
		})
	}
}

func TestLinkAddresses(t *testing.T) {
	rels := export(t, "::: button href:\"https://a.io/x y?b=1 2&c=2\"\nGo\n:::\n", ornadoc.Options{}, nil)["word/_rels/document.xml.rels"]
	if !strings.Contains(rels, `Target="https://a.io/x%20y?b=1%202&amp;c=2"`) {
		t.Errorf("want an encoded address in\n%s", rels)
	}
}

func TestPageSetup(t *testing.T) {
	parts := export(t, "---\ntitle: R & D\nseo:\n  lang: de\ntheme:\n  font-family: \"Inter, sans-serif\"\npdf:\n  size: A4 landscape\n  margin: 1in 0\n  header: \"{title}\"\n  footer-right: Page {page} of {pages}\n---\nx\n", ornadoc.Options{}, nil)
	for name, want := range map[string]string{
		"word/document.xml": `<w:pgSz w:w="16838" w:h="11906" w:orient="landscape"/><w:pgMar w:top="1440" w:right="567" w:bottom="1440" w:left="567"`,
		"word/header1.xml":  "R &amp; D",
		"word/footer1.xml":  `Page </w:t></w:r><w:fldSimple w:instr=" PAGE "><w:r><w:t>1</w:t></w:r></w:fldSimple><w:r><w:t xml:space="preserve"> of `,
		"word/styles.xml":   `w:ascii="Inter"`,
		"docProps/core.xml": "<dc:title>R &amp; D</dc:title>",
	} {
		if !strings.Contains(parts[name], want) {
			t.Errorf("%s: missing %s in\n%s", name, want, parts[name])
		}
	}
	if !strings.Contains(parts["word/styles.xml"], `<w:lang w:val="de"/>`) {
		t.Error("the language is lost")
	}
}

func testPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestPictures(t *testing.T) {
	dir := t.TempDir()
	for name, data := range map[string][]byte{"a.png": testPNG(t, 100, 50), "wide.png": testPNG(t, 4000, 1000), "b.svg": []byte("<svg/>"), "fake.png": []byte("no")} {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var kinds []string
	draw := func(kind string, page []byte) ([]byte, error) {
		kinds = append(kinds, kind)
		if !bytes.Contains(page, []byte(`<div id="orna-drawn">`)) || !bytes.HasSuffix(bytes.TrimSpace(page), []byte("</html>")) {
			t.Errorf("not a page: %s", page)
		}
		if kind == "chart" {
			return nil, errors.New("no")
		}
		return testPNG(t, 200, 100), nil
	}
	parts := export(t, "![A \"q\"](a.png) ![](wide.png)\n\n![S](b.svg)\n\n![F](fake.png) ![G](gone.svg)\n\n::: chart bar title:T\nA: 1\n:::\n\n::: figure src:a.png caption:C width:10%\n",
		ornadoc.Options{Dir: dir}, draw)
	doc := parts["word/document.xml"]
	for _, want := range []string{`cx="952500" cy="476250"/><wp:docPr id="1" name="Picture 1" descr="A “q”"`, `cx="6264910" cy="1566227"`, `descr="S"`, `<w:pStyle w:val="Caption"/>`} {
		if !strings.Contains(doc, want) {
			t.Errorf("missing %s in\n%s", want, doc)
		}
	}
	if s := strings.Join(kinds, " "); s != "picture chart" {
		t.Errorf("drew %s", s)
	}
	if s := words(doc); !strings.Contains(s, "F G\n[T] A: 1\n") {
		t.Errorf("pictures that cannot be shown are their text: %q", s)
	}
	if len(parts["word/media/image1.png"]) == 0 || !strings.Contains(parts["[Content_Types].xml"], `Extension="png"`) {
		t.Error("no picture in the file")
	}
}

// Word refuses to open a file with a table of more than 63 columns.
func TestWideTable(t *testing.T) {
	row := strings.Repeat("a,", 79) + "a\n"
	doc := export(t, "```csv\n"+row+row+"```\n", ornadoc.Options{}, nil)["word/document.xml"]
	if n := strings.Count(doc, "<w:gridCol "); n != maxCols || !strings.Contains(doc, "at most 63 columns") {
		t.Errorf("%d columns", n)
	}
}

func TestExamples(t *testing.T) {
	files, err := filepath.Glob("../examples/[a-z]*.orna")
	if err != nil || len(files) == 0 {
		t.Fatal("no examples", err)
	}
	for _, f := range files {
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if doc := export(t, string(src), ornadoc.Options{Dir: "../examples"}, nil)["word/document.xml"]; len(words(doc)) < 200 {
			t.Errorf("%s: hardly any text", f)
		}
	}
}

func TestColor(t *testing.T) {
	for in, want := range map[string]string{
		"#abc": "AABBCC", "#aabbcc80": "D4DDE5", "rgb(255 0 0 / 50%)": "FF8080", "rgba(0,0,0,.5)": "808080", "rgb(100%, 0%, 0%)": "FF0000",
		"transparent": "", "Teal": "008080", "linear-gradient(135deg, #111 0%, red)": "111111", "nope": "", "": "", "#12": "", "rgb(1)": "",
	} {
		if got := color(in, ""); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

// The cards of ::: pages are links, with blocks inside.
func TestLinkedCard(t *testing.T) {
	data, err := Build(&ornadoc.Result{HTML: []byte(`<body><main class="orna-page"><a class="orna-card" href="https://a.io"><div class="orna-title">T</div><p>x</p></a></main></body>`)}, ornadoc.Options{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	f, err := z.Open("word/document.xml")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := io.ReadAll(f)
	if err != nil {
		t.Fatal(err)
	}
	if s := string(doc); words(s) != "T\nx\n\n" || strings.Count(s, "<w:hyperlink r:id=") != 2 || !strings.Contains(s, "<w:tbl>") {
		t.Errorf("text %q in\n%s", words(s), s)
	}
}

func TestNotAPage(t *testing.T) {
	if _, err := Build(&ornadoc.Result{HTML: []byte("<p>x</p>")}, ornadoc.Options{}, nil); err == nil {
		t.Error("want an error")
	}
}

func TestChartsAreDrawnWithoutScripts(t *testing.T) {
	got := map[string]bool{}
	export(t, "$$x^2$$\n\n::: chart bar\nA: 1\n:::\n\n```mermaid\ngraph TD\n```\n", ornadoc.Options{}, func(kind string, page []byte) ([]byte, error) {
		got[kind] = bytes.Contains(page, []byte("<script"))
		return nil, errors.New("no")
	})
	if scripts, ok := got["chart"]; !ok || scripts {
		t.Errorf("want a chart without scripts: %v", got)
	}
	if s := noScripts("a<script>1</script>b<script src=x></script>c<script>"); s != "abc<script>" {
		t.Errorf("got %q", s)
	}
}
