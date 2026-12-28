package fences

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/ornadoc/ornadoc/core"
	"github.com/ornadoc/ornadoc/data"
)

// calc: in the front matter works out numbers from the files in data::
//
//	data:
//	  deals: deals.csv
//	calc:
//	  won: sum(deals.Value where Stage = Won) | $0,0
//	  share: won / goal * 100 | 0%
//
// Each one is then a variable: {{won}}.
func init() { core.RegisterCalc(calculate) }

const (
	maxCalcCells = 20_000_000 // cells that the formulas of a page may read
	maxCalcDepth = 50         // formulas that need formulas
)

func calculate(c *core.Context, formulas map[string]string) (map[string]core.Calculated, error) {
	r := &calculator{c: c, formulas: formulas, done: map[string]data.Value{}, out: map[string]core.Calculated{}, tables: map[string]data.Table{}}
	for _, name := range slices.Sorted(maps.Keys(formulas)) { // the same error first on every run
		if _, err := r.value(name); err != nil {
			return nil, err
		}
	}
	return r.out, nil
}

type calculator struct {
	c        *core.Context
	formulas map[string]string
	done     map[string]data.Value      // exact, for other formulas
	out      map[string]core.Calculated // what the page gets
	tables   map[string]data.Table
	open     []string // formulas being worked out, to stop cycles
	cells    int
}

// value returns a formula's result, worked out once, or a number from vars:.
func (r *calculator) value(name string) (data.Value, error) {
	name = strings.ToLower(name)
	if v, ok := r.done[name]; ok {
		return v, nil
	}
	src, ok := r.formulas[name]
	if !ok {
		s := r.c.Meta("vars." + name)
		if s == "" {
			return data.Value{}, fmt.Errorf("unknown name %q (put spaces around a minus sign)", name)
		}
		x, err := data.Table{}.Exact(s) // also $1,200, as in a file
		if err != nil {
			return data.Value{Text: s, IsText: true}, nil
		}
		return data.Value{Num: x}, nil
	}
	if slices.Contains(r.open, name) {
		return data.Value{}, fmt.Errorf("calc %s needs itself: %s -> %s", name, strings.Join(r.open, " -> "), name)
	}
	if len(r.open) >= maxCalcDepth {
		return data.Value{}, fmt.Errorf("more than %d formulas that need each other", maxCalcDepth)
	}
	r.open = append(r.open, name)
	defer func() { r.open = r.open[:len(r.open)-1] }()

	src, pattern := splitFormat(src)
	format, err := data.ParseFormat(pattern)
	if err != nil {
		return data.Value{}, fmt.Errorf("calc %s: %w", name, err)
	}
	v, err := data.Eval(r.c.Vars(src), data.Env{Table: r.table, Value: r.value})
	if err != nil {
		if strings.HasPrefix(err.Error(), "calc ") {
			return v, err // it names the formula that is wrong
		}
		return v, fmt.Errorf("calc %s: %w", name, err)
	}
	out := core.Calculated{Value: data.Float(v.Num), Text: v.Text}
	switch {
	case v.Rounded && v.Num.Valid && pattern == "":
		out.Text = data.Text(v.Num)
	case !v.IsText:
		out.Text = format.Exact(v.Num)
	}
	r.done[name], r.out[name] = v, out
	return v, nil
}

// splitFormat takes the format off the end of `won / goal | 0%`.
func splitFormat(s string) (formula, pattern string) {
	i := strings.LastIndex(s, "|")
	if i < 0 {
		return s, ""
	}
	return s[:i], strings.TrimSpace(s[i+1:])
}

// table returns a file of data:, read once for the page, and counts its cells every time.
func (r *calculator) table(name string) (data.Table, error) {
	name = strings.ToLower(name)
	t, ok := r.tables[name]
	if !ok {
		if r.c.Meta("data."+name) == "" && r.c.Meta("data."+name+".src") == "" {
			return t, fmt.Errorf("no data %q: name its file under data:", name)
		}
		var err error
		if t, err = Load(r.c, map[string]string{"src": name}); err != nil {
			return t, err
		}
		if t.Ragged != nil {
			return t, t.Ragged
		}
		if len(t.Header) == 0 {
			return t, fmt.Errorf("data %q is empty", name)
		}
		r.tables[name] = t
	}
	if r.cells += len(t.Rows) * len(t.Header); r.cells > maxCalcCells {
		return t, fmt.Errorf("the formulas of this page read more than %d cells", maxCalcCells)
	}
	return t, nil
}
