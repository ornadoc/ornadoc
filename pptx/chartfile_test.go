package pptx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ornadoc/ornadoc/core"
)

// A chart that cannot be drawn becomes a table of what it reads from its file.
func TestDeckChartFile(t *testing.T) {
	t.Setenv("ORNA_CONFIG", "")
	dir := t.TempDir()
	for name, data := range map[string]string{"s.csv": "Month;Region;Sales\nJan;EU;700\n", "bad.xlsx": "not a zip"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	src := "---\nlayout: slides\n---\n## A\n\n::: chart bar src:s.csv delimiter:; columns:\"Month, Sales\"\n:::\n\n---\n\n## B\n\n::: chart bar src:bad.xlsx\n:::\n"
	data, err := Build([]byte(src), core.Options{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	p := parts(t, data)
	one, two := p["ppt/slides/slide1.xml"], p["ppt/slides/slide2.xml"]
	if !strings.Contains(one, "700") || !strings.Contains(one, "Month") || strings.Contains(one, "Region") {
		t.Errorf("want the chosen columns as a table, got %s", one)
	}
	if !strings.Contains(two, "[chart: not an .xlsx file") || strings.Contains(two, "not a zip") {
		t.Errorf("want a note for a broken workbook, got %s", two)
	}
}

// The editable table shows the rows, formats and total of the web page, the total also when rows are cut.
func TestDeckReportTable(t *testing.T) {
	t.Setenv("ORNA_CONFIG", "")
	dir := t.TempDir()
	rows := "Name,Stage,Value\nSecret,Lost,1\n" + strings.Repeat("A,Won,1000\n", 20)
	if err := os.WriteFile(filepath.Join(dir, "s.csv"), []byte(rows), 0o600); err != nil {
		t.Fatal(err)
	}
	src := "---\nlayout: slides\ndata:\n  s: s.csv\ncalc:\n  all: sum(s.Value) | $0,0\n---\n## A\n\nIn all {{all}}\n\n```csv src:s where:\"Stage = Won\" total:Value format:\"$0,0\"\n```\n"
	data, err := Build([]byte(src), core.Options{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	one := parts(t, data)["ppt/slides/slide1.xml"]
	for _, w := range []string{"$20,001", "$1,000", "$20,000", "Total"} {
		if !strings.Contains(one, w) {
			t.Errorf("missing %q", w)
		}
	}
	if strings.Contains(one, "Secret") {
		t.Error("a row that where: leaves out is in the deck")
	}
}
