package data

import (
	"math"
	"strings"

	"github.com/shopspring/decimal"
)

// Calculations use exact decimal numbers, as money needs: 0.1 + 0.2 is 0.3 and
// large totals keep their cents. Charts only draw, with float64.

// Exact is an exact number, or no value (n/a) if it is not Valid.
type Exact = decimal.NullDecimal

const (
	divideDigits = 30  // decimals of a division that does not end, such as 1 / 3
	maxDigits    = 310 // before the decimal point, as float64
)

func exact(d decimal.Decimal) Exact { return Exact{Decimal: d, Valid: true} }

// FromFloat returns the shortest decimal that is v: 0.1, not 0.1000000000000000055.
func FromFloat(v float64) Exact {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return Exact{}
	}
	return exact(decimal.NewFromFloat(v))
}

// Float returns a result for drawing and comparing: Blank if there is none.
func Float(x Exact) float64 {
	if !x.Valid {
		return Blank
	}
	return clean(x.Decimal).InexactFloat64()
}

// Text writes a result in full, "" if there is none.
func Text(x Exact) string {
	if !x.Valid {
		return ""
	}
	return clean(x.Decimal).String()
}

// Add adds two numbers without the noise of binary fractions.
func Add(a, b float64) float64 { return Float(calc('+', FromFloat(a), FromFloat(b))) }

// calc works out a op b. Without one of them, or divided by zero, there is no result.
func calc(op byte, a, b Exact) Exact {
	if !a.Valid || !b.Valid || op == '/' && b.Decimal.IsZero() {
		return Exact{}
	}
	switch op {
	case '-':
		b.Decimal = b.Decimal.Neg()
		return calc('+', a, b)
	case '+':
		d := a.Decimal.Add(b.Decimal)
		if whole(d) <= max(whole(a.Decimal), whole(b.Decimal))-divideDigits+2 {
			return exact(decimal.Zero) // the rounding of a division: 2 / 3 * 3 - 2
		}
		return limit(d)
	case '*':
		return limit(a.Decimal.Mul(b.Decimal))
	}
	// More decimals when the result is small, so that it keeps its digits.
	places := max(divideDigits, divideDigits+whole(b.Decimal)-whole(a.Decimal))
	return limit(a.Decimal.DivRound(b.Decimal, int32(places)))
}

// whole is how many digits d has before the point; 0.001 has -2.
func whole(d decimal.Decimal) int { return d.NumDigits() + int(d.Exponent()) }

// limit keeps a number from growing with every multiplication, until a page
// with a few formulas needs all memory. Too large is no result.
func limit(d decimal.Decimal) Exact {
	n := whole(d)
	switch {
	case d.IsZero() || n < -maxDigits:
		return exact(decimal.Zero)
	case n > maxDigits:
		return Exact{}
	}
	return exact(roundTo(d, max(divideDigits, divideDigits-n)))
}

// clean drops what is left of a division: 1 / 3 * 3 is 1.
func clean(d decimal.Decimal) decimal.Decimal { return roundTo(d, max(10, 12-whole(d))) }

func roundTo(d decimal.Decimal, places int) decimal.Decimal {
	if -int(d.Exponent()) <= places {
		return d
	}
	return d.Round(int32(places))
}

// Exact reads a cell as an exact number: no value if it is blank.
func (t Table) Exact(s string) (Exact, error) {
	x, digits, err := t.read(s)
	if err != nil || math.IsNaN(x) {
		return Exact{}, err
	}
	// Others, such as 1e-300 or a page of digits, are as exact as float64.
	if len(digits) <= 64 && strings.Trim(digits, "+-.0123456789") == "" {
		if d, err := decimal.NewFromString(digits); err == nil {
			return exact(d), nil
		}
	}
	return FromFloat(x), nil
}
