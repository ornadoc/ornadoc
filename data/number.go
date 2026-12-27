package data

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// maxNum leaves room to add values up: a sum past float64's range draws nothing.
const maxNum = 1e300

// Blank is a value that is not there: a gap, not a zero.
var Blank = math.NaN()

var (
	// moneyRe takes the sign, currency and percent sign off a number: -$5, $-5, 5 €, 45%.
	moneyRe = regexp.MustCompile(`^([-+]?)[$€£¥₹]?\s*([-+]?)(.*?)\s*[$€£¥₹%]?$`)
	// signs turns the minus and the spaces that programs write into plain ones.
	signs = strings.NewReplacer("\u2212", "-", "\u00a0", " ", "\u202f", " ")
)

// bareNum returns the digits of a number, with its sign. (5) is how accountants write -5.
func bareNum(s string) string {
	s = strings.TrimSpace(s)
	if strings.Trim(s, "0123456789.") == "" {
		return s // most cells: nothing to take off
	}
	s = signs.Replace(s)
	if in, ok := strings.CutPrefix(s, "("); ok && strings.HasSuffix(in, ")") {
		s = "-" + strings.TrimSpace(strings.TrimSuffix(in, ")"))
	}
	m := moneyRe.FindStringSubmatch(s)
	if m == nil {
		return s
	}
	return m[1] + m[2] + m[3]
}

// ParseNum reads a number an author typed: 1200, $1200, 45%.
func ParseNum(s string) (float64, error) { return toNum(s, bareNum(s)) }

// toNum reads digits; errors show raw, the text they come from.
func toNum(raw, digits string) (float64, error) {
	x, err := strconv.ParseFloat(digits, 64)
	if err != nil || math.IsNaN(x) {
		return 0, fmt.Errorf("%q is not a number", strings.TrimSpace(raw))
	}
	if math.Abs(x) > maxNum {
		return 0, fmt.Errorf("%q is too large", strings.TrimSpace(raw))
	}
	return x, nil
}

// IsBlank reports whether a cell says there is no value.
func IsBlank(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "-", "n/a", "#n/a":
		return true
	}
	return false
}

// Files also group thousands, and the comma is a decimal one in many countries.
// A number such as 1,234 can be both, so the clear ones in a file decide for
// all. Text that is no number (22.12.2026) must not match.
var (
	commaDecimalRe = regexp.MustCompile(`^[-+]?(\d+|\d{1,3}([. ]\d{3})+),(\d{1,2}|\d{4,})$|^[-+]?0,\d+$|^[-+]?\d{1,3}(\.\d{3})+,\d+$|^[-+]?\d{1,3}(\.\d{3}){2,}$`)
	pointDecimalRe = regexp.MustCompile(`^[-+]?(\d+|\d{1,3}([, ]\d{3})+)\.(\d{1,2}|\d{4,})$|^[-+]?0\.\d+$|^[-+]?\d{1,3}(,\d{3})+\.\d+$|^[-+]?\d{1,3}(,\d{3}){2,}$`)
	pointGroupsRe  = regexp.MustCompile(`^[-+]?[1-9]\d{0,2}([ .]\d{3})+(,\d+)?$`)
	commaGroupsRe  = regexp.MustCompile(`^[-+]?[1-9]\d{0,2}([ ,]\d{3})+(\.\d+)?$`)
	noPoints       = strings.NewReplacer(".", "", " ", "")
	noCommas       = strings.NewReplacer(",", "", " ", "")
)

// decimalComma reports whether 2,5 is two and a half in these cells. assumed is
// the answer when no number tells: files split at ";" do that to keep commas free.
func decimalComma(rows [][]string, assumed bool) bool {
	point := false
	for _, r := range rows {
		for _, c := range r {
			if !strings.ContainsAny(c, ".,") || !strings.ContainsAny(c, "0123456789") {
				continue
			}
			n := bareNum(c)
			if commaDecimalRe.MatchString(n) {
				return true
			}
			point = point || pointDecimalRe.MatchString(n)
		}
	}
	return assumed && !point
}

// Num reads a cell of the table: Blank if it has no value. Wrong grouping
// (1,23,4) stays as it is, so it is an error.
func (t Table) Num(s string) (float64, error) {
	if IsBlank(s) {
		return Blank, nil
	}
	n := bareNum(s)
	if t.CommaDecimal {
		if pointGroupsRe.MatchString(n) {
			n = noPoints.Replace(n)
		}
		if strings.Contains(n, ".") {
			return 0, fmt.Errorf("%q is not a number like the others in the file, which have a decimal comma", s)
		}
		n = strings.Replace(n, ",", ".", 1)
	} else if strings.ContainsAny(n, ", ") && commaGroupsRe.MatchString(n) {
		n = noCommas.Replace(n)
	}
	return toNum(s, n)
}

// Clean drops the noise of binary fractions: 0.1+0.2 is 0.3, not 0.30000000000000004.
func Clean(v float64) float64 {
	c, err := strconv.ParseFloat(strconv.FormatFloat(v, 'g', 12, 64), 64)
	if err != nil {
		return v
	}
	return c
}
