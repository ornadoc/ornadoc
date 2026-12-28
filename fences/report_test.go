package fences

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/ornadoc/ornadoc/core"
	"github.com/ornadoc/ornadoc/data"
)

const dealsCSV = "Customer,Region,Value,Rate\nA,EU,\"$1,200\",5\nB,US,300,-2\nC,EU,,4\n<d>,US,50,0\n"

func render(t *testing.T, dir, src string) (string, error) {
	t.Helper()
	r, err := core.RenderWith([]byte(src), core.Options{Dir: dir})
	if err != nil {
		return "", err
	}
	_, body, _ := strings.Cut(string(r.HTML), "<body")
	return body, nil
}

func write(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestReportTables(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"deals.csv": dealsCSV})
	const front = "---\ndata:\n  deals: deals.csv\nvars:\n  min: 100\n---\n"
	for _, tc := range []struct {
		name, opts string
		want, not  []string
		err        string
	}{
		{name: "numbers at the right, text escaped", want: []string{`<td>A</td><td>EU</td><td class="orna-num">$1,200</td>`, `<th scope="col" class="orna-num">`, "&lt;d&gt;"}, not: []string{"<tfoot", "data-v", "<d>"}},
		{name: "named data, chosen rows and columns", opts: `src:deals where:"Region = eu" columns:"Value, Customer"`, want: []string{`<td class="orna-num">$1,200</td><td>A</td>`, "2 rows"}, not: []string{">B<"}},
		{name: "variables", opts: `where:"Value > {{min}}"`, want: []string{"2 rows"}},
		{name: "total and format", opts: `total:"Value; Rate: average" format:"Value: $0,0; Rate: +0.0%"`,
			want: []string{`data-v="1200">$1,200<`, ">+5.0%<", ">-2.0%<", `<tfoot><tr><td>Total</td><td></td><td class="orna-num">$1,550</td><td class="orna-num">+1.8%</td></tr></tfoot>`, "4 rows"}},
		{name: "one format", opts: `format:"0.00"`, want: []string{">1200.00<", ">-2.00<", ">EU<"}},
		{name: "subtotals", opts: `subtotal:Region total:Value`, want: []string{`<tr class="orna-subtotal"><td>EU total</td><td></td><td class="orna-num">1200</td>`, "US total", ">Total<", ">1550<", "4 rows"}, not: []string{"orna-sort", "<input"}},
		{name: "groups", opts: `columns:"Region, Value" group:sum total:Value`, want: []string{`<td>EU</td><td class="orna-num">1200</td>`, `<td>US</td><td class="orna-num">350</td>`, "2 rows"}},
		{name: "highlight", opts: `highlight:"Rate < 0: red; Region = EU: #123456"`, want: []string{`<td class="orna-num" style="color:light-dark(#b91c1c,#f87171);font-weight:600">-2</td>`, `<td style="color:#123456;font-weight:600">EU</td>`}},
		{name: "unsafe color", opts: `highlight:"Rate < 0: red}x{"`, err: "unsafe CSS value"},
		{name: "no color", opts: `highlight:"Rate < 0"`, err: "needs a color"},
		{name: "subtotal without total", opts: `subtotal:Region`, err: "total:"},
		{name: "total of text", opts: `total:Customer`, err: `"A" is not a number`},
		{name: "format of text", opts: `format:"Region: 0"`, err: `"EU" is not a number`},
		{name: "unknown total", opts: `total:"Value: mode"`, err: "average, median"},
		{name: "unknown column", opts: `columns:Nope`, err: "columns: Customer, Region, Value, Rate"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if !strings.Contains(tc.opts, "src:") {
				tc.opts = "src:deals.csv " + tc.opts
			}
			out, err := render(t, dir, front+"```csv "+tc.opts+"\n```\n")
			if tc.err != "" {
				if err == nil || !strings.Contains(err.Error(), tc.err) {
					t.Fatalf("want an error with %q, got %v", tc.err, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			out, _, _ = strings.Cut(out, "<script")
			for _, w := range tc.want {
				if !strings.Contains(out, w) {
					t.Errorf("missing %q in %s", w, out)
				}
			}
			for _, n := range tc.not {
				if strings.Contains(out, n) {
					t.Errorf("unexpected %q in %s", n, out)
				}
			}
		})
	}
}

func TestCalc(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"deals.csv": dealsCSV, "months.csv": "Month,Total\nOct,550\nNov,588\n", ".ornarc": "vars:\n  goal: 1000\n"})
	const front = "---\ntitle: Report {{month}}\ndata:\n  deals: deals.csv\n  months:\n    src: months.csv\nvars:\n  region: EU\ncalc:\n" +
		"  won: sum(deals.Value where Region = {{region}}) | $0,0 # booked\n  share: won / Goal * 100 | 0%\n  month: last(months.Month)\n  growth: change(months.Total) | +0.0%\n  none: 1 / 0 | $0\n  lost: count(deals where Region = APAC)\n---\n"
	out, err := render(t, dir, front+"{{won}} is {{share}} in {{month}}, {{growth}}, {{none}}.\n\n"+
		"{{ if ge .won .goal }}AHEAD{{ else }}BEHIND{{ end }} {{ if gt .share 130 }}HIGH{{ end }} {{ if lt .none 1 }}LESS{{ end }} {{ if eq .lost 0 }}NOLOSS{{ end }} {{ if eq .month \"Nov\" }}NOVEMBER{{ end }} [{{ .won }}]\n\n"+
		"::: chart bar title:\"Won {{won}}\" lines:\"Now: {{won}}\"\nA: 1\n:::\n")
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{"$1,200 is 120% in Nov, +6.9%, n/a.", "AHEAD", "NOLOSS", "NOVEMBER", "[$1,200]", "<title>Won $1,200</title>", "<title>Now 1200</title>"} {
		if !strings.Contains(out, w) {
			t.Errorf("missing %q in %s", w, out)
		}
	}
	for _, n := range []string{"BEHIND", "HIGH", "LESS"} {
		if strings.Contains(out, n) {
			t.Errorf("unexpected %q", n)
		}
	}
	for calc, want := range map[string]string{
		"calc:\n  a: b + 1\n  b: a + 1":                             "calc a needs itself: a -> b -> a",
		"calc:\n  a: nope + 1":                                      "calc a: unknown name",
		"calc:\n  a: sum(x.Y)":                                      `no data "x"`,
		"calc:\n  a: 1 | nope":                                      "calc a: format",
		"calc:\n  1a: 1":                                            "not a name",
		"vars:\n  a: 1\ncalc:\n  a: 1":                              "already a variable",
		"data:\n  d:\n    file: x.csv":                              "unknown key file",
		"data:\n  d: ../x.csv\ncalc:\n  a: count(d)":                "calc a:",
		"data:\n  d: /etc/passwd\ncalc:\n  a: count(d)":             "file not found",
		"data:\n  d: .ornarc\ncalc:\n  a: count(d)":                 "hidden",
		"calc:\n  a: 1\n---\n{{ if gt .title 1 }}x{{ end }}\n\n---": "is not a number",
	} {
		if _, err := render(t, dir, "---\n"+calc+"\n---\nx\n"); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: want an error with %q, got %v", calc, want, err)
		}
	}
	var chain strings.Builder
	for i := range 200 {
		fmt.Fprintf(&chain, "  a%d: a%d + 1\n", i, i+1)
	}
	if _, err := render(t, dir, "---\ncalc:\n"+chain.String()+"  a200: 1\n---\nx\n"); err == nil || !strings.Contains(err.Error(), "need each other") {
		t.Errorf("a long chain must stop, got %v", err)
	}
}

