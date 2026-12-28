package data

import (
	"errors"
	"math"
	"strings"
	"testing"
)

func deals(t *testing.T) Table {
	t.Helper()
	d, err := New([][]string{
		{"Customer", "Stage", "Value (k$)", "Closed", ""},
		{"Globex", "Won", "$1,200.50", "2026-11-18", ""},
		{},
		{"Initech", "Lost", "(100)", "2026-12-01", ""},
		{"Hooli", "won", "", "", ""},
		{"Stark", "Won", "300", "2027-01-15", ""},
	}, true, false)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestEval(t *testing.T) {
	env := Env{
		Table: func(name string) (Table, error) {
			if name != "deals" {
				return Table{}, errors.New("no data " + name)
			}
			return deals(t), nil
		},
		Value: func(name string) (Value, error) {
			switch name {
			case "goal":
				return Value{Num: FromFloat(1000)}, nil
			case "month":
				return Value{Text: "Nov", IsText: true}, nil
			}
			return Value{}, errors.New("unknown name " + name)
		},
	}
	for src, want := range map[string]float64{
		"1 + 2 * 3 - 4 / 2":     5,
		"-(1 + 2) * -2":         6,
		"0.1 + 0.2":             0.3,
		"sum(deals.Value (k$))": 1400.5,
		"SUM(deals.Value (k$) where Stage = Won)": 1500.5,
		"count(deals)":                                          4,
		"count(deals.Value (k$))":                               3,
		"count(deals where Closed >= 2026-12-01)":               2,
		"count(deals where Closed = )":                          1,
		"count(deals where Stage != won)":                       1,
		"count(deals where Value (k$) < 0)":                     1,
		"count(deals where Stage = Won and Value (k$) > 1,000)": 1,
		"sum(deals.Value (k$) where Stage = Nope)":              0,
		"median(deals.Value (k$))":                              300,
		"max(deals.Value (k$)) / goal * 100":                    120.05,
		"last(deals.Value (k$))":                                300,
		"previous(deals.Value (k$))":                            -100,
		"change(deals.Value (k$))":                              400,
		"first(deals.Value (k$)) - goal":                        200.5,
		"1 / 0":                                                 math.NaN(),
		"average(deals.Value (k$) where Stage = Nope)":          math.NaN(),
		"last(deals.Value (k$) where Stage = Nope) + 1":         math.NaN(),
		"change(deals.Value (k$) where Stage = Lost)":           math.NaN(),
	} {
		v, err := Eval(src, env)
		if err != nil || v.IsText || Float(v.Num) != want && !(math.IsNaN(want) && math.IsNaN(Float(v.Num))) {
			t.Errorf("%s = %v, %v, want %v", src, v, err, want)
		}
	}
	if v, err := Eval("last(deals.Customer)", env); err != nil || v.Text != "Stark" {
		t.Errorf("text: got %v, %v", v, err)
	}
	for src, want := range map[string]string{
		"":                                "missing",
		"1 +":                             "missing",
		"(1 + 2":                          "not closed",
		"sum(deals.Value (k$)":            "not closed",
		"1 2":                             `cannot read "2"`,
		"nope":                            "unknown name nope",
		"month + 1":                       "is text",
		"-month":                          "is text",
		"sum(deals)":                      "name a column",
		"sum(deals.Customer)":             `row "Globex", column "Customer": "Globex" is not a number`,
		"mode(deals.Customer)":            "unknown function",
		"sum(other.Value)":                "no data other",
		"sum(deals.Price)":                "no column",
		"sum(deals.Closed where Stage)":   "write it like",
		"count(deals where Stage > Won)":  "compares numbers and dates",
		"count(deals where Customer > 5)": "cannot be compared",
		strings.Repeat("(", 100000):       "too many",
		strings.Repeat("-", 100000):       "too many",
	} {
		if _, err := Eval(src, env); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%.40q: want an error with %q, got %v", src, want, err)
		}
	}
}

func TestDecimalCommaVotes(t *testing.T) {
	for _, tc := range []struct {
		cells     []string
		semicolon bool
		want      bool
	}{
		{[]string{"22.12.2026", "1,234"}, false, false},   // a date is no number
		{[]string{"Main St 3,12", "1.234"}, false, false}, // nor is text
		{[]string{"1.200", "2,5"}, false, true},
		{[]string{"1.200"}, true, true},
		{[]string{"22.12.2026", "1.200"}, true, true},
		{[]string{"1.5"}, true, false},
		{[]string{"1.234.567"}, false, true},
		{[]string{"-$1,234.50"}, true, false},
	} {
		if got := decimalComma([][]string{tc.cells}, tc.semicolon); got != tc.want {
			t.Errorf("%v: got %v", tc.cells, got)
		}
	}
}

func TestGroupKeepsTheSource(t *testing.T) {
	d := deals(t)
	p, err := d.Pick("Stage, Value (k$)")
	if err != nil {
		t.Fatal(err)
	}
	g, err := p.Group("sum")
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Rows) != 3 || g.Rows[0][1] != "1500.5" || g.Rows[1][1] != "-100" {
		t.Errorf("got %v", g.Rows)
	}
	if d.Rows[0][2] != "$1,200.50" || len(d.Rows) != 4 {
		t.Errorf("the source changed: %v", d.Rows)
	}
	if _, err := p.Group("mode"); err == nil {
		t.Error("an unknown group: must fail")
	}
}
