package blocks_test

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ornadoc/ornadoc"
)

// workbook builds an .xlsx with one sheet. Styles: 1 = date, 2 = percent.
func workbook(t *testing.T, rows string) []byte {
	t.Helper()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for name, body := range map[string]string{
		"xl/workbook.xml":            `<workbook xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="Sales" r:id="r1"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<Relationships><Relationship Id="r1" Target="worksheets/sheet1.xml"/></Relationships>`,
		"xl/styles.xml":              `<styleSheet><cellXfs><xf numFmtId="0"/><xf numFmtId="14"/><xf numFmtId="10"/></cellXfs></styleSheet>`,
		"xl/worksheets/sheet1.xml":   `<worksheet><sheetData>` + rows + `</sheetData></worksheet>`,
	} {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func txt(ref, s string) string {
	return `<c r="` + ref + `" t="inlineStr"><is><t>` + s + `</t></is></c>`
}

func TestChartFiles(t *testing.T) {
	dir := t.TempDir()
	for name, data := range map[string]string{
		"money.csv": "Month,Region,Revenue,Costs,\nJan,EU,\"$1,200,000\",\"(1,500)\",\nFeb,US,\"1,350,000 €\",-$20,\n,,,,\n",
		"gaps.csv":  "Month,Web,App\nJan,1,\nFeb,,5\nMar,3,n/a\nApr,4,-\n",
		"eu.csv":    "Luna;Total;Medie\nIan;1.200;2,5\nFeb;1.300;3,25\n",
		"semi.csv":  "Luna;Total\nIan;1.200\n",
		"mixed.csv": "Month,A\nJan,\"2,5\"\nFeb,1234.5\n",
		"zero.csv":  "Month,A\nJan,\"0,125\"\n",
		"short.csv": "Month,A,B\nJan,1.2M,2\n",
		"group.csv": "Month,A\nJan,\"1,23,4\"\n",
		"blank.csv": "Month,A\nJan,\n",
		"xy.csv":    "Name,Price,Sold\na,\"$1,000\",5\nb,20,\n",
		"text.csv":  "Name,Region\na,EU\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// An empty first row and column, a date, a percent and a missing last cell.
	book := workbook(t, `<row r="2">`+txt("B2", "Day")+txt("C2", "Rate")+txt("D2", "Won")+`</row>`+
		`<row r="3"><c r="B3" s="1"><v>46378</v></c><c r="C3" s="2"><v>0.07</v></c><c r="D3"><v>1.567</v></c></row>`+
		`<row r="4"><c r="B4" s="1"><v>46379</v></c><c r="C4" s="2"><v>0.4567</v></c></row>`)
	if err := os.WriteFile(filepath.Join(dir, "book.xlsx"), book, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, chart string
		want, not   []string
		err         string
	}{
		{name: "money, a text column and empty columns", chart: "bar src:money.csv",
			want: []string{"Revenue 1200000<", "Revenue 1350000<", "Costs -1500<", "Costs -20<"}, not: []string{"Region"}},
		{name: "picked columns", chart: `bar src:money.csv columns:"Region, Costs"`, want: []string{">EU<", "Costs -1500<"}, not: []string{"Revenue", ">Jan<"}},
		{name: "unknown column", chart: `bar src:money.csv columns:"Month, Profit"`, err: `no column "Profit" (columns: Month, Region, Revenue, Costs)`},
		{name: "one column", chart: `bar src:money.csv columns:Month`, err: "columns"},
		{name: "a picked text column", chart: `bar src:money.csv columns:"Month, Region"`, err: `row "Jan", column "Region": "EU" is not a number`},
		{name: "only text", chart: "bar src:text.csv", err: "not a number"},
		{name: "blanks are gaps, not zeros", chart: "bar src:gaps.csv stats:average", want: []string{"Web average 2.67<", "App average 5<"}, not: []string{"NaN", "App 0<"}},
		{name: "decimal commas in one column decide for the file", chart: "bar src:eu.csv delimiter:;", want: []string{"Total 1200<", "Medie 3.25<"}},
		{name: "a semicolon file has decimal commas", chart: "bar src:semi.csv delimiter:;", want: []string{"Total 1200<"}},
		{name: "a leading zero is a decimal comma", chart: "bar src:zero.csv", want: []string{"A 0.125<"}},
		{name: "both kinds of decimals", chart: "bar src:mixed.csv", err: `"1234.5" is not a number`},
		{name: "wrong grouping", chart: "bar src:group.csv", err: "not a number"},
		{name: "a unit is not dropped in silence", chart: "bar src:short.csv", err: `"1.2M" is not a number`},
		{name: "no numbers", chart: "bar src:blank.csv", err: "no numbers"},
		{name: "scatter", chart: `scatter src:xy.csv columns:"Price, Sold"`, want: []string{"Sold (1000, 5)<"}, not: []string{"(20,"}},
		{name: "excel", chart: "bar src:book.xlsx sheet:Sales", want: []string{">2026-12-22<", "Rate 7<", "Rate 45.67<", "Won 1.567<"}, not: []string{"NaN"}},
		{name: "excel sheet", chart: "bar src:book.xlsx sheet:Nope", err: `sheet "Nope" not found`},
		{name: "sheet of a csv", chart: "bar src:gaps.csv sheet:A", err: ".xlsx"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, err := ornadoc.RenderWith([]byte("::: chart "+tc.chart+"\n:::\n"), ornadoc.Options{Dir: dir})
			if tc.err != "" {
				if err == nil || !strings.Contains(err.Error(), tc.err) {
					t.Fatalf("want an error with %q, got %v", tc.err, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			check(t, string(r.HTML), tc.want, tc.not)
		})
	}
}

func check(t *testing.T, out string, want, not []string) {
	t.Helper()
	_, svg, _ := strings.Cut(out, "<figure")
	for _, w := range want {
		if !strings.Contains(svg, w) {
			t.Errorf("missing %q in %s", w, svg)
		}
	}
	for _, n := range not {
		if strings.Contains(svg, n) {
			t.Errorf("unexpected %q in %s", n, svg)
		}
	}
}

func TestChartBlanks(t *testing.T) {
	dense := "labels: " + strings.Repeat("a, ", 79) + "a\nX: 7, " + strings.Repeat(", ", 40) + strings.Repeat("1, ", 38) + "2"
	for _, tc := range []struct {
		name, chart string
		count       map[string]int
	}{
		{"a line breaks at a blank", "line\nlabels: a, b, c, d, e\nX: 1, 2, , 3, 4", map[string]int{"<polyline": 2, "<circle": 4}},
		{"an area too", "area\nlabels: a, b, c, d, e\nX: 1, 2, , 3, 4", map[string]int{"<polygon": 2}},
		{"a stacked area counts it as 0", "area stacked\nlabels: a, b, c\nX: 1, , 3\nY: 1, 2, 3", map[string]int{"<polygon": 2}},
		{"stacked stats skip labels without data", "bar stacked stats:average\nlabels: a, b, c\nX: 10, 20, \nY: 10, , ", map[string]int{">Average 20<": 2, "<rect": 5}},
		{"a lone point on a dense line shows", "line\n" + dense, map[string]int{"<circle": 1}},
		{"donut", "donut legend:bottom\nA: 1\nB:\nC: 1", map[string]int{"<path": 2, "B (0%)": 1}},
		{"money in place", "bar lines:\"Goal: $30\"\nA: $20\nB: 45%", map[string]int{"<title>20<": 1, "<title>45<": 1, "Goal 30<": 2}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, err := ornadoc.RenderBody("::: chart " + tc.chart + "\n:::\n")
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(out, "NaN") {
				t.Errorf("NaN in %s", out)
			}
			for w, n := range tc.count {
				if got := strings.Count(out, w); got != n {
					t.Errorf("%q appears %d times, want %d, in %s", w, got, n, out)
				}
			}
		})
	}
	for src, want := range map[string]string{
		"bar\nA:\nB:":                "no numbers",
		"bar lines:\"T:\"\nA: 1":     "not a number",
		"bar\nA: 1 2":                "not a number", // a forgotten comma is not 12
		"bar\nA: --5":                "not a number",
		"bar columns:\"A, B\"\nA: 1": "src:",
	} {
		if _, err := ornadoc.RenderBody("::: chart " + src + "\n:::\n"); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: want an error with %q, got %v", src, want, err)
		}
	}
}
