package data

import (
	"errors"
	"math"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// column is a table with these cells under V, each in a row named by its number, and a formula environment for it.
func column(t *testing.T, cells ...string) Env {
	t.Helper()
	raw := [][]string{{"N", "V"}}
	for i, c := range cells {
		raw = append(raw, []string{strconv.Itoa(i + 1), c})
	}
	d, err := New(raw, false, false)
	if err != nil {
		t.Fatal(err)
	}
	return Env{
		Table: func(string) (Table, error) { return d, nil },
		Value: func(name string) (Value, error) { return Value{}, errors.New("unknown name " + name) },
	}
}

func same(a, b float64) bool { return a == b || math.IsNaN(a) && math.IsNaN(b) }

// Every function on the same kinds of columns, worked out by hand.
func TestFunctions(t *testing.T) {
	fns := []string{"sum", "count", "average", "median", "min", "max", "first", "last", "previous", "change"}
	na := math.NaN()
	for _, tc := range []struct {
		name  string
		cells []string
		want  []float64 // in the order of fns
	}{
		{"odd count", []string{"3", "1", "2"}, []float64{6, 3, 2, 2, 1, 3, 3, 2, 1, 100}},
		{"even count", []string{"10", "40", "20", "30"}, []float64{100, 4, 25, 25, 10, 40, 10, 30, 20, 50}},
		{"one value", []string{"7"}, []float64{7, 1, 7, 7, 7, 7, 7, 7, na, na}},
		{"no rows", nil, []float64{0, 0, na, na, na, na, na, na, na, na}},
		{"only blanks", []string{"", "-", "n/a", "#N/A"}, []float64{0, 0, na, na, na, na, na, na, na, na}},
		{"blanks are not zeros", []string{"10", "", "20", "n/a"}, []float64{30, 2, 15, 15, 10, 20, 10, 20, 10, 100}},
		{"zeros are values", []string{"0", "0", "6"}, []float64{6, 3, 2, 0, 0, 6, 0, 6, 0, na}},
		{"negative", []string{"-10", "-20"}, []float64{-30, 2, -15, -15, -20, -10, -10, -20, -10, -100}},
		{"loss to profit", []string{"-50", "25"}, []float64{-25, 2, -12.5, -12.5, -50, 25, -50, 25, -50, 150}},
		{"down to zero", []string{"80", "0"}, []float64{80, 2, 40, 40, 0, 80, 80, 0, 80, -100}},
		{"no change", []string{"5", "5"}, []float64{10, 2, 5, 5, 5, 5, 5, 5, 5, 0}},
		{"decimals", []string{"0.1", "0.2", "0.3"}, []float64{0.6, 3, 0.2, 0.2, 0.1, 0.3, 0.1, 0.3, 0.2, 50}},
		{"money", []string{"$1,200.50", "($200.50)", "-$100", "€ 50"}, []float64{950, 4, 237.5, -25, -200.5, 1200.5, 1200.5, 50, -100, 150}},
		{"percents", []string{"45%", "50%"}, []float64{95, 2, 47.5, 47.5, 45, 50, 45, 50, 45, 11.1111111111}},
		{"decimal commas", []string{"1.200,50", "2,5"}, []float64{1203, 2, 601.5, 601.5, 2.5, 1200.5, 1200.5, 2.5, 1200.5, -99.7917534361}},
	} {
		for i, fn := range fns {
			v, err := Eval(fn+"(d.V)", column(t, tc.cells...))
			if err != nil || !same(Float(v.Num), tc.want[i]) {
				t.Errorf("%s: %s = %v, %v, want %v", tc.name, fn, Float(v.Num), err, tc.want[i])
			}
		}
	}
}

func TestArithmetic(t *testing.T) {
	env := column(t)
	env.Value = func(name string) (Value, error) {
		return Value{Num: FromFloat(map[string]float64{"a": 10, "b": 4, "none": Blank, "net-total": 3}[name])}, nil
	}
	na := math.NaN()
	for src, want := range map[string]float64{
		"2 + 3 * 4":             14,
		"(2 + 3) * 4":           20,
		"20 - 5 - 3":            12, // from left to right
		"100 / 10 / 2":          5,
		"100 / 10 * 2":          20,
		"2 - -3":                5,
		"-2 * -3":               6,
		"-(2 + 3) * 2":          -10,
		"--5":                   5,
		"((((7))))":             7,
		"1/3*3":                 1,
		"2+3":                   5,
		"a - b":                 6,
		"a-b":                   0, // a name with a dash, which is 0 here
		"net-total * 2":         6,
		"a / b":                 2.5,
		"(a - b) / b * 100":     150,
		"0.1 + 0.2":             0.3,
		"1.1 - 1":               0.1,
		"100.1 - 100":           0.1,
		"0.07 * 100":            7,
		"1 / 0":                 na,
		"0 / 0":                 na,
		"5 / (3 - 3)":           na,
		"1 / 0 + 5":             na, // no result spreads: a wrong number would not show
		"none * 0":              na,
		"0 * none":              na,
		"a / none":              na,
		"0 / 5":                 0,
		"999999999999 + 1":      1e12,
		"12345678901.23 + 0.01": 12345678901.24,
	} {
		v, err := Eval(src, env)
		if err != nil || !same(Float(v.Num), want) {
			t.Errorf("%s = %v, %v, want %v", src, Float(v.Num), err, want)
		}
	}
}

// Random amounts, against the same sums done on whole cents, which have no rounding.
func TestAgainstWholeCents(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for range 300 {
		n := 1 + r.IntN(200)
		top := []int64{1_000, 1_000_000, 100_000_000_000}[r.IntN(3)]
		cents, cells, total := make([]int64, n), make([]string, n), int64(0)
		for i := range cents {
			cents[i] = r.Int64N(2*top) - top
			cells[i] = strconv.FormatFloat(float64(cents[i])/100, 'f', 2, 64)
			total += cents[i]
		}
		env := column(t, cells...)
		sorted := slices.Sorted(slices.Values(cents))
		middle := float64(sorted[n/2])
		if n%2 == 0 {
			middle = float64(sorted[n/2-1]+sorted[n/2]) / 2
		}
		for fn, want := range map[string]float64{
			"sum": float64(total), "average": float64(total) / float64(n), "median": middle,
			"min": float64(sorted[0]), "max": float64(sorted[n-1]), "first": float64(cents[0]), "last": float64(cents[n-1]),
		} {
			v, err := Eval(fn+"(d.V)", env)
			if err != nil || math.Abs(Float(v.Num)*100-want) > 0.001 {
				t.Fatalf("%s of %d values = %v, %v, want %v cents", fn, n, Float(v.Num), err, want)
			}
		}
	}
}

func TestLargeTotalsKeepTheirCents(t *testing.T) {
	for _, tc := range []struct {
		cells []string
		want  string
	}{
		{[]string{"12345678901.23", "0.01"}, "12,345,678,901.24"},
		{[]string{"999999999999.99", "0.01"}, "1,000,000,000,000.00"},
		{[]string{"1000000000000", "0.01", "-1000000000000"}, "0.01"}, // plain adding loses the small value
		{slices.Repeat([]string{"0.1"}, 10000), "1,000.00"},
		{slices.Repeat([]string{"1234567.89"}, 1000), "1,234,567,890.00"},
	} {
		f, err := ParseFormat("0,0.00")
		if err != nil {
			t.Fatal(err)
		}
		v, err := Eval("sum(d.V)", column(t, tc.cells...))
		if got := f.Exact(v.Num); err != nil || got != tc.want {
			t.Errorf("sum of %d values = %s, %v, want %s", len(tc.cells), got, err, tc.want)
		}
	}
}

// Halves go up, away from zero, as in Excel.
func TestRoundingLikeExcel(t *testing.T) {
	for _, tc := range []struct {
		pattern string
		v       float64
		want    string
	}{
		{"0", 0.5, "1"}, {"0", 1.5, "2"}, {"0", 2.5, "3"}, {"0", -2.5, "-3"}, {"0", 2.4999, "2"}, {"0", 0.49, "0"},
		{"0.0", 0.25, "0.3"}, {"0.0%", 12.35, "12.4%"}, {"0.00", 1.005, "1.01"}, {"0.00", 2.675, "2.68"}, {"0.00", -1.005, "-1.01"},
		{"0.00", 1.00499, "1.00"}, {"$0,0", 999.5, "$1,000"}, {"0a", 2500, "3k"}, {"0.0a", 1250000, "1.3M"}, {"0a", 999500, "1M"},
		{"+0.0%", -0.04, "0.0%"}, {"0,0", 1e15, "1,000,000,000,000,000"}, {"0,0.00", 123456789012.35, "123,456,789,012.35"},
		{"", 1.005, "1.01"}, {"", 2.5, "2.5"}, {"", 1.0 / 3, "0.33"}, {"", 1200, "1200"},
	} {
		f, err := ParseFormat(tc.pattern)
		if err != nil {
			t.Fatal(err)
		}
		if got := f.Round(tc.v); got != tc.want {
			t.Errorf("%v as %q = %s, want %s", tc.v, tc.pattern, got, tc.want)
		}
	}
}

// A cell that is no number must stop the page and say where it is, never count as 0.
func TestInvalidCells(t *testing.T) {
	for _, bad := range []string{"abc", "#DIV/0!", "#REF!", "#VALUE!", "12/5", "1,23,4", "1.2.3", "5 apples", "--5", "$", "%", "()", "NaN", "Inf", "-Infinity", "1e999", "1e301", "12-", "TRUE", "½", "0x", "1 2"} {
		env := column(t, "1", bad, "3")
		for _, fn := range []string{"sum", "average", "median", "min", "max"} {
			if v, err := Eval(fn+"(d.V)", env); err == nil || !strings.Contains(err.Error(), `row "2", column "V"`) {
				t.Errorf("%s with %q = %v, %v, want an error that names the cell", fn, bad, v, err)
			}
		}
		// Cells are there, whatever they hold.
		if v, err := Eval("count(d.V)", env); err != nil || Float(v.Num) != 3 {
			t.Errorf("count with %q = %v, %v", bad, v, err)
		}
		if v, err := Eval("sum(d.V where N != 2)", env); err != nil || Float(v.Num) != 4 {
			t.Errorf("leaving out %q: %v, %v", bad, v, err)
		}
	}
	if _, err := Eval("change(d.V)", column(t, "low", "high")); err == nil {
		t.Error("the change between words must fail")
	}
	if _, err := Eval("last(d.V) + 1", column(t, "high")); err == nil {
		t.Error("a word plus 1 must fail")
	}
}

func TestInvalidFormulas(t *testing.T) {
	env := column(t, "1", "2")
	for _, src := range []string{
		"", " ", "+", "*2", "2 *", "2 +* 3", "()", "(", ")", "1)", "(1", "1 2", "1,000", "1.2.3", ".5", "2^3", "5%", "10 % 3", "$5", "1 = 1",
		"sum", "sum d.V", "sum()", "sum(d)", "sum(d.)", "sum(.V", "sum(d.X)", "sum(d.V", "sum(d.V))", "sum(d.V) d", "sum(d.V, d.V)", "sum(1, 2)", "total(d.V)", "count()x",
		"sum(d.V where)", "sum(d.V where )", "sum(d.V where V)", "sum(d.V where X = 1)", "sum(d.V where V > )", "sum(d.V where V > big)",
		"sum(d.V where V > 1 and)", "sum(d.V where V > 1 or)", "sum(d.V where V => 1)", "sum(sum(d.V))", "unknown * 2", "'text'", `"1"`, "é", "1;2", "\x00",
	} {
		if v, err := Eval(src, env); err == nil {
			t.Errorf("%q = %v, want an error", src, v)
		} else if err.Error() == "" {
			t.Errorf("%q: the error says nothing", src)
		}
	}
}

func TestWhere(t *testing.T) {
	d, err := New([][]string{
		{"Name", "Stage", "Value", "Closed", "Code"},
		{"A", "Won", "100", "2026-01-31", "007"},
		{"B", "won", "$1,000", "2026-02-01", "7"},
		{"C", "Lost", "250.5", "2026-12-31", "x1"},
		{"D", "", "", "", ""},
		{"E", "Won & paid", "-50", "2027-01-01", "0"},
	}, false, false)
	if err != nil {
		t.Fatal(err)
	}
	for cond, want := range map[string]string{
		"":                                      "ABCDE",
		"Stage = Won":                           "AB",
		"Stage = WON":                           "AB",
		"Stage != Won":                          "CDE",
		"Stage = ":                              "D",
		"Stage != ":                             "ABCE",
		"Stage = Won & paid":                    "E",
		"Stage = Nope":                          "",
		"Value > 100":                           "BC",
		"Value >= 100":                          "ABC",
		"Value < 100":                           "E", // a blank is not less
		"Value <= 100":                          "AE",
		"Value = 1000":                          "B",
		"Value = $1,000.00":                     "B",
		"Value != 100":                          "BCDE",
		"Value > -60 and Value < 200":           "AE",
		"Value>100 AND Stage=won":               "B",
		"Closed < 2026-02-01":                   "A",
		"Closed >= 2026-02-01":                  "BCE",
		"Closed > 2026-01 and Closed < 2026-03": "AB",
		"Code = 7":                              "AB",
		"Stage = Won or Stage = Won & paid":     "ABE",
		"Value < 0 OR Stage = won and Value > 100": "BE", // and binds tighter
		`Stage = "Won & paid"`:                     "E",
		`Stage = 'won' and Value > 100`:            "B",
		`Stage = "Trial or demo" or Stage = 'Won'`: "AB", // or inside quotes is text
		`Stage = ""`: "D",
	} {
		w, err := d.Where(cond)
		got := ""
		for _, r := range w.Rows {
			got += r[0]
		}
		if err != nil || got != want {
			t.Errorf("%q keeps %q, %v, want %q", cond, got, err, want)
		}
	}
	for cond, want := range map[string]string{
		"Code > 5":           `row "C", column "Code": "x1" cannot be compared`,
		"Stage > 5":          "cannot be compared",
		"Closed > 100":       "cannot be compared",
		"Value > 2026-01-01": "cannot be compared",
		"value > 1":          `no column "value"`,
		"Stage":              "write it like",
		"= Won":              "write it like",
		"Stage > Won":        "compares numbers and dates",
		"Stage = Won or B":   "put quotes around",
	} {
		if _, err := d.Where(cond); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: want an error with %q, got %v", cond, want, err)
		}
	}
}

