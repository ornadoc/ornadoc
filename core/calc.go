package core

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/ornadoc/ornadoc/data"
)

// Calculated is the result of a formula in calc:. {{ .name }} prints Text, and
// templates compare Value: {{ if ge .won .goal }}.
type Calculated struct {
	Value float64 // NaN if there is none, or it is text
	Text  string
}

func (c Calculated) String() string { return c.Text }

// noNumber is the Text of a formula without a result, such as a division by zero.
const noNumber = "n/a"

// calculator works out the calc: formulas. The fences package sets it.
var calculator func(c *Context, formulas map[string]string) (map[string]Calculated, error)

// RegisterCalc sets what works out the formulas under calc: in the front
// matter, by name. Context reads files and front matter, but cannot render yet.
func RegisterCalc(fn func(c *Context, formulas map[string]string) (map[string]Calculated, error)) {
	calculator = fn
}

// dataKeys are the keys of a file under data:, when it needs more than its name.
var dataKeys = map[string]string{"src": "the file", "sheet": "sheet of an .xlsx file", "delimiter": "separator of a CSV file"}

var calcNameRe = regexp.MustCompile(`^[a-z][\w-]*$`)

// checkCalcKey checks a key under data: or calc:.
func checkCalcKey(group, key string) error {
	name, sub, nested := strings.Cut(key, ".")
	if !calcNameRe.MatchString(name) {
		return fmt.Errorf("front matter %s: %q is not a name (use letters, digits, - and _)", group, name)
	}
	if nested && (group == "calc" || dataKeys[sub] == "") {
		return fmt.Errorf("front matter %s %s: unknown key %s (%s)", group, name, sub, keyList(dataKeys))
	}
	return nil
}

// calculate replaces the formulas in meta by their results: vars.name is the
// text of {{name}}, calc.name the number. The files it read go in w.
func calculate(meta map[string]string, o Options, w *work) (map[string]string, error) {
	formulas := map[string]string{}
	for k, v := range meta {
		name, ok := strings.CutPrefix(k, "calc.")
		if !ok {
			continue
		}
		if _, taken := meta["vars."+name]; taken || name == "title" {
			return nil, fmt.Errorf("front matter calc %s: there is already a variable with this name", name)
		}
		formulas[name] = v
	}
	if len(formulas) == 0 {
		return meta, nil
	}
	if calculator == nil {
		return nil, errors.New("front matter calc: not available")
	}
	if o.Root == "" {
		o.Root = o.Dir
	}
	c := &Context{opts: o, meta: meta, work: w}
	results, err := calculator(c, formulas)
	if err != nil {
		return nil, fmt.Errorf("front matter %w", err)
	}
	w.deps = c.deps
	out := maps.Clone(meta)
	for name, r := range results {
		out["vars."+name], out["calc."+name] = r.Text, strconv.FormatFloat(r.Value, 'g', -1, 64)
	}
	return out, nil
}

// calculated returns the result of a formula from the front matter.
func calculated(meta map[string]string, name string) (Calculated, bool) {
	raw, ok := meta["calc."+name]
	if !ok {
		return Calculated{}, false
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		v = math.NaN()
	}
	return Calculated{Value: v, Text: meta["vars."+name]}, true
}

// Numbers is Vars for options that hold numbers, such as the lines of a chart:
// a formula's result goes in as 1234567, not as $1.2M.
func (c *Context) Numbers(s string) string { return Numbers(s, c.meta) }

// Numbers is Context.Numbers with the front matter that Prepare returned.
func Numbers(s string, front map[string]string) string {
	if !strings.Contains(s, "{{") {
		return s
	}
	meta := maps.Clone(front)
	for k := range front {
		if name, ok := strings.CutPrefix(k, "calc."); ok {
			if r, ok := calculated(front, name); ok && !math.IsNaN(r.Value) {
				meta["vars."+name] = strconv.FormatFloat(r.Value, 'f', -1, 64)
			}
		}
	}
	return ExpandVars(s, meta)
}

// number reads what templates compare: a formula's result, a variable or a number.
func number(v any) (float64, error) {
	switch x := v.(type) {
	case Calculated:
		return x.Value, nil
	case int:
		return float64(x), nil
	case float64:
		return x, nil
	case string:
		if n, err := (data.Table{}).Num(x); err == nil && !math.IsNaN(n) { // also $1,200
			return n, nil
		}
	}
	return 0, fmt.Errorf("%v is not a number", v)
}

// order makes gt, ge, lt and le: numbers only, and nothing is more or less than n/a.
func order(ok func(a, b float64) bool) func(a, b any) (bool, error) {
	return func(a, b any) (bool, error) {
		x, err := number(a)
		if err != nil {
			return false, err
		}
		y, err := number(b)
		if err != nil {
			return false, err
		}
		return ok(x, y), nil
	}
}
