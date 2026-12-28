// Package data reads the numbers of a report: tables from files, filters,
// groups and formulas over them, and how their values are written.
package data

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/shopspring/decimal"
)

// Format is how values are written, from format:"$0,0". The zero
// value writes plain numbers.
type Format struct {
	prefix, suffix string
	decimals       int
	comma          bool // 1,234,567
	short          bool // 1.2M
	plus           bool // +5
	set            bool
}

// Percent is the format 0%.
var Percent = Format{suffix: "%", set: true}

// formatRe: "+" to sign all numbers, text, 0, then maybe ",0" for thousands, ".00" for decimals and "a" for k, M, B and T, text.
var formatRe = regexp.MustCompile(`^(\+?)([^0-9#+]{0,20})0(,0)?(?:\.(0{1,6}))?(a\b)?([^0-9#]{0,20})$`)

func ParseFormat(pattern string) (Format, error) {
	if pattern == "" {
		return Format{}, nil
	}
	m := formatRe.FindStringSubmatch(pattern)
	if m == nil {
		return Format{}, fmt.Errorf("format: %q (write it like $0,0 for $1,200, $0.0a for $1.2M or 0.0%% for 4.5%%)", pattern)
	}
	return Format{plus: m[1] != "", prefix: m[2], comma: m[3] != "", decimals: len(m[4]), short: m[5] != "", suffix: m[6], set: true}, nil
}

// Round writes a computed value with the decimals of the format.
func (f Format) Round(v float64) string { return f.Exact(FromFloat(v)) }

// Exact is Round for an exact number.
func (f Format) Exact(x Exact) string {
	if !x.Valid {
		return "n/a"
	}
	d := clean(x.Decimal) // 2.4999999 of a division is 2.5, and rounds up
	if !f.set {
		return d.Round(2).String()
	}
	s, _ := f.write(d, f.decimals)
	return s
}

// Tick writes v in the format, with more decimals where rounding would show
// another number: an axis with 1M, 1.5M, 2M must not read 1M, 2M, 2M.
func (f Format) Tick(v float64) string {
	x := FromFloat(v)
	if !f.set || !x.Valid {
		return Num(v)
	}
	for d := f.decimals; ; d++ {
		if s, shown := f.write(x.Decimal, d); d >= 9 || math.Abs(shown-math.Abs(v)) <= math.Abs(v)*1e-9 {
			return s
		}
	}
}

// Marker writes the value of a line the author set, such as a target.
func (f Format) Marker(v float64) string {
	if !f.set {
		return f.Round(v)
	}
	return f.Tick(v)
}

// Full writes v exactly, never as 1.2M, for tooltips.
func (f Format) Full(v float64) string {
	if f.short {
		f.short, f.comma, f.decimals = false, true, 0
	}
	return f.Tick(v)
}

// write returns v with d decimals, halves away from zero as in Excel, and the size of the number that this shows.
func (f Format) write(v decimal.Decimal, d int) (text string, shown float64) {
	size, unit, scale := v.Abs(), "", 0
	n := size.Round(int32(d))
	if f.short {
		for _, u := range []string{"k", "M", "B", "T"} {
			if n.LessThan(decimal.NewFromInt(1000)) { // checked after rounding: 999,950 is 1.0M, not 1000.0k
				break
			}
			unit, scale = u, scale+3
			n = size.Shift(int32(-scale)).Round(int32(d))
		}
	}
	s := n.StringFixed(int32(d))
	if f.comma {
		s = groupThousands(s)
	}
	sign := ""
	if !n.IsZero() && v.IsNegative() {
		sign = "-"
	} else if !n.IsZero() && f.plus {
		sign = "+"
	}
	return sign + f.prefix + s + unit + f.suffix, n.Shift(int32(scale)).InexactFloat64()
}

// Signed is the format with a sign on every number, for changes.
func (f Format) Signed() Format {
	if !f.set {
		f = Format{set: true}
	}
	f.plus = true
	return f
}

// Num writes a number in full, without exponent.
func Num(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// groupThousands puts commas in the digits before the decimal point.
func groupThousands(s string) string {
	whole, rest, _ := strings.Cut(s, ".")
	if len(whole) < len(s) {
		rest = "." + rest
	}
	for i := len(whole) - 3; i > 0; i -= 3 {
		whole = whole[:i] + "," + whole[i:]
	}
	return whole + rest
}
