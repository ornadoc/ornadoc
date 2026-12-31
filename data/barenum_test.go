package data

import (
	"slices"
	"testing"
)

func TestBareNum(t *testing.T) {
	for in, want := range map[string]string{
		"1200": "1200", " -5 ": "-5", "+1,234.5": "+1,234.5", "1.234,5": "1.234,5", "5-": "5-", "2026-01-02": "2026-01-02",
		"-$5": "-5", "$-5": "-5", "5 €": "5", "45%": "45", "(1,200)": "-1,200", "\u22125": "-5", "abc": "abc",
	} {
		if got := bareNum(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

// BenchmarkPlainNums reads 100,000 numbers without a currency.
func BenchmarkPlainNums(b *testing.B) {
	t := Table{Header: []string{"V"}, Rows: slices.Repeat([][]string{{"1,234.56"}, {"-98765.4"}}, 50_000)}
	for b.Loop() {
		for _, r := range t.Rows {
			if _, err := t.Num(r[0]); err != nil {
				b.Fatal(err)
			}
		}
	}
}
