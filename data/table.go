package data

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/shopspring/decimal"
)

// MaxCells caps rows x columns, counting the empty cells that pad short rows,
// so a small file cannot expand into gigabytes.
const MaxCells = 1_000_000

// Table is a header and rows as wide as it. Its rows may be shared by every
// reader of the same file: methods return new tables and never change them.
type Table struct {
	Header       []string
	Rows         [][]string
	CommaDecimal bool  // 2,5 is two and a half
	Ragged       error // the first row with too few or too many cells, if any
}

// New makes a table of raw rows, the first one the header: cells trimmed, short
// rows filled, empty rows and columns left out. semicolon says that the cells
// were split at ";". Numbers in a workbook always have a decimal point.
func New(raw [][]string, workbook, semicolon bool) (Table, error) {
	var t Table
	var used []bool
	rows := make([][]string, 0, len(raw))
	for i, r := range raw {
		if !workbook && t.Ragged == nil && len(r) != len(raw[0]) {
			t.Ragged = fmt.Errorf("csv row %d has %d cells, expected %d", i+1, len(r), len(raw[0]))
		}
		full := false
		for c := range r {
			if c == len(used) {
				used = append(used, false)
			}
			if strings.TrimSpace(r[c]) != "" {
				used[c], full = true, true
			}
		}
		if full {
			rows = append(rows, r)
		}
	}
	if len(rows)*len(used) > MaxCells {
		return t, fmt.Errorf("table too large: %d rows x %d columns (limit %d cells)", len(rows), len(used), MaxCells)
	}
	var keep []int
	for c, u := range used {
		if u {
			keep = append(keep, c)
		}
	}
	if rows = pick(rows, keep); len(rows) == 0 {
		return t, nil
	}
	t.Header, t.Rows = rows[0], rows[1:]
	t.CommaDecimal = !workbook && decimalComma(t.Rows, semicolon)
	return t, nil
}

func pick(rows [][]string, columns []int) [][]string {
	out := make([][]string, len(rows))
	for i, r := range rows {
		out[i] = make([]string, len(columns))
		for j, c := range columns {
			if c < len(r) {
				out[i][j] = strings.TrimSpace(r[c])
			}
		}
	}
	return out
}

func (t Table) with(header []string, rows [][]string) Table {
	t.Header, t.Rows = header, rows
	return t
}

// Index finds a column by its name.
func (t Table) Index(name string) (int, error) {
	name = strings.TrimSpace(name)
	if c := slices.Index(t.Header, name); c >= 0 {
		if slices.Contains(t.Header[c+1:], name) {
			return 0, fmt.Errorf("two columns are named %q: rename one in the file", name)
		}
		return c, nil
	}
	return 0, fmt.Errorf("no column %q (columns: %s)", name, strings.Join(t.Header, ", "))
}

// Pick keeps the columns in names ("Month, Revenue"), in that order; "" keeps all.
func (t Table) Pick(names string) (Table, error) {
	if names == "" {
		return t, nil
	}
	var columns []int
	for name := range strings.SplitSeq(names, ",") {
		c, err := t.Index(name)
		if err != nil {
			return t, err
		}
		columns = append(columns, c)
	}
	return t.with(pick([][]string{t.Header}, columns)[0], pick(t.Rows, columns)), nil
}

// DropText leaves out the columns of words after the first, such as a region:
// no cell has a digit. If all are, they stay, so that reading them is an error.
func (t Table) DropText() Table {
	keep := []int{0}
	for c := 1; c < len(t.Header); c++ {
		text, digits := false, false
		for _, r := range t.Rows {
			text = text || !IsBlank(r[c])
			digits = digits || strings.ContainsAny(r[c], "0123456789")
		}
		if digits || !text {
			keep = append(keep, c)
		}
	}
	if len(keep) == 1 {
		return t
	}
	return t.with(pick([][]string{t.Header}, keep)[0], pick(t.Rows, keep))
}

// Cell reads a cell as a number; errors name its row and column.
func (t Table) Cell(row []string, c int) (float64, error) {
	x, err := t.Num(row[c])
	if err != nil {
		return 0, fmt.Errorf("row %q, column %q: %w", row[0], t.Header[c], err)
	}
	return x, nil
}