// An incremental build renders a page again when a file that only calc: reads has changed.
func TestCalcFilesAreDeps(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"n.csv": "A,B\nx,1\n"})
	o := core.Options{Dir: dir, Root: dir}
	r, err := core.RenderWith([]byte("---\ndata:\n  n: n.csv\ncalc:\n  v: sum(n.B)\n---\n{{v}}\n"), o)
	if err != nil {
		t.Fatal(err)
	}
	if !r.Deps.Unchanged(o) {
		t.Error("nothing changed yet")
	}
	write(t, dir, map[string]string{"n.csv": "A,B\nx,2\n"})
	if r.Deps.Unchanged(o) {
		t.Error("the page depends on n.csv")
	}
}

func TestFileCache(t *testing.T) {
	c := &fileCache{files: map[core.FileHash]*parsedFile{}, limit: 400}
	file := func(text string) core.File { return core.File{Data: []byte(text), Hash: sha256.Sum256([]byte(text))} }
	one := file("A,B\nx,1\n")
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if tb, err := c.table(one, tableID{}); err != nil || len(tb.Rows) != 1 {
				t.Errorf("got %v, %v", tb, err)
			}
		})
	}
	wg.Wait()
	a, _ := c.table(one, tableID{})
	b, _ := c.table(one, tableID{})
	if &a.Rows[0] != &b.Rows[0] {
		t.Error("the same file was read twice")
	}
	for i := range 20 {
		if _, err := c.table(file(fmt.Sprintf("A,B\nx,%d\n", 100+i)), tableID{}); err != nil {
			t.Fatal(err)
		}
	}
	if len(c.files) > 7 || len(c.files) != len(c.order) {
		t.Errorf("%d files kept over the limit", len(c.files))
	}
	if tb, _ := c.table(one, tableID{}); tb.Rows[0][1] != "1" {
		t.Error("an evicted file must be read again")
	}
	if _, err := c.table(file("not a zip"), tableID{excel: true}); err == nil {
		t.Error("want an error")
	}
}

