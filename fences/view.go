package fences

import (
	"fmt"
	"html"
	"strings"

	"github.com/ornadoc/ornadoc/core"
	"github.com/ornadoc/ornadoc/data"
)

// view is a table as it shows: the chosen rows and columns, formatted, with
// totals. The web page and the PowerPoint table are both made from it.
type view struct {
	header   []string
	numeric  []bool // columns of numbers, at the right
	rows     []viewRow
	total    []viewCell // nil without total:
	subtotal bool       // some rows are subtotals: the order means something
}

type viewRow struct {
	cells    []viewCell
	subtotal bool
}

type viewCell struct {
	text  string
	value string // the number behind a formatted text, for sorting
	color string
}

// newView applies the table options, in this order: where, columns, group,
// then subtotal, total, format and highlight on what is left.
func newView(t data.Table, attrs map[string]string) (*view, error) {
	t, err := Query(t, attrs, false)
	if err != nil {
		return nil, err
	}
	v := &view{header: t.Header, numeric: make([]bool, len(t.Header))}
	for c := range t.Header {
		v.numeric[c] = t.IsNumeric(c)
	}
	formats, err := columnFormats(t, attrs["format"], v.numeric)
	if err != nil {
		return nil, fmt.Errorf("format: %w", err)
	}
	rules, err := highlights(t, attrs["highlight"])
	if err != nil {
		return nil, fmt.Errorf("highlight: %w", err)
	}
	totals, err := columnTotals(t, attrs["total"])
	if err != nil {
		return nil, fmt.Errorf("total: %w", err)
	}
	show := func(rows [][]string) error {
		for _, r := range rows {
			cells := make([]viewCell, len(r))
			for c, text := range r {
				if cells[c], err = formatCell(t, r, c, text, formats); err != nil {
					return err
				}
			}
			for _, rule := range rules {
				ok, err := t.Match(rule.when, r)
				if err != nil {
					return fmt.Errorf("highlight: %w", err)
				}
				if ok {
					cells[rule.when.Column()].color = rule.color
				}
			}
			v.rows = append(v.rows, viewRow{cells: cells})
		}
		return nil
	}
	sums := func(rows [][]string, label string) ([]viewCell, error) {
		part := t
		part.Rows = rows
		cells := make([]viewCell, len(t.Header))
		if totals[0] == "" {
			cells[0].text = label
		}
		for c, how := range totals {
			if how == "" {
				continue
			}
			x, err := part.Total(how, c)
			if err != nil {
				return nil, fmt.Errorf("total: %w", err)
			}
			f := formats[c]
			cells[c].text = f.Exact(x)
			if how == "count" {
				cells[c].text = data.Text(x)
			} else if attrs["format"] == "" && how != "average" && x.Valid {
				cells[c].text = data.Text(x) // a sum has the decimals of its cells
			}
		}
		return cells, nil
	}
	by := attrs["subtotal"]
	if by != "" && attrs["total"] == "" {
		return nil, fmt.Errorf("subtotal: say what to add up with total:, like total:%q", t.Header[len(t.Header)-1])
	}
	if by == "" {
		err = show(t.Rows)
	} else {
		v.subtotal = true
		err = eachGroup(t, by, func(name string, rows [][]string) error {
			if err := show(rows); err != nil {
				return err
			}
			cells, err := sums(rows, name+" total")
			v.rows = append(v.rows, viewRow{cells: cells, subtotal: true})
			return err
		})
	}
	if err != nil {
		return nil, err
	}
	if attrs["total"] != "" {
		v.total, err = sums(t.Rows, "Total")
	}
	return v, err
}

// Query applies the options that charts and tables share: where:, columns: and
// group:. Without columns:, those of words are left out where numbers are needed.
func Query(t data.Table, attrs map[string]string, chart bool) (data.Table, error) {
	t, err := t.Where(attrs["where"])
	if err != nil {
		return t, fmt.Errorf("where: %w", err)
	}
	if t, err = t.Pick(attrs["columns"]); err != nil {
		return t, fmt.Errorf("columns: %w", err)
	}
	if attrs["columns"] == "" && (chart || attrs["group"] != "") && len(t.Header) > 0 {
		t = t.DropText()
	}
	if t, err = t.Group(attrs["group"]); err != nil {
		return t, fmt.Errorf("group: %w", err)
	}
	return t, nil
}

// eachGroup calls f with the rows of every value of a column, in the order they first appear.
func eachGroup(t data.Table, column string, f func(name string, rows [][]string) error) error {
	c, err := t.Index(column)
	if err != nil {
		return fmt.Errorf("subtotal: %w", err)
	}
	var names []string
	groups := map[string][][]string{}
	for _, r := range t.Rows {
		if _, ok := groups[r[c]]; !ok {
			names = append(names, r[c])
		}
		groups[r[c]] = append(groups[r[c]], r)
	}
	for _, n := range names {
		if err := f(n, groups[n]); err != nil {
			return err
		}
	}
	return nil
}

