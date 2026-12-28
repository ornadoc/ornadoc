package fences

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// page renders a formula over the data file d, and returns what {{r}} shows.
func page(t *testing.T, dir, file, formula string) (string, error) {
	t.Helper()
	out, err := render(t, dir, "---\ndata:\n  d: "+file+"\ncalc:\n  r: "+formula+"\n---\nR={{r}};\n")
	_, out, _ = strings.Cut(out, "R=")
	out, _, _ = strings.Cut(out, ";")
	return out, err
}

// The same numbers in the files that programs write give the same total.
func TestCalcFileFormats(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{
		"plain.csv":   "Name,Value\na,1200.5\nb,300\n",
		"bom.csv":     "\ufeffName,Value\r\na,1200.5\r\nb,300\r\n",
		"quoted.csv":  "\"Name\",\"Value\"\n\"a, b\",\"$1,200.50\"\nb,\"300\"\n",
		"spaces.csv":  " Name , Value \n a , 1200.5 \n b , 300 \n",
		"holes.csv":   "Name,,Value\n\na,,1200.5\n,,\nb,,300\nc,,\n",
		"noline.csv":  "Name,Value\na,1200.5\nb,300",
		"blanks.csv":  "Name,Value\na,1200.5\nb,n/a\nc,-\nd,300\n",
		"unicode.csv": "Name,Value\nÄpfel,1\u202f200.5\n日本,300\n",
	})
	for _, f := range []string{"plain", "bom", "quoted", "spaces", "holes", "noline", "blanks", "unicode"} {
		if got, err := page(t, dir, f+".csv", "sum(d.Value) | 0,0.00"); err != nil || got != "1,500.50" {
			t.Errorf("%s: got %q, %v", f, got, err)
		}
	}
	write(t, dir, map[string]string{"euro.csv": "Name;Value\na;1.200,50\nb;300\n", "tabs.tsv": "Name\tValue\na\t1200.5\nb\t300\n"})
	for file, delimiter := range map[string]string{"euro.csv": ";", "tabs.tsv": "tab"} {
		if got, err := page(t, dir, "\n    src: "+file+"\n    delimiter: \""+delimiter+"\"", "sum(d.Value) | 0,0.00"); err != nil || got != "1,500.50" {
			t.Errorf("%s: got %q, %v", file, got, err)
		}
	}
}

func TestCalcExcel(t *testing.T) {
	dir := t.TempDir()
	writeXLSX(t, filepath.Join(dir, "r.xlsx"))
	sheet := func(name string) string { return "\n    src: r.xlsx\n    sheet: " + name }
	if got, err := page(t, dir, sheet("Sales"), "sum(d.Revenue where Region = EU) * 2 | $0,0"); err != nil || got != "$961" {
		t.Errorf("got %q, %v", got, err)
	}
	if _, err := page(t, dir, sheet("Nope"), "sum(d.Revenue)"); err == nil || !strings.Contains(err.Error(), "Nope") {
		t.Errorf("a sheet that is not there: %v", err)
	}
	if _, err := page(t, dir, "r.xlsx", "sum(d.Revenue)"); err == nil || !strings.Contains(err.Error(), "no column") {
		t.Errorf("the first sheet has no Revenue: %v", err)
	}
}

// A file that is missing or broken stops the page with an error that names the
// formula: a report must never show a number made of nothing.
func TestCalcBadFiles(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{
		"empty.csv": "", "spaces.csv": " \n\n", "header.csv": "Name,Value\n", "ragged.csv": "Name,Value\na,1\nb\n",
		"wide.csv": "Name,Value\na,1,2\n", "open.csv": "Name,Value\n\"a,1\nb,2\n", "word.csv": "Name,Value\na,1\nb,oops\n",
		"error.csv": "Name,Value\na,#DIV/0!\n", "semi.csv": "Name;Value\na;1\n", "bytes.csv": "Name,Value\na,\x00\xff\n",
		"text.xlsx": "Name,Value\na,1\n", "twice.csv": "Name,Value,Value\na,1,2\n",
	})
	if err := os.Mkdir(filepath.Join(dir, "folder.csv"), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(dir, "hollow.xlsx"))
	if err != nil {
		t.Fatal(err)
	}
	if err := zip.NewWriter(f).Close(); err != nil {
		t.Fatal(err)
	}
	f.Close()
	for file, want := range map[string]string{
		"missing.csv":         "file not found",
		"missing.xlsx":        "file not found",
		"no/such/dir.csv":     "file not found",
		"../outside.csv":      "file not found",
		"/etc/passwd":         "file not found",
		"https://x.org/a.csv": "",
		"folder.csv":          "is a directory",
		"empty.csv":           "is empty",
		"spaces.csv":          "is empty",
		"ragged.csv":          "csv row 3 has 1 cells, expected 2",
		"wide.csv":            "csv row 2 has 3 cells, expected 2",
		"open.csv":            "csv row 2 has 1 cells, expected 2",
		"word.csv":            `row "b", column "Value": "oops" is not a number`,
		"error.csv":           `"#DIV/0!" is not a number`,
		"semi.csv":            `no column "Value" (columns: Name;Value)`,
		"bytes.csv":           "is not a number",
		"twice.csv":           "two columns",
		"text.xlsx":           "not an .xlsx file",
		"hollow.xlsx":         "",
	} {
		got, err := page(t, dir, file, "sum(d.Value)")
		if err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), "calc r") {
			t.Errorf("%s: want an error with %q, got %q, %v", file, want, got, err)
		}
	}
	// A file with only a header is a report without rows yet.
	for formula, want := range map[string]string{"sum(d.Value) | $0": "$0", "count(d)": "0", "average(d.Value) | $0": "n/a", "last(d.Name)": "n/a", "change(d.Value)": "n/a", "10 / sum(d.Value)": "n/a"} {
		if got, err := page(t, dir, "header.csv", formula); err != nil || got != want {
			t.Errorf("%s without rows: got %q, %v, want %q", formula, got, err, want)
		}
	}
}

