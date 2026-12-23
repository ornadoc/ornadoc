package fences

import (
	"encoding/csv"
	"fmt"
	"strings"

	"github.com/ornadoc/ornadoc/core"
)

// ```csv title:"Sales" delimiter:";"
// Name,Revenue
// Alice,1200
// ```
// or read the rows from a file: ```csv src:sales.csv```
func init() {
	core.RegisterFence("csv", core.Directive{Render: renderCSV, Options: append(tableOptions, "delimiter", "src"),
		CSS: tableCSS, JS: tableJS})
}

func renderCSV(ctx *core.Context, b *core.Block) (string, error) {
	body := b.Body
	if src := b.Attrs["src"]; src != "" {
		if strings.TrimSpace(body) != "" {
			return "", fmt.Errorf("use either src: or rows in the block, not both")
		}
		data, err := ctx.ReadFile(src)
		if err != nil {
			return "", err
		}
		body = string(data)
	}
	rows, err := ParseCSV(body, b.Attrs["delimiter"])
	if err != nil {
		return "", err
	}
	return renderTable(ctx, b, rows)
}

// ParseCSV parses the rows of a csv fence; delimiter is its option of that name.
func ParseCSV(body, delimiter string) ([][]string, error) {
	switch delimiter {
	case "", ",":
		return parseDelimited(body, ',')
	case "tab", `\t`:
		return parseDelimited(body, '\t')
	}
	sep := []rune(delimiter)
	if len(sep) != 1 {
		return nil, fmt.Errorf("delimiter must be one character or tab, got %q", delimiter)
	}
	return parseDelimited(body, sep[0])
}

// parseDelimited parses CSV/TSV text; ragged rows and stray quotes are allowed.
func parseDelimited(body string, sep rune) ([][]string, error) {
	r := csv.NewReader(strings.NewReader(strings.TrimSpace(strings.TrimPrefix(body, "\ufeff"))))
	r.Comma = sep
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	r.TrimLeadingSpace = true
	rows, err := r.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("data: %w", err)
	}
	return rows, nil
}