func formatCell(t data.Table, row []string, c int, text string, formats map[int]data.Format) (viewCell, error) {
	f, ok := formats[c]
	if !ok || data.IsBlank(text) {
		return viewCell{text: text}, nil
	}
	x, err := t.Exact(text)
	if err != nil {
		return viewCell{}, fmt.Errorf("format: row %q, column %q: %w", row[0], t.Header[c], err)
	}
	return viewCell{text: f.Exact(x), value: data.Text(x)}, nil
}

// entries splits "Value: $0,0; Rate: 0%" into names and what they get. A
// semicolon, because formats and lists of columns have commas.
func entries(s string) [][2]string {
	var out [][2]string
	for e := range strings.SplitSeq(s, ";") {
		if e = strings.TrimSpace(e); e == "" {
			continue
		}
		name, v := e, ""
		if i := strings.LastIndex(e, ":"); i >= 0 {
			name, v = strings.TrimSpace(e[:i]), strings.TrimSpace(e[i+1:])
		}
		out = append(out, [2]string{name, v})
	}
	return out
}

// columnFormats reads format:"Value: $0,0; Rate: 0%". Without a name the
// format is for every column of numbers that has none.
func columnFormats(t data.Table, s string, numeric []bool) (map[int]data.Format, error) {
	out := map[int]data.Format{}
	var rest *data.Format
	for _, e := range entries(s) {
		name, pattern := e[0], e[1]
		if pattern == "" {
			name, pattern = "", e[0]
		}
		f, err := data.ParseFormat(pattern)
		if err != nil {
			return nil, err
		}
		if name == "" {
			rest = &f
			continue
		}
		c, err := t.Index(name)
		if err != nil {
			return nil, err
		}
		out[c] = f
	}
	if rest != nil {
		for c, num := range numeric {
			if _, ok := out[c]; num && !ok {
				out[c] = *rest
			}
		}
	}
	return out, nil
}

// columnTotals reads total:"Value; Rate: average": what each column adds up to, sum if not said.
func columnTotals(t data.Table, s string) ([]string, error) {
	out := make([]string, max(1, len(t.Header)))
	for _, e := range entries(s) {
		c, err := t.Index(e[0])
		if err != nil {
			return nil, err
		}
		out[c] = strings.ToLower(e[1])
		if e[1] == "" {
			out[c] = "sum"
		}
	}
	return out, nil
}

type highlight struct {
	when  data.Cond
	color string
}

// highlights reads highlight:"Growth < 0: red; Stage = Won: green".
func highlights(t data.Table, s string) ([]highlight, error) {
	var out []highlight
	for _, e := range entries(s) {
		when, err := t.Cond(e[0])
		if err != nil {
			return nil, err
		}
		color, err := core.CSSValue(e[1])
		if err != nil {
			return nil, err
		}
		if color == "" {
			return nil, fmt.Errorf("%q needs a color, like %q", e[0], e[0]+": red")
		}
		if shade, ok := shades[color]; ok {
			color = shade
		}
		out = append(out, highlight{when, color})
	}
	return out, nil
}

// shades replaces the color names people write by ones that can be read as
// text on light and dark pages.
var shades = map[string]string{"red": "light-dark(#b91c1c,#f87171)", "green": "light-dark(#15803d,#4ade80)", "orange": "light-dark(#b45309,#fbbf24)"}

// TextRows is a table fence as plain cells, header and total included, for
// exports. body has the rows if there is no src: file.
func TextRows(s Source, body string, attrs map[string]string) ([][]string, error) {
	t, err := csvData(s, body, attrs)
	if err != nil || len(t.Header) == 0 {
		return nil, err
	}
	v, err := newView(t, attrs)
	if err != nil {
		return nil, err
	}
	out := [][]string{v.header}
	for _, r := range v.rows {
		out = append(out, texts(r.cells))
	}
	if v.total != nil {
		out = append(out, texts(v.total))
	}
	return out, nil
}

func texts(cells []viewCell) []string {
	out := make([]string, len(cells))
	for i, c := range cells {
		out[i] = c.text
	}
	return out
}

// writeRow writes a table row; header cells are written by renderTable.
func (v *view) writeRow(out *strings.Builder, cells []viewCell, class string) {
	out.WriteString(`<tr` + class + `>`)
	for c, x := range cells {
		out.WriteString(`<td`)
		if v.numeric[c] {
			out.WriteString(` class="orna-num"`)
		}
		if x.value != "" {
			out.WriteString(` data-v="` + x.value + `"`)
		}
		if x.color != "" {
			out.WriteString(` style="color:` + html.EscapeString(x.color) + `;font-weight:600"`)
		}
		out.WriteString(`>` + html.EscapeString(x.text) + `</td>`)
	}
	out.WriteString(`</tr>`)
}
