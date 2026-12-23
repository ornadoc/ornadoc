package fences

import (
	"strings"

	"github.com/ornadoc/ornadoc/core"
)

// ```excel                       cells pasted from Excel / Google Sheets (tab-separated)
// ```excel src:report.xlsx sheet:Sales   a workbook next to the document
func init() {
	core.RegisterFence("excel", core.Directive{Render: renderExcel, Options: append(tableOptions, "src", "sheet"),
		CSS: tableCSS, JS: tableJS})
}

func renderExcel(ctx *core.Context, b *core.Block) (string, error) {
	if src := b.Attrs["src"]; src != "" {
		data, err := ctx.ReadFile(src)
		if err != nil {
			return "", err
		}
		rows, err := readXLSX(data, b.Attrs["sheet"])
		if err != nil {
			return "", err
		}
		return renderTable(ctx, b, rows)
	}
	sep := ','
	if strings.Contains(b.Body, "\t") { // pasted cells are tab-separated
		sep = '\t'
	}
	rows, err := parseDelimited(b.Body, sep)
	if err != nil {
		return "", err
	}
	return renderTable(ctx, b, rows)
}