func TestWorkbookIsOpenedOnce(t *testing.T) {
	dir := t.TempDir()
	writeXLSX(t, filepath.Join(dir, "r.xlsx"))
	raw, err := os.ReadFile(filepath.Join(dir, "r.xlsx"))
	if err != nil {
		t.Fatal(err)
	}
	f := &parsedFile{tables: map[tableID]data.Table{}}
	if _, err := f.table(raw, tableID{excel: true, sheet: "Sales"}); err != nil {
		t.Fatal(err)
	}
	book := f.book
	if _, err := f.table(raw, tableID{excel: true, sheet: "Summary"}); err != nil || f.book != book {
		t.Errorf("the second sheet opened the workbook again: %v", err)
	}
}

// Blocks share the rows of a file, so one that sorts or groups them must not change the next.
func TestBlocksDoNotChangeSharedRows(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"d.csv": "Name,Region,Value\nr1,EU,3\nr2,US,1\nr3,EU,2\n"})
	out, err := render(t, dir, "```csv src:d.csv subtotal:Region total:Value format:\"$0\"\n```\n\n```csv src:d.csv columns:\"Region, Value\" group:sum\n```\n\n# Plain\n\n```csv src:d.csv\n```\n")
	if err != nil {
		t.Fatal(err)
	}
	_, plain, _ := strings.Cut(out, "Plain</h1>")
	want := `<tr><td>r1</td><td>EU</td><td class="orna-num">3</td></tr><tr><td>r2</td><td>US</td><td class="orna-num">1</td></tr><tr><td>r3</td><td>EU</td><td class="orna-num">2</td></tr>`
	if !strings.Contains(plain, want) {
		t.Errorf("the rows changed: %s", plain)
	}
}

func TestCountOfText(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"d.csv": "Stage,Customer\nWon,A\nLost,B\nWon,C\n"})
	out, err := render(t, dir, "```csv src:d.csv columns:\"Stage, Customer\" group:count\n```\n")
	if err != nil || !strings.Contains(out, `<td>Won</td><td class="orna-num">2</td>`) {
		t.Errorf("got %v, %s", err, out)
	}
}
