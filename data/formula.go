package data

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/shopspring/decimal"
)

// Value is the result of a formula: a number, or the text of a cell.
type Value struct {
	Num     Exact // not Valid is "n/a"
	Text    string
	IsText  bool
	Rounded bool // by roundup or rounddown, so all its decimals were asked for
}

// Env is what a formula can name.
type Env struct {
	Table func(name string) (Table, error)
	Value func(name string) (Value, error)
}

const (
	maxFormulaDepth = 50 // parentheses in parentheses
	maxPlaces       = 10 // decimals of roundup and rounddown
	// Functions lists what a formula can call, for error messages.
	Functions = Aggregates + ", first, last, previous, change, roundup, rounddown"
)

var (
	numberRe = regexp.MustCompile(`^\d+(\.\d+)?`)
	nameRe   = regexp.MustCompile(`^[A-Za-z][\w-]*`)
	whereRe  = regexp.MustCompile(`(?i)\s+where\s+`)
)

// Eval works out a formula such as
//
//	sum(deals.Value where Stage = Won) / goal * 100
//
// Dividing by zero, or by a value that is not there, gives no value ("n/a").
func Eval(src string, env Env) (Value, error) {
	p := &formula{rest: strings.TrimSpace(src), env: env}
	v, err := p.sum()
	if err != nil {
		return Value{}, err
	}
	if p.rest != "" {
		return Value{}, fmt.Errorf("cannot read %q", p.rest)
	}
	return v, nil
}

type formula struct {
	rest  string
	depth int
	env   Env
}

// next takes one of the operators in ops, if it comes next.
func (p *formula) next(ops string) byte {
	if p.rest == "" || strings.IndexByte(ops, p.rest[0]) < 0 {
		return 0
	}
	op := p.rest[0]
	p.rest = strings.TrimSpace(p.rest[1:])
	return op
}

// chain reads terms joined by the operators in ops, from left to right.
func (p *formula) chain(ops string, term func() (Value, error)) (Value, error) {
	v, err := term()
	for err == nil {
		op := p.next(ops)
		if op == 0 {
			return v, nil
		}
		var w Value
		if w, err = term(); err != nil {
			break
		}
		if v.IsText || w.IsText {
			return v, fmt.Errorf("%q is text, not a number", v.Text+w.Text)
		}
		v = Value{Num: calc(op, v.Num, w.Num)}
	}
	return v, err
}

func (p *formula) sum() (Value, error)     { return p.chain("+-", p.product) }
func (p *formula) product() (Value, error) { return p.chain("*/", p.factor) }

func (p *formula) factor() (Value, error) {
	if p.depth++; p.depth > maxFormulaDepth {
		return Value{}, errors.New("too many parentheses")
	}
	defer func() { p.depth-- }()
	switch {
	case p.next("-") != 0:
		v, err := p.factor()
		if err == nil && v.IsText {
			err = fmt.Errorf("%q is text, not a number", v.Text)
		}
		v.Num.Decimal = v.Num.Decimal.Neg()
		return v, err
	case p.next("(") != 0:
		v, err := p.sum()
		if err == nil && p.next(")") == 0 {
			err = errors.New("a ( is not closed")
		}
		return v, err
	}
	if n := numberRe.FindString(p.rest); n != "" {
		p.rest = strings.TrimSpace(p.rest[len(n):])
		x, err := Table{}.Exact(n)
		return Value{Num: x}, err
	}
	return p.named()
}

// named reads a name from vars: or calc:, or a function.
func (p *formula) named() (Value, error) {
	name := nameRe.FindString(p.rest)
	if name == "" {
		if p.rest == "" {
			return Value{}, errors.New("something is missing at the end")
		}
		return Value{}, fmt.Errorf("cannot read %q", p.rest)
	}
	p.rest = strings.TrimSpace(p.rest[len(name):])
	if !strings.HasPrefix(p.rest, "(") {
		return p.env.Value(name)
	}
	switch strings.ToLower(name) {
	case "roundup":
		return p.round(name, decimal.Decimal.RoundUp)
	case "rounddown":
		return p.round(name, decimal.Decimal.RoundDown)
	}
	end := closing(p.rest)
	if end < 0 {
		return Value{}, errors.New("a ( is not closed")
	}
	args := p.rest[1:end]
	p.rest = strings.TrimSpace(p.rest[end+1:])
	v, err := p.call(strings.ToLower(name), args)
	if err != nil {
		err = fmt.Errorf("%s(%s): %w", name, args, err)
	}
	return v, err
}