// Exports can have two columns with one name: guessing one could give a wrong total.
func TestTwoColumnsWithOneName(t *testing.T) {
	d, err := New([][]string{{"N", "V", "V"}, {"a", "1", "2"}}, false, false)
	if err != nil {
		t.Fatal(err)
	}
	env := Env{Table: func(string) (Table, error) { return d, nil }}
	if v, err := Eval("sum(d.V)", env); err == nil || !strings.Contains(err.Error(), "two columns") {
		t.Errorf("got %v, %v", v, err)
	}
	if v, err := Eval("count(d.N)", env); err != nil || Float(v.Num) != 1 {
		t.Errorf("the other columns work: %v, %v", v, err)
	}
}

// roundup and rounddown give what ROUNDUP and ROUNDDOWN give in Excel.
func TestRoundUpDown(t *testing.T) {
	env := column(t, "10.10", "20.21")
	env.Value = func(name string) (Value, error) {
		if name == "month" {
			return Value{Text: "Jun", IsText: true}, nil
		}
		return Value{Num: FromFloat(map[string]float64{"won": 142700, "goal": 120000, "none": Blank}[name])}, nil
	}
	na := math.NaN()
	for args, want := range map[string][2]float64{
		"2.1":                   {3, 2}, // no decimals if not named
		"2.1, 0":                {3, 2},
		"-2.1":                  {-3, -2}, // away from zero, and towards it
		"3.14159, 3":            {3.142, 3.141},
		"-3.14159, 1":           {-3.2, -3.1},
		"1.001, 2":              {1.01, 1},
		"1.5, 3":                {1.5, 1.5},
		"7":                     {7, 7},
		"0, 2":                  {0, 0},
		"31415.92654, -2":       {31500, 31400},
		"3, -1":                 {10, 0},
		"-3, -1":                {-10, 0},
		"0.3, -1":               {10, 0},
		"1.1 * 3, 1":            {3.3, 3.3}, // 3.3000000000000003 as a float
		"0.07 * 100":            {7, 7},
		"1 / 3 * 3":             {1, 1}, // not 0.999...
		"2 / 3 * 3":             {2, 2},
		"won / goal * 100, 2":   {118.92, 118.91},
		"won / goal * 100, 1+1": {118.92, 118.91},
		"(won - goal) / 7, -3":  {4000, 3000},
		"sum(d.V), 1":           {30.4, 30.3},
		"sum(d.V where N = 1)":  {11, 10},
		"none, 1":               {na, na},
		"1 / 0":                 {na, na},
		"12345678901234.561, 2": {12345678901234.57, 12345678901234.56},
	} {
		for i, fn := range []string{"roundup", "rounddown"} {
			v, err := Eval(fn+"("+args+")", env)
			if err != nil || !same(Float(v.Num), want[i]) {
				t.Errorf("%s(%s) = %v, %v, want %v", fn, args, Float(v.Num), err, want[i])
			}
		}
	}
	for src, want := range map[string]float64{
		"RoundUp(1.21, 1) + rounddown(1.29, 1)": 2.5,
		"-roundup(1.2) * 2":                     -4,
		"roundup(rounddown(1.29, 1))":           2,
		"100 / roundup(2.5)":                    33.3333333333,
	} {
		if v, err := Eval(src, env); err != nil || Float(v.Num) != want {
			t.Errorf("%s = %v, %v, want %v", src, Float(v.Num), err, want)
		}
	}
	for src, want := range map[string]string{
		"roundup(month)":       "is text",
		"roundup(1, month)":    "decimals",
		"roundup(1, 1.5)":      "decimals",
		"roundup(1, none)":     "decimals",
		"roundup(1,200)":       "decimals", // 1,200 is not a number in a formula
		"roundup(1, -11)":      "decimals",
		"roundup(1, 2, 3)":     "write it like roundup(",
		"rounddown(1 2)":       "write it like rounddown(",
		"rounddown(1.234, 2":   "write it like rounddown(",
		"roundup()":            "cannot read",
		"roundup(1, )":         "cannot read",
		"roundup(sum(d.X), 1)": "no column",
		"roundupp(1.234, 2)":   "roundup, rounddown",
		"roundup(1.2) + month": "is text",
		"rounddown(1.2) 5":     "cannot read",
		"sum(roundup(d.V, 1))": "no column",
		"roundup(d.V, 1)":      "write it like roundup(", // a column is not a number
	} {
		if v, err := Eval(src, env); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s = %v, %v, want an error with %q", src, Float(v.Num), err, want)
		}
	}
}

// A value may contain "or", and an apostrophe is not a quote.
func TestWhereQuotedValues(t *testing.T) {
	d, err := New([][]string{{"Reason", "N"}, {"Study or work", "3"}, {"Children's events", "2"}, {"Food and drink", "1"}}, false, false)
	if err != nil {
		t.Fatal(err)
	}
	env := Env{Table: func(string) (Table, error) { return d, nil }}
	for src, want := range map[string]float64{
		`sum(d.N where Reason = "Study or work")`:                                  3,
		`sum(d.N where Reason = 'Study or work' or Reason = "Food and drink")`:     4,
		`sum(d.N where Reason = Children's events or Reason = 'Study or work')`:    5,
		`sum(d.N where Reason != "Study or work" and Reason != Children's events)`: 1,
	} {
		if v, err := Eval(src, env); err != nil || Float(v.Num) != want {
			t.Errorf("%s = %v, %v, want %v", src, v.Num, err, want)
		}
	}
}
