package fences

import (
	"archive/zip"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/ornadoc/ornadoc/core"
)

func TestFences(t *testing.T) {
	tests := []struct {
		name    string
		src     string
		want    []string
		notWant []string
		wantErr string
	}{
		{name: "csv table", src: "```csv title:\"People\"\nName,City\n\"Doe, John\",Paris\n<script>x</script>,Rome\n```\n",
			want: []string{`<span class="orna-title">People</span>`, `<button type="button" class="orna-sort">Name</button>`,
				"<td>Doe, John</td>", "&lt;script&gt;x&lt;/script&gt;", "2 rows", `class="orna-table-search"`},
			notWant: []string{"<script>x"}},
		{name: "csv delimiter, no search, no sort", src: "```csv delimiter:; search:false sort:false\na;b\n1;2\n```\n",
			want: []string{"<th scope=\"col\" class=\"orna-num\">a</th>", "<td class=\"orna-num\">2</td>"}, notWant: []string{"orna-table-search", "orna-sort"}},
		{name: "csv bad delimiter", src: "```csv delimiter:ab\na\n```\n", wantErr: "delimiter must be one character"},
		{name: "csv empty", src: "```csv\n\n```\n", wantErr: "table has no rows"},
		{name: "csv unclosed", src: "```csv\na,b\n", wantErr: "line 1: csv: missing closing ```"},
		{name: "excel pasted cells", src: "```excel\nProduct\tPrice\nTea, green\t4.5\n```\n",
			want: []string{"<td>Tea, green</td>", "<td class=\"orna-num\">4.5</td>"}},
		{name: "excel comma fallback", src: "```excel\na,b\n1,2\n```\n", want: []string{"<td class=\"orna-num\">2</td>"}},
		{name: "excel src needs a file", src: "```excel src:x.xlsx\n```\n", wantErr: "need a document file"},
		{name: "other languages stay code", src: "```python\nprint(1)\n```\n", want: []string{"<pre", "print"}, notWant: []string{"orna-table"}},
		{name: "fence inside a longer fence stays literal", src: "````md\n```csv\na,b\n```\n````\n", want: []string{"```</span>", ">csv</span>"}, notWant: []string{"orna-table"}},
		{name: "inline math", src: "Euler $e^{i\\pi}$ and $a_1 + b_1$ cost $5 and $10. Not $ x$.\n",
			want: []string{`<span class="orna-math">\(e^{i\pi}\)</span>`, `\(a_1 + b_1\)`, "cost $5 and $10. Not $ x$."}, notWant: []string{"<em>"}},
		{name: "display and block math", src: "$$x^2$$\n\n```math\n\\frac{1}{2} < 1\n```\n",
			want: []string{`<span class="orna-math">\[x^2\]</span>`, `<div class="orna-math orna-math-block">\[\frac{1}{2} &lt; 1\]</div>`}},
		{name: "math in code stays code", src: "`$x$`\n", want: []string{"<code>$x$</code>"}, notWant: []string{"orna-math"}},
		{name: "openapi not a spec", src: "```openapi\nfoo: bar\n```\n", wantErr: "not an OpenAPI document"},
		{name: "openapi bad yaml", src: "```openapi\nopenapi: 3.0.0\npaths: [\n```\n", wantErr: "line 2"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := core.RenderBody(tt.src)
			checkResult(t, got, err, tt.want, tt.notWant, tt.wantErr)
		})
	}
}