// Charts and tables fail the same way when the file is not there.
func TestMissingFileInBlocks(t *testing.T) {
	dir := t.TempDir()
	for _, src := range []string{"```csv src:gone.csv\n```\n", "```excel src:gone.xlsx\n```\n", "---\ndata:\n  d: gone.csv\n---\n```csv src:d\n```\n"} {
		if _, err := render(t, dir, src); err == nil || !strings.Contains(err.Error(), "file not found") {
			t.Errorf("%q: got %v", src, err)
		}
	}
	// A name under data: that nothing uses is not read.
	if _, err := render(t, dir, "---\ndata:\n  d: gone.csv\n---\nx\n"); err != nil {
		t.Error(err)
	}
}

// Formulas of formulas use the exact result, not the rounded text.
func TestCalcChainIsExact(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"d.csv": "Name,Value\na,1\nb,1\nc,0\n"})
	out, err := render(t, dir, "---\ndata:\n  d: d.csv\nvars:\n  price: $1,500.50\n  rate: 20%\n  word: big\ncalc:\n"+
		"  third: average(d.Value) | 0\n  all: third * 3\n  z: a2 + 1\n  a2: 2\n  tax: price * rate / 100 | $0,0.00\n---\n[{{third}}][{{all}}][{{z}}][{{tax}}]\n")
	if err != nil || !strings.Contains(out, "[1][2][3][$300.10]") {
		t.Errorf("got %v, %s", err, out)
	}
	if _, err := render(t, dir, "---\nvars:\n  word: big\ncalc:\n  x: word * 2\n---\nx\n"); err == nil || !strings.Contains(err.Error(), `"big" is text`) {
		t.Errorf("a word times 2: %v", err)
	}
}

// Table totals and groups use the same exact numbers as formulas.
func TestTotalsAreExact(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"d.csv": "Region,Value\nEU,99999999999999.99\nEU,0.02\nUS,0.1\nUS,0.2\n"})
	for opts, want := range map[string]string{
		"total:Value":                              `<td>Total</td><td class="orna-num">100000000000000.31</td>`,
		"total:Value format:\"$0,0.00\"":           `<td>Total</td><td class="orna-num">$100,000,000,000,000.31</td>`,
		"subtotal:Region total:Value":              `<td>US total</td><td class="orna-num">0.3</td>`,
		"group:sum columns:\"Region, Value\"":      `<td>EU</td><td class="orna-num">100000000000000.01</td>`,
		"total:\"Value: average\" format:\"0.00\"": `>25000000000000.08<`,
	} {
		out, err := render(t, dir, "```csv src:d.csv "+opts+"\n```\n")
		if err != nil || !strings.Contains(out, want) {
			t.Errorf("%s: missing %s, %v", opts, want, err)
		}
	}
}

// Excel stores 4.6 as 4.5999999999999996.
func TestExcelFractions(t *testing.T) {
	dir := t.TempDir()
	writeZip(t, filepath.Join(dir, "f.xlsx"), map[string]string{
		"xl/workbook.xml":            `<workbook xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="S" r:id="r1"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<Relationships><Relationship Id="r1" Target="worksheets/sheet1.xml"/></Relationships>`,
		"xl/worksheets/sheet1.xml": `<worksheet><sheetData><row r="1"><c r="A1" t="inlineStr"><is><t>N</t></is></c><c r="B1" t="inlineStr"><is><t>V</t></is></c></row>` +
			`<row r="2"><c r="A2" t="inlineStr"><is><t>a</t></is></c><c r="B2"><v>4.5999999999999996</v></c></row></sheetData></worksheet>`,
	})
	for formula, want := range map[string]string{"first(d.V) - 4.6": "0", "1 / (first(d.V) - 4.6)": "n/a", "count(d where V = 4.6)": "1"} {
		if got, err := page(t, dir, "f.xlsx", formula); err != nil || got != want {
			t.Errorf("%s = %q, %v, want %q", formula, got, err, want)
		}
	}
}

// A goal can be written like money, in formulas and in conditions.
func TestMoneyInConditions(t *testing.T) {
	out, err := render(t, t.TempDir(), "---\nvars:\n  goal: $120,000\n  low: 5\ncalc:\n  won: goal + 1\n---\n{{ if gt .won .goal }}AHEAD{{ end }} {{ if lt .low .goal }}LOW{{ end }}\n")
	if err != nil || !strings.Contains(out, "AHEAD LOW") {
		t.Errorf("got %v, %s", err, out)
	}
}

func TestCalcRoundUpDown(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"d.csv": "Name,Value\na,1200.5049\nb,0.4\n"})
	for formula, want := range map[string]string{
		"roundup(sum(d.Value), 3)":            "1200.905", // all decimals that were asked for, not two
		"rounddown(2.9999, 3)":                "2.999",
		"rounddown(sum(d.Value), 1) | $0,0.0": "$1,200.9",
		"roundup(sum(d.Value), -2) | $0,0":    "$1,300",
		"rounddown(2.9999, 3) / 3":            "1", // a new number: two decimals as before
		"roundup(1 / 0, 3)":                   "n/a",
	} {
		if got, err := page(t, dir, "d.csv", formula); err != nil || got != want {
			t.Errorf("%s: got %q, %v, want %q", formula, got, err, want)
		}
	}
}