// round reads `(formula, decimals)`. Without decimals it rounds to a whole number.
func (p *formula) round(name string, to func(decimal.Decimal, int32) decimal.Decimal) (Value, error) {
	p.next("(")
	v, err := p.sum()
	if err != nil {
		return v, err
	}
	places := Value{Num: exact(decimal.Zero)}
	if p.next(",") != 0 {
		if places, err = p.sum(); err != nil {
			return v, err
		}
	}
	n := places.Num.Decimal
	switch {
	case p.next(")") == 0:
		return v, fmt.Errorf("write it like %s(won / goal, 2)", name)
	case v.IsText:
		return v, fmt.Errorf("%s: %q is text, not a number", name, v.Text)
	case !places.Num.Valid || !n.IsInteger() || n.Abs().GreaterThan(decimal.NewFromInt(maxPlaces)):
		return v, fmt.Errorf("%s: the decimals after the comma must be a whole number from -%d to %d", name, maxPlaces, maxPlaces)
	case !v.Num.Valid:
		return v, nil
	}
	// Cleaned first: 2 / 3 * 3 must not round down to 1.
	return Value{Num: limit(to(clean(v.Num.Decimal), int32(n.IntPart()))), Rounded: true}, nil
}

// closing finds the ) of the ( that s starts with: names like "Revenue (k$)" have their own.
func closing(s string) int {
	depth := 0
	for i := range len(s) {
		switch s[i] {
		case '(':
			depth++
		case ')':
			if depth--; depth == 0 {
				return i
			}
		}
	}
	return -1
}

// call runs a function on `table.Column where Stage = Won`.
func (p *formula) call(fn, args string) (Value, error) {
	from, cond := strings.TrimSpace(args), ""
	if m := whereRe.FindStringIndex(from); m != nil {
		from, cond = from[:m[0]], from[m[1]:]
	}
	if !slices.Contains(strings.Split(Functions, ", "), fn) && fn != "avg" {
		return Value{}, fmt.Errorf("unknown function (use %s)", Functions)
	}
	name, column, hasColumn := strings.Cut(from, ".")
	t, err := p.env.Table(strings.TrimSpace(name))
	if err != nil {
		return Value{}, err
	}
	if t, err = t.Where(cond); err != nil {
		return Value{}, err
	}
	if !hasColumn {
		if fn != "count" {
			return Value{}, fmt.Errorf("name a column, like %s(%s.%s)", fn, name, t.Header[len(t.Header)-1])
		}
		return Value{Num: exact(decimal.NewFromInt(int64(len(t.Rows))))}, nil
	}
	c, err := t.Index(column)
	if err != nil {
		return Value{}, err
	}
	switch fn {
	case "first", "last", "previous":
		return t.at(fn, c)
	case "change":
		last, err := t.at("last", c)
		if err != nil {
			return last, err
		}
		before, err := t.at("previous", c)
		if err != nil {
			return before, err
		}
		if last.IsText || before.IsText {
			return Value{}, errors.New("the values are text, not numbers")
		}
		size := before.Num
		size.Decimal = size.Decimal.Abs()
		return Value{Num: calc('*', calc('/', calc('-', last.Num, before.Num), size), exact(decimal.NewFromInt(100)))}, nil
	}
	x, err := t.Total(fn, c)
	return Value{Num: x}, err
}

// at returns the first, the last or the one but last cell of a column that has a value.
func (t Table) at(which string, c int) (Value, error) {
	var cells []string
	for _, r := range t.Rows {
		if !IsBlank(r[c]) {
			cells = append(cells, r[c])
		}
	}
	i := 0
	switch which {
	case "last":
		i = len(cells) - 1
	case "previous":
		i = len(cells) - 2
	}
	if i < 0 || i >= len(cells) {
		return Value{}, nil
	}
	x, err := t.Exact(cells[i])
	if err != nil {
		return Value{Text: cells[i], IsText: true}, nil
	}
	return Value{Num: x}, nil
}
