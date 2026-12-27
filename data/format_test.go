package data

import (
	"math"
	"strings"
	"testing"
)

func TestNumFormat(t *testing.T) {
	for _, tc := range []struct {
		pattern                 string
		v                       float64
		rounded, tick, complete string
	}{
		{"", 1234.567, "1234.57", "1234.567", "1234.567"},
		{"$0,0", 1234567, "$1,234,567", "$1,234,567", "$1,234,567"},
		{"$0,0", -999.6, "-$1,000", "-$999.6", "-$999.6"},
		{"$0.0a", 1234567, "$1.2M", "$1.234567M", "$1,234,567"},
		{"$0.0a", 999950, "$1.0M", "$999.95k", "$999,950"},
		{"0a", 1500000, "2M", "1.5M", "1,500,000"},
		{"0a", 500, "500", "500", "500"},
		{"0.0%", 45.67, "45.7%", "45.67%", "45.67%"},
		{"0.0", -0.04, "0.0", "-0.04", "-0.04"},
		{"0,0.00 kg", 1200, "1,200.00 kg", "1,200.00 kg", "1,200.00 kg"},
		{"0 apples", 3, "3 apples", "3 apples", "3 apples"},
		{"+0.0%", 6.91, "+6.9%", "+6.91%", "+6.91%"},
		{"+0.0%", -6.91, "-6.9%", "-6.91%", "-6.91%"},
		{"+$0", 0, "$0", "$0", "$0"},
		{"$0", math.NaN(), "n/a", "$NaN", "$NaN"},
		{"0,0 €", 0, "0 €", "0 €", "0 €"},
	} {
		f, err := ParseFormat(tc.pattern)
		if err != nil {
			t.Errorf("%q: %v", tc.pattern, err)
			continue
		}
		if math.IsNaN(tc.v) {
			if got := f.Round(tc.v); got != tc.rounded {
				t.Errorf("%q of NaN: %q", tc.pattern, got)
			}
			continue
		}
		if a, b, c := f.Round(tc.v), f.Tick(tc.v), f.Full(tc.v); a != tc.rounded || b != tc.tick || c != tc.complete {
			t.Errorf("%q of %v: got %q, %q, %q, want %q, %q, %q", tc.pattern, tc.v, a, b, c, tc.rounded, tc.tick, tc.complete)
		}
	}
	for _, bad := range []string{"$", "#,##0", "0,00", "0,000", "1.2M", "0.0000000", "0 " + strings.Repeat("x", 30)} {
		if _, err := ParseFormat(bad); err == nil {
			t.Errorf("%q must be an error", bad)
		}
	}
}