func checkResult(t *testing.T, got string, err error, want, notWant []string, wantErr string) {
	t.Helper()
	if wantErr != "" {
		if err == nil || !strings.Contains(err.Error(), wantErr) {
			t.Fatalf("want error %q, got %v", wantErr, err)
		}
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range want {
		if !strings.Contains(blockIDRe.ReplaceAllString(got, "$1"), w) {
			t.Errorf("missing %q in\n%s", w, got)
		}
	}
	for _, w := range notWant {
		if strings.Contains(got, w) {
			t.Errorf("unexpected %q in\n%s", w, got)
		}
	}
}

const petYAML = `openapi: 3.0.3
info:
  title: Pet Store
  version: 1.2.0
  description: Manage **pets**. <script>alert(1)</script>
servers:
  - url: https://api.example.com/v1
tags:
  - name: pets
    description: Everything about pets
paths:
  /pets/{id}:
    parameters:
      - name: id
        in: path
        required: true
        schema: {type: integer, format: int64}
    get:
      tags: [pets]
      summary: Get a pet
      responses:
        "200":
          description: The pet
          content:
            application/json:
              schema: {$ref: "#/components/schemas/Pet"}
        "404": {$ref: "#/components/responses/NotFound"}
  /pets:
    post:
      tags: [pets]
      summary: Create a pet
      requestBody:
        content:
          application/json:
            schema:
              type: object
              required: [name]
              properties:
                name: {type: string}
                kind: {type: string, enum: [cat, dog]}
      responses:
        "201": {description: Created}
components:
  responses:
    NotFound: {description: Not found}
  schemas:
    Pet:
      type: object
      properties:
        name: {type: string}
        children: {type: array, items: {$ref: "#/components/schemas/Pet"}}
`

const petJSON = `{"openapi":"3.0.3","info":{"title":"Pet Store","version":"1.2.0"},
"paths":{"/pets/{id}":{"get":{"tags":["pets"],"summary":"Get a pet","responses":{"200":{"description":"The pet",
"content":{"application/json":{"schema":{"$ref":"#/components/schemas/Pet"}}}}}}}},
"components":{"schemas":{"Pet":{"type":"object","properties":{"children":{"type":"array","items":{"$ref":"#/components/schemas/Pet"}}}}}}}`

func TestOpenAPI(t *testing.T) {
	got, err := core.RenderBody("```openapi\n" + petYAML + "```\n")
	checkResult(t, got, err, []string{
		`<div class="orna-api-title">Pet Store <span class="orna-api-ver">1.2.0</span>`,
		"<strong>pets</strong>", "<code>https://api.example.com/v1</code>",
		`<div class="orna-api-tag">pets</div>`, "Everything about pets",
		`<span class="orna-api-method">GET</span><code class="orna-api-path">/pets/{id}</code>`,
		"<code>id</code></td><td>path</td><td>integer <small>(int64)</small></td><td>yes</td>",
		`<a href="#schema-Pet">Pet</a>`, "Not found", // $ref response resolved
		"Request body <code>application/json</code>", "<small>enum: cat, dog</small>",
		`id="schema-Pet"`, `array of <a href="#schema-Pet">Pet</a>`, // recursive schema terminates
	}, []string{"<script>alert"}, "")
	// paths keep spec order: /pets/{id} before /pets
	if strings.Index(got, "/pets/{id}") > strings.Index(got, `orna-api-path">/pets<`) {
		t.Error("paths are not in spec order")
	}
	gotJSON, err := core.RenderBody("```openapi\n" + petJSON + "\n```\n")
	checkResult(t, gotJSON, err, []string{`<code class="orna-api-path">/pets/{id}</code>`, `array of <a href="#schema-Pet">Pet</a>`}, nil, "")
}

func TestOpenAPIAliasBomb(t *testing.T) {
	bomb := "openapi: 3.0.0\na: &a [x,x,x,x,x,x,x,x,x,x]\nb: &b [*a,*a,*a,*a,*a,*a,*a,*a,*a,*a]\nc: &c [*b,*b,*b,*b,*b,*b,*b,*b,*b,*b]\n" +
		"d: &d [*c,*c,*c,*c,*c,*c,*c,*c,*c,*c]\ne: &e [*d,*d,*d,*d,*d,*d,*d,*d,*d,*d]\nf: [*e,*e,*e,*e,*e,*e,*e,*e,*e,*e]\n"
	_, err := core.RenderBody("```openapi\n" + bomb + "```\n")
	if err == nil || !strings.Contains(err.Error(), "too large") {
		t.Fatalf("want size error, got %v", err)
	}
}

// writeXLSX builds a minimal workbook: shared strings, numbers, inline
// strings, booleans and a skipped column.
func writeXLSX(t *testing.T, path string) {
	t.Helper()
	writeZip(t, path, map[string]string{
		"xl/workbook.xml": `<workbook xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets>` +
			`<sheet name="Summary" r:id="rId1"/><sheet name="Sales" r:id="rId2"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<Relationships><Relationship Id="rId1" Target="worksheets/sheet1.xml"/>` +
			`<Relationship Id="rId2" Target="/xl/worksheets/sheet2.xml"/></Relationships>`,
		"xl/sharedStrings.xml":     `<sst><si><t>Region</t></si><si><r><t>Rev</t></r><r><t>enue</t></r></si><si><t>EU</t></si></sst>`,
		"xl/worksheets/sheet1.xml": `<worksheet><sheetData><row r="1"><c r="A1" t="inlineStr"><is><t>summary</t></is></c></row></sheetData></worksheet>`,
		"xl/worksheets/sheet2.xml": `<worksheet><sheetData><row r="1"><c r="A1" t="s"><v>0</v></c><c r="C1" t="s"><v>1</v></c></row>` +
			`<row r="2"><c r="A2" t="s"><v>2</v></c><c r="B2" t="b"><v>1</v></c><c r="C2"><v>480.50</v></c></row></sheetData></worksheet>`,
	})
}

func writeZip(t *testing.T, path string, parts map[string]string) {
	t.Helper()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for name, body := range parts {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(body))
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestExcelFile(t *testing.T) {
	dir := t.TempDir()
	writeXLSX(t, filepath.Join(dir, "report.xlsx"))
	os.WriteFile(filepath.Join(dir, "team.csv"), []byte("Name;Age\nAna;30\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "..", "secret.xlsx"), []byte("x"), 0o644)
	os.Symlink("/etc/passwd", filepath.Join(dir, "link.xlsx"))
	doc := func(fence string) string {
		p := filepath.Join(dir, "doc.orna")
		os.WriteFile(p, []byte(fence), 0o644)
		return p
	}
	tests := []struct {
		name, src, wantErr string
		want               []string
	}{
		{name: "named sheet", src: "```excel src:report.xlsx sheet:Sales\n```\n",
			want: []string{`orna-sort">Region</button>`, `orna-sort">Revenue</button>`, "<td>EU</td><td>TRUE</td><td class=\"orna-num\">480.5</td>"}},
		{name: "first sheet", src: "```excel src:report.xlsx\n```\n", want: []string{`orna-sort">summary</button>`}},
		{name: "missing sheet", src: "```excel src:report.xlsx sheet:Nope\n```\n", wantErr: `sheet "Nope" not found (sheets: Summary, Sales)`},
		{name: "parent dir", src: "```excel src:../secret.xlsx\n```\n", wantErr: "outside the document folder"},
		{name: "root-relative cannot escape", src: "```excel src:/etc/passwd\n```\n", wantErr: "file not found"},
		{name: "symlink out", src: "```excel src:link.xlsx\n```\n", wantErr: "outside the document folder"},
		{name: "not xlsx", src: "```excel src:doc.orna\n```\n", wantErr: "not an .xlsx file"},
		{name: "csv file", src: "```csv src:team.csv delimiter:; search:false\n```\n", want: []string{`orna-sort">Age</button>`, "<td>Ana</td><td class=\"orna-num\">30</td>"}},
		{name: "csv file and rows", src: "```csv src:team.csv\na,b\n```\n", wantErr: "either src: or rows"},
		{name: "csv file outside", src: "```csv src:../secret.xlsx\n```\n", wantErr: "outside the document folder"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := core.RenderFile(doc(tt.src))
			checkResult(t, string(got), err, tt.want, nil, tt.wantErr)
		})
	}
}

func TestAssetsOnlyWhenUsed(t *testing.T) {
	plain, err := core.Render([]byte("# Hi\n"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(plain), "<script>") || strings.Contains(string(plain), "orna-table") {
		t.Error("page without fences carries fence assets")
	}
	withTable, err := core.Render([]byte("```csv\na\n1\n```\n"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(withTable)
	if !strings.Contains(s, ".orna-table{") || !strings.Contains(s, "orna-table-search") || strings.Contains(s, "window.MathJax=") {
		t.Error("csv page should have table assets only")
	}
	withMath, err := core.Render([]byte("```math\nx^2\n```\n"))
	if err != nil || !strings.Contains(string(withMath), "window.MathJax=") {
		t.Errorf("math page should include MathJax: %v", err)
	}
}

// A few bytes of CSV or xlsx must not become billions of table cells: short
// rows are padded to the widest one, and xlsx cells can sit far apart.
func TestTableSizeLimit(t *testing.T) {
	dir := t.TempDir()
	sheet := func(cells string) map[string]string {
		return map[string]string{
			"xl/workbook.xml":            `<workbook xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="S" r:id="rId1"/></sheets></workbook>`,
			"xl/_rels/workbook.xml.rels": `<Relationships><Relationship Id="rId1" Target="worksheets/sheet1.xml"/></Relationships>`,
			"xl/worksheets/sheet1.xml":   `<worksheet><sheetData>` + cells + `</sheetData></worksheet>`,
		}
	}
	var far strings.Builder // 100 cells, each in the last column of its own row
	for r := 1; r <= 100; r++ {
		fmt.Fprintf(&far, `<row r="%d"><c r="XFD%d"><v>1</v></c></row>`, r, r)
	}
	writeZip(t, filepath.Join(dir, "sparse.xlsx"), sheet(far.String()))
	writeZip(t, filepath.Join(dir, "ok.xlsx"), sheet(`<row r="1"><c r="A1"><v>7</v></c><c r="C1"><v>8</v></c></row>`))
	wide := "a" + strings.Repeat(",", 3000) + "\n" + strings.Repeat("x\n", 400)
	os.WriteFile(filepath.Join(dir, "wide.csv"), []byte(wide), 0o644)
	tests := []struct{ name, src, wantErr, want string }{
		{"sparse xlsx", "```excel src:sparse.xlsx\n```\n", "too large", ""},
		{"wide csv", "```csv src:wide.csv\n```\n", "too large", ""},
		{"control: xlsx", "```excel src:ok.xlsx\n```\n", "", "<button type=\"button\" class=\"orna-sort\">7</button>"},
		{"control: csv", "```csv\na,b\n1,2\n```\n", "", "<td class=\"orna-num\">1</td><td class=\"orna-num\">2</td>"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := filepath.Join(dir, "doc.orna")
			os.WriteFile(p, []byte(tt.src), 0o644)
			got, err := core.RenderFile(p)
			var want []string
			if tt.want != "" {
				want = []string{tt.want}
			}
			checkResult(t, string(got), err, want, nil, tt.wantErr)
		})
	}
}

// blockIDRe matches the id every block gets, for checks written before ids.
var blockIDRe = regexp.MustCompile(` id="[\w-]+"( class="orna-)`)
