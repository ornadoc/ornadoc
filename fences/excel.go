package fences

import (
	"slices"
	"strings"

	"github.com/ornadoc/ornadoc/core"
	"github.com/ornadoc/ornadoc/data"
)

// ```excel                       cells pasted from Excel / Google Sheets (tab-separated)
// ```excel src:report.xlsx sheet:Sales   a workbook next to the document
func init() {
	core.RegisterFence("excel", core.Directive{Render: renderExcel, Options: append(slices.Clone(tableOptions), "sheet", "delimiter"),
		CSS: tableCSS, JS: tableJS})
}

func renderExcel(ctx *core.Context, b *core.Block) (string, error) {
	if b.Attrs["src"] != "" {
		t, err := load(ctx, b.Attrs, true)
		if err != nil {
			return "", err
		}
		return renderTable(ctx, b, t)
	}
	sep := ','
	if strings.Contains(b.Body, "\t") { // pasted cells are tab-separated
		sep = '\t'
	}
	rows, err := parseDelimited(b.Body, sep)
	if err != nil {
		return "", err
	}
	t, err := data.New(rows, false, false)
	if err != nil {
		return "", err
	}
	return renderTable(ctx, b, t)
}