// values returns the values of a column that are not blank.
func (t Table) values(c int) ([]decimal.Decimal, error) {
	out := make([]decimal.Decimal, 0, len(t.Rows))
	for _, r := range t.Rows {
		x, err := t.Exact(r[c])
		if err != nil {
			return nil, fmt.Errorf("row %q, column %q: %w", r[0], t.Header[c], err)
		}
		if x.Valid {
			out = append(out, x.Decimal)
		}
	}
	return out, nil
}

// IsNumeric reports whether a column has numbers, and nothing else but blanks.
func (t Table) IsNumeric(c int) bool {
	found := false
	for _, r := range t.Rows {
		if IsBlank(r[c]) {
			continue
		}
		if _, err := t.Num(r[c]); err != nil {
			return false
		}
		found = true
	}
	return found
}

// Aggregates are the names Aggregate knows.
const Aggregates = "sum, count, average, median, min, max"

// Aggregate turns the values of a chart into one. Without values the sum and
// the count are 0, the others Blank.
func Aggregate(how string, v []float64) (float64, error) {
	values := make([]decimal.Decimal, len(v))
	for i, x := range v {
		values[i] = FromFloat(x).Decimal
	}
	x, err := aggregate(how, values)
	return Float(x), err
}

func aggregate(how string, v []decimal.Decimal) (Exact, error) {
	how = strings.ToLower(strings.TrimSpace(how))
	switch how {
	case "sum", "average", "avg", "median", "min", "max", "count":
	default:
		return Exact{}, fmt.Errorf("unknown %q (use %s)", how, Aggregates)
	}
	count := decimal.NewFromInt(int64(len(v)))
	switch {
	case how == "count":
		return exact(count), nil
	case len(v) == 0 && how != "sum":
		return Exact{}, nil
	case how == "min":
		return exact(slices.MinFunc(v, decimal.Decimal.Cmp)), nil
	case how == "max":
		return exact(slices.MaxFunc(v, decimal.Decimal.Cmp)), nil
	case how == "median":
		s := slices.SortedFunc(slices.Values(v), decimal.Decimal.Cmp)
		if n := len(s); n%2 == 0 {
			return calc('/', exact(s[n/2-1].Add(s[n/2])), exact(decimal.NewFromInt(2))), nil
		}
		return exact(s[len(s)/2]), nil
	}
	sum := decimal.Zero
	for _, x := range v {
		sum = sum.Add(x)
	}
	if how == "sum" {
		return limit(sum), nil
	}
	return calc('/', exact(sum), exact(count)), nil
}

// Group makes one row of all rows with the same first cell, in the order they
// first appear, and the other cells into one with how (sum, count...).
func (t Table) Group(how string) (Table, error) {
	if how == "" {
		return t, nil
	}
	if _, err := aggregate(how, nil); err != nil {
		return t, err
	}
	var order []string
	groups := map[string][][]string{}
	for _, r := range t.Rows {
		if _, ok := groups[r[0]]; !ok {
			order = append(order, r[0])
		}
		groups[r[0]] = append(groups[r[0]], r)
	}
	out := make([][]string, 0, len(order))
	for _, name := range order {
		row := []string{name}
		for c := 1; c < len(t.Header); c++ {
			x, err := t.with(t.Header, groups[name]).Total(how, c)
			if err != nil {
				return t, err
			}
			row = append(row, Text(x))
		}
		out = append(out, row)
	}
	g := t.with(t.Header, out)
	g.CommaDecimal = false // Text writes a point
	return g, nil
}

// Total turns a column into one value with sum, average... count also counts text.
func (t Table) Total(how string, c int) (Exact, error) {
	if strings.EqualFold(strings.TrimSpace(how), "count") {
		n := 0
		for _, r := range t.Rows {
			if !IsBlank(r[c]) {
				n++
			}
		}
		return exact(decimal.NewFromInt(int64(n))), nil
	}
	v, err := t.values(c)
	if err != nil {
		return Exact{}, err
	}
	return aggregate(how, v)
}

// Cond is a test of a row: "Stage = Won and Value > 1000 or Stage = Open".
// One of the "or" parts must hold, with all its "and" parts.
type Cond [][]test

type test struct {
	column    int
	op, value string
	num       Exact // value as a number, if it is one
}

