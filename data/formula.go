package data

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Value is the result of a formula: a number, or the text of a cell.
type Value struct {
	Num    float64
	Text   string
	IsText bool
}

// Env is what a formula can name.
type Env struct {
	Table func(name string) (Table, error)
	Value func(name string) (Value, error)
}

const (
	maxFormulaDepth = 50 // parentheses in parentheses
	// Functions lists what a formula can call, for error messages.
	Functions = Aggregates + ", first, last, previous, change"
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
// Dividing by zero, or by a value that is not there, gives Blank ("n/a").
func Eval(src string, env Env) (Value, error) {
	p := &formula{rest: strings.TrimSpace(src), env: env}
	v, err := p.sum()
	if err != nil {
		return Value{}, err
	}
	if p.rest != "" {
		return Value{}, fmt.Errorf("cannot read %q", p.rest)
	}
	if !v.IsText {
		v.Num = Clean(v.Num)
		if math.IsInf(v.Num, 0) {
			v.Num = Blank
		}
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
		switch op {
		case '+':
			v.Num += w.Num
		case '-':
			v.Num -= w.Num
		case '*':
			v.Num *= w.Num
		case '/':
			if w.Num == 0 {
				w.Num = Blank
			}
			v.Num /= w.Num
		}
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
		v.Num = -v.Num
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
		x, err := strconv.ParseFloat(n, 64)
		return Value{Num: x}, err
	}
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
		return Value{Num: float64(len(t.Rows))}, nil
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
		if before.Num == 0 {
			return Value{Num: Blank}, nil
		}
		return Value{Num: (last.Num - before.Num) / math.Abs(before.Num) * 100}, nil
	}
	x, err := t.aggregate(fn, c)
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
		return Value{Num: Blank}, nil
	}
	x, err := t.Num(cells[i])
	if err != nil {
		return Value{Text: cells[i], IsText: true}, nil
	}
	return Value{Num: x}, nil
}
