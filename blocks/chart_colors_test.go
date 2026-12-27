package blocks_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/ornadoc/ornadoc"
)

func TestChartNamedColors(t *testing.T) {
	dense := "labels: p0"
	values := "\nLoad: 0"
	for i := 1; i < 80; i++ {
		dense += fmt.Sprintf(", p%d", i)
		values += fmt.Sprintf(", %d", i)
	}
	for _, tc := range []struct {
		name, chart string
		want        map[string]int // text -> how often it must appear
	}{
		{"one bar, the others in the plain color", "bar colors:\"#cbd5e1, Q3: #7c3aed\"\nQ1: 1\nQ2: 2\nQ3: 3",
			map[string]int{`fill="#cbd5e1"`: 2, `fill="#7c3aed"`: 1}},
		{"one bar, the others in the default color", "bar colors:\"Q2: red\"\nlabels: Q1, Q2\nSales: 1, 2",
			map[string]int{`fill="#4f46e5"`: 1, `fill="red"`: 1}},
		{"named line, its stat and its legend", "line legend:bottom stats:max colors:\"App: rgb(1,2,3)\"\nlabels: a, b\nWeb: 1, 2\nApp: 2, 3",
			map[string]int{`stroke="rgb(1,2,3)"`: 2, `background:rgb(1,2,3)`: 1, `stroke="#4f46e5"`: 2}},
		{"named bars of a group", "bar colors:\"App: red\"\nlabels: a, b\nWeb: 1, 2\nApp: 2, 3",
			map[string]int{`fill="red"`: 3, `fill="#4f46e5"`: 3}}, // 2 bars and the legend
		{"named scatter series", "scatter colors:\"B: red\"\nA: 1 2\nB: 2 3",
			map[string]int{`fill="red"`: 2}},
		{"slice and its legend", "donut colors:\"#ccc, Direct: red\"\nSearch: 45\nDirect: 55",
			map[string]int{`fill="red"`: 2, `fill="#ccc"`: 2}},
		{"long labels that become numbers", "bar legend:bottom colors:\"Too expensive for a small team: red\"\nToo expensive for a small team: 42\nB: 2",
			map[string]int{`fill="red"`: 1}},
		{"a point of a line without markers", "line colors:\"p70: red\"\n" + dense + values,
			map[string]int{"<circle": 1, `fill="red"`: 1}},
		{"the defaults stay as they are", "bar\nlabels: a\nX: 1\nY: 2",
			map[string]int{`fill="#4f46e5"`: 2, `fill="#f59e0b"`: 2}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, err := ornadoc.RenderBody("::: chart " + tc.chart + "\n:::\n")
			if err != nil {
				t.Fatal(err)
			}
			for w, n := range tc.want {
				if got := strings.Count(out, w); got != n {
					t.Errorf("%q appears %d times, want %d, in %s", w, got, n, out)
				}
			}
		})
	}
	for opts, want := range map[string]string{
		"bar colors:\"Q9: red\"\nQ1: 1":                             `no series or label "Q9"`,
		"pie colors:\"Share: red\"\nlabels: a, b\nShare: 1, 2":      `no slice "Share"`,
		"bar colors:\"Q1: red;}\"\nQ1: 1":                           "unsafe CSS value",
		"bar colors:\"Q1:\"\nQ1: 1":                                 "Name: color",
		"bar colors:\": red\"\nQ1: 1":                               "Name: color",
		"bar colors:\"a: red\"\nlabels: a, b\nWeb: 1, 2\nApp: 2, 3": "one series",
	} {
		if _, err := ornadoc.RenderBody("::: chart " + opts + "\n:::\n"); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: want an error with %q, got %v", opts, want, err)
		}
	}
}