var (
	orRe  = regexp.MustCompile(`(?i)\s+or\s+`)
	andRe = regexp.MustCompile(`(?i)\s+and\s+`)
	// quotedRe is a value in quotes; an apostrophe inside a value is not one.
	quotedRe = regexp.MustCompile(`([=<>]\s*)(?:"([^"]*)"|'([^']*)')(\s|$)`)
	testRe   = regexp.MustCompile(`^(.+?)\s*(!=|>=|<=|=|<|>)\s*(.*)$`)
	dateRe   = regexp.MustCompile(`^\d{4}-\d{2}(-\d{2}( \d{2}:\d{2}(:\d{2})?)?)?$`)
)

// Cond reads a condition on the table's columns.
func (t Table) Cond(s string) (Cond, error) {
	var out Cond
	// A NUL stands for each space inside quotes, so "Study or work" is not split.
	s = quotedRe.ReplaceAllStringFunc(s, func(q string) string {
		m := quotedRe.FindStringSubmatch(q)
		return m[1] + strings.ReplaceAll(m[2]+m[3], " ", "\x00") + m[4]
	})
	for _, alt := range orRe.Split(strings.TrimSpace(s), -1) {
		all, err := t.all(alt)
		if err != nil {
			return nil, err
		}
		out = append(out, all)
	}
	return out, nil
}

// all reads tests joined with "and".
func (t Table) all(s string) ([]test, error) {
	var out []test
	for _, part := range andRe.Split(strings.TrimSpace(s), -1) {
		part = strings.ReplaceAll(part, "\x00", " ")
		m := testRe.FindStringSubmatch(part)
		if m == nil {
			return nil, fmt.Errorf("condition %q: write it like `Stage = Won` or `Value > 1000 and Region != EU`, and put quotes around a value that contains \"and\" or \"or\"", part)
		}
		if strings.ContainsAny(m[3][:min(1, len(m[3]))], "=<>!") {
			return nil, fmt.Errorf("condition %q: use =, !=, <, <=, > or >=", part)
		}
		c, err := t.Index(m[1])
		if err != nil {
			return nil, err
		}
		x := test{column: c, op: m[2], value: m[3]}
		if n, err := (Table{}).Exact(m[3]); err == nil {
			x.num = n
		}
		if !x.num.Valid && !dateRe.MatchString(x.value) && x.op != "=" && x.op != "!=" {
			return nil, fmt.Errorf("condition %q: %s compares numbers and dates like 2026-12-31, not %q", part, x.op, x.value)
		}
		out = append(out, x)
	}
	return out, nil
}

// Column is the column that the condition tests first.
func (c Cond) Column() int { return c[0][0].column }

// Match reports whether a row of the table passes.
func (t Table) Match(c Cond, row []string) (bool, error) {
	for _, all := range c {
		ok, err := t.matchAll(all, row)
		if err != nil || ok {
			return ok, err
		}
	}
	return false, nil
}

func (t Table) matchAll(tests []test, row []string) (bool, error) {
	for _, x := range tests {
		ok, err := t.test(x, row)
		if err != nil || !ok {
			return false, err
		}
	}
	return true, nil
}

func (t Table) test(x test, row []string) (bool, error) {
	cell := row[x.column]
	order := strings.Compare(cell, x.value) // for dates
	n, err := t.Exact(cell)
	switch {
	case x.num.Valid && err == nil && n.Valid:
		order = n.Decimal.Cmp(x.num.Decimal)
	case x.op == "=" || x.op == "!=":
		same := strings.EqualFold(cell, x.value) || x.value == "" && IsBlank(cell)
		return same == (x.op == "="), nil
	case IsBlank(cell):
		return false, nil // no value is neither more nor less
	case x.num.Valid || !dateRe.MatchString(cell):
		return false, fmt.Errorf("row %q, column %q: %q cannot be compared with %s %s", row[0], t.Header[x.column], cell, x.op, x.value)
	}
	switch x.op {
	case "=":
		return order == 0, nil
	case "!=":
		return order != 0, nil
	case "<":
		return order < 0, nil
	case "<=":
		return order <= 0, nil
	case ">":
		return order > 0, nil
	}
	return order >= 0, nil
}

// Where keeps the rows that pass a condition; "" keeps all.
func (t Table) Where(s string) (Table, error) {
	if strings.TrimSpace(s) == "" {
		return t, nil
	}
	c, err := t.Cond(s)
	if err != nil {
		return t, err
	}
	var rows [][]string
	for _, r := range t.Rows {
		ok, err := t.Match(c, r)
		if err != nil {
			return t, err
		}
		if ok {
			rows = append(rows, r)
		}
	}
	return t.with(t.Header, rows), nil
}
