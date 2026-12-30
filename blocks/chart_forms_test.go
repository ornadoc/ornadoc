package blocks_test

import (
	"strings"
	"testing"

	"github.com/ornadoc/ornadoc"
)

func TestChartForms(t *testing.T) {
	const combo = "labels: a, b\nSales: 100, 200\nCosts: 50, 80\nMargin: 10, -20"
	const flow = "Start: 100\nNew: 50\nLost: -30\nEnd:"
	for _, tc := range []struct {
		name, chart string
		count       map[string]int
	}{
		{"horizontal", "bar horizontal format:\"$0,0\" lines:\"Goal: 25\"\nA very long name of a customer: 10\nB: 30",
			map[string]int{"<rect": 2, ">A very long name of…<": 1, ">$30<": 2, "Goal $25<": 2, `x1="`: 5}},
		{"horizontal with series", "bar horizontal\nlabels: a, b\nX: 1, -2\nY: 3, ", map[string]int{"<rect": 5, "<title>X -2<": 1}},
		{"stacked horizontal, any order", "bar stacked horizontal\nlabels: a\nX: 1\nY: 3", map[string]int{"<rect": 4}},
		{"animated from the left", "bar horizontal animate:draw\nA: 1", map[string]int{`class="orna-h" style="--n:1"`: 1}},
		{"a line over bars", "bar line-series:\"Margin\"\n" + combo, map[string]int{"<polyline": 1, "<rect": 7, "<title>Margin -20<": 1}},
		{"right axis", "bar right-axis:Margin right-format:\"0%\" stats:max\n" + combo,
			map[string]int{"<polyline": 1, "(right axis)": 1, ">-20%<": 1, "<title>Margin max 10%<": 1, "<title>Sales max 200<": 1}},
		{"right axis on a line chart", "line right-axis:Margin\n" + combo, map[string]int{"<polyline": 3, "(right axis)": 1}},
		{"stacked bars leave the line out", "bar stacked line-series:Margin stats:max\n" + combo, map[string]int{"<title>Total max 280<": 1, "<title>Margin max 10<": 1}},
		{"waterfall", "waterfall total:\"Start, End\" format:\"$0\"\n" + flow,
			map[string]int{">+$50<": 1, ">-$30<": 1, ">$120<": 1, `fill="#10b981"`: 1, `fill="#ef4444"`: 1, `fill="#4f46e5"`: 2, "End $120<": 1}},
		{"waterfall colors", "waterfall total:End colors:\"down: black, New: gold\"\n" + flow, map[string]int{`fill="black"`: 1, `fill="gold"`: 1, `fill="#10b981"`: 1}},
		{"funnel", "funnel colors:\"#abc, Paid: red\"\nVisits: 1000\nTrials: 200\nPaid: 50", map[string]int{"<rect": 3, ">200 (20%)<": 1, ">1000<": 1, `fill="red"`: 1}},
		{"funnel from zero", "funnel\nVisits: 0\nTrials: 0", map[string]int{">0<": 2, "%": 0}},
		{"heatmap", "heatmap colors:#123456\nlabels: Mon, Tue\nAM: 1, 5\nPM: , 3", map[string]int{"<title>": 3, `fill="#123456"`: 8, "<title>AM, Tue: 5<": 1}},
		{"heatmap without values in a row", "heatmap\nlabels: a, b\nX: ,\nY: 1, 2", map[string]int{"<title>": 2}},
		{"halves round up on a pie", "pie\nA: 1\nB: 7", map[string]int{"A (13%)": 1, "B (88%)": 1}},
		{"and in its legend", "donut legend:bottom\nA: 1\nB: 7", map[string]int{"A (13%)": 1, "B (88%)": 1}},
		{"heatmap of equal values", "heatmap\nlabels: a, b\nX: 2, 2", map[string]int{`fill-opacity="1.00"`: 3}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, err := ornadoc.RenderBody("::: chart " + tc.chart + "\n:::\n")
			if err != nil {
				t.Fatal(err)
			}
			for _, bad := range []string{"NaN", "Inf"} {
				if strings.Contains(out, bad) {
					t.Errorf("%s in %s", bad, out)
				}
			}
			for w, n := range tc.count {
				if got := strings.Count(out, w); got != n {
					t.Errorf("%q appears %d times, want %d, in %s", w, got, n, out)
				}
			}
		})
	}
	for src, want := range map[string]string{
		"pie horizontal\nA: 1":                               "unknown chart option",
		"bar sideways\nA: 1":                                 "unknown chart option",
		"radar\nA: 1":                                        "waterfall, funnel, heatmap",
		"bar line-series:Nope\n" + combo:                     `no series "Nope"`,
		"bar line-series:\"Sales, Costs, Margin\"\n" + combo: "leave one series",
		"area right-axis:Margin\n" + combo:                   "does not work",
		"bar horizontal right-axis:Margin\n" + combo:         "does not work",
		"bar right-format:\"0%\"\n" + combo:                  "needs right-axis",
		"bar total:a\n" + combo:                              "waterfall",
		"waterfall total:Nope\n" + flow:                      `no label "Nope"`,
		"waterfall total:End\nA: 1\nEnd: 5":                  `"End": the values before it add up to 1, not 5`,
		"waterfall stats:max\n" + flow:                       "stats do not work",
		"waterfall\n" + combo:                                "one series",
		"funnel\nA: -1":                                      "non-negative",
		"funnel lines:\"T: 1\"\nA: 1":                        "do not work on funnel",
		"heatmap colors:\"X: red\"\nlabels: a\nX: 1":         "one color",
		"bar where:\"A = 1\"\nA: 1":                          "src:",
	} {
		if _, err := ornadoc.RenderBody("::: chart " + src + "\n:::\n"); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: want an error with %q, got %v", src, want, err)
		}
	}
}
