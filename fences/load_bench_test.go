package fences

import (
	"archive/zip"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ornadoc/ornadoc/core"
)

// BenchmarkWorkbookInTenBlocks renders a page with ten tables of one workbook, 20,000 rows long.
func BenchmarkWorkbookInTenBlocks(b *testing.B) {
	var rows strings.Builder
	rows.WriteString(`<row r="1"><c r="A1" t="inlineStr"><is><t>Region</t></is></c><c r="B1" t="inlineStr"><is><t>Value</t></is></c></row>`)
	for i := 2; i <= 20001; i++ {
		fmt.Fprintf(&rows, `<row r="%d"><c r="A%d" t="inlineStr"><is><t>R%d</t></is></c><c r="B%d"><v>%d.5</v></c></row>`, i, i, i%9, i, i)
	}
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for name, body := range map[string]string{
		"xl/workbook.xml":            `<workbook xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="S" r:id="r1"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<Relationships><Relationship Id="r1" Target="worksheets/sheet1.xml"/></Relationships>`,
		"xl/worksheets/sheet1.xml":   `<worksheet><sheetData>` + rows.String() + `</sheetData></worksheet>`,
	} {
		w, err := z.Create(name)
		if err != nil {
			b.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			b.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		b.Fatal(err)
	}
	dir := b.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "b.xlsx"), buf.Bytes(), 0o600); err != nil {
		b.Fatal(err)
	}
	src := []byte(strings.Repeat("```excel src:b.xlsx group:sum\n```\n\n", 10))
	for _, cached := range []bool{false, true} {
		b.Run(fmt.Sprintf("cached=%v", cached), func(b *testing.B) {
			for range b.N {
				limit := int64(maxCached)
				parsed = &fileCache{files: map[core.FileHash]*parsedFile{}, limit: limit}
				if !cached { // every block opens the file for itself
					for range 10 {
						parsed = &fileCache{files: map[core.FileHash]*parsedFile{}, limit: limit}
						if _, err := core.RenderWith(src[:len(src)/10], core.Options{Dir: dir}); err != nil {
							b.Fatal(err)
						}
					}
					continue
				}
				if _, err := core.RenderWith(src, core.Options{Dir: dir}); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
