package fences

import (
	"encoding/csv"
	"fmt"
	"slices"
	"strings"

	"github.com/ornadoc/ornadoc/core"
	"github.com/ornadoc/ornadoc/data"
)

// ```csv title:"Sales" delimiter:";"
// Name,Revenue
// Alice,1200
// ```
// or read the rows from a file: ```csv src:sales.csv```
func init() {
	core.RegisterFence("csv", core.Directive{Render: renderCSV, Options: append(slices.Clone(tableOptions), "delimiter", "sheet"),
		CSS: tableCSS, JS: tableJS})
}

func renderCSV(ctx *core.Context, b *core.Block) (string, error) {
	t, err := csvData(ctx, b.Body, b.Attrs)
	if err != nil {
		return "", err
	}
	return renderTable(ctx, b, t)
}

// csvData reads the rows of a csv fence, typed in it or from its file.
func csvData(s Source, body string, attrs map[string]string) (data.Table, error) {
	if attrs["src"] != "" {
		if strings.TrimSpace(body) != "" {
			return data.Table{}, fmt.Errorf("use either src: or rows in the block, not both")
		}
		return Load(s, attrs)
	}
	rows, err := ParseCSV(body, attrs["delimiter"])
	if err != nil {
		return data.Table{}, err
	}
	return data.New(rows, false, attrs["delimiter"] == ";")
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
	body = strings.TrimPrefix(body, "\ufeff")
	if sep == '\t' {
		body = strings.Trim(body, "\r\n") // a tab at either end is an empty cell
	} else {
		body = strings.TrimSpace(body)
	}
	r := csv.NewReader(strings.NewReader(body))
	r.Comma = sep
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	r.TrimLeadingSpace = sep != '\t' // it would skip empty cells too
	rows, err := r.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("data: %w", err)
	}
	return rows, nil
}
