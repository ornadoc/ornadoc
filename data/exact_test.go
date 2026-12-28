package data

import (
	"slices"
	"strings"
	"testing"
	"time"
)

// Results that float64 cannot hold: it has 15 to 17 digits.
func TestExactNumbers(t *testing.T) {
	for _, tc := range []struct {
		formula string
		cells   []string
		want    string
	}{
		{"sum(d.V)", []string{"99999999999999.99", "0.01"}, "100000000000000"},
		{"sum(d.V)", []string{"12345678901234567890.12", "0.01"}, "12345678901234567890.13"},
		{"sum(d.V)", []string{"0.1", "0.2", "-0.3"}, "0"},
		{"sum(d.V) * 3", []string{"0.1"}, "0.3"},
		{"last(d.V) - first(d.V)", []string{"1.1", "1.2"}, "0.1"},
		{"average(d.V) * 3", []string{"1", "1", "0"}, "2"},
		{"average(d.V) * 3000000000000", []string{"1", "0", "0"}, "1000000000000"},
		{"1 / 3", nil, "0.333333333333"},
		{"2 / 3 * 3 - 2", nil, "0"},
		{"5 / (2 / 3 * 3 - 2)", nil, ""}, // still a division by zero
		{"20000000000 / 7 * 7 - 20000000000", nil, "0"},
		{"last(d.V) - first(d.V)", []string{"1000000000000", "1000000000000.01"}, "0.01"},
		{"0 + 0.00000000000000000001", nil, "0.00000000000000000001"},
		{"5 - 0", nil, "5"},
		{"sum(d.V)", []string{"+5", "5.", ".5", "1e3", "007"}, "1017.5"},
		{"sum(d.V)", []string{"0.000000000001", "0.000000000002"}, "0.000000000003"},
		{"first(d.V) / 100000000000000000000 * 100000000000000000000", []string{"0.00000000000000000001"}, "0.00000000000000000001"},
	} {
		v, err := Eval(tc.formula, column(t, tc.cells...))
		if got := Text(v.Num); err != nil || got != tc.want {
			t.Errorf("%s of %v = %s, %v, want %s", tc.formula, tc.cells, got, err, tc.want)
		}
	}
}

// Exact numbers have no size limit of their own, so a page could ask for one with billions of digits.
func TestNumbersCannotExplode(t *testing.T) {
	start := time.Now()
	for _, cell := range []string{"9e299", "1e-300", "1e-999999999", "0.1234567891234567", "3", strings.Repeat("9", 299), "0." + strings.Repeat("7", 100_000)} {
		env := column(t, cell, "1")
		v, err := Eval("first(d.V)", env)
		if err != nil {
			t.Errorf("%.20s: %v", cell, err)
			continue
		}
		for range 100 { // like 100 formulas, each the square of the one before
			v.Num = calc('*', v.Num, v.Num)
			if v.Num.Valid && v.Num.Decimal.NumDigits() > 2*maxDigits {
				t.Fatalf("%.20s: %d digits", cell, v.Num.Decimal.NumDigits())
			}
		}
		_, _, _ = Text(v.Num), Float(v.Num), Format{}.Exact(v.Num)
		if _, err := Eval("sum(d.V) / 7 * 1.1", env); err != nil {
			t.Errorf("%.20s: %v", cell, err)
		}
	}
	for _, cell := range []string{"1e999999999", "1e2147483648", strings.Repeat("9", 400)} {
		if _, err := Eval("sum(d.V)", column(t, cell)); err == nil {
			t.Errorf("%.20s: want an error", cell)
		}
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("took %v", d)
	}
}

func BenchmarkReadFloats(b *testing.B) {
	t := Table{Header: []string{"V"}, Rows: slices.Repeat([][]string{{"$1,234.56"}, {"98765.4"}}, 500_000)}
	for b.Loop() {
		for _, r := range t.Rows {
			if _, err := t.Num(r[0]); err != nil {
				b.Fatal(err)
			}
		}
	}
}

func BenchmarkSum(b *testing.B) {
	t := Table{Header: []string{"V"}, Rows: slices.Repeat([][]string{{"$1,234.56"}, {"98765.4"}}, 500_000)}
	for b.Loop() {
		if _, err := t.Total("sum", 0); err != nil {
			b.Fatal(err)
		}
	}
}

// These two ids are the same float64.
func TestWhereIsExact(t *testing.T) {
	env := column(t, "12345678901234567", "12345678901234568", "0.3")
	for cond, want := range map[string]string{
		"V = 12345678901234568": "1", "V != 12345678901234568": "2", "V > 12345678901234567": "1", "V >= 12345678901234567": "2", "V <= 0.3": "1", "V < 0.3": "0",
	} {
		v, err := Eval("count(d where "+cond+")", env)
		if got := Text(v.Num); err != nil || got != want {
			t.Errorf("%s: %s rows, %v, want %s", cond, got, err, want)
		}
	}
}
