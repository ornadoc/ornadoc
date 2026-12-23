package blocks_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/ornadoc/ornadoc"
)

func TestChartLegendBottom(t *testing.T) {
	const long = "Customers who renewed <early> after the spring campaign"
	const escaped = "Customers who renewed &lt;early&gt; after the spring campaign"
	slices := ""
	for i := 1; i <= 40; i++ {
		slices += fmt.Sprintf("Slice %d: 1\n", i)
	}
	for _, tc := range []struct {
		name, chart string
		want, not   []string
	}{
		{"long x labels become numbers", "bar legend:bottom\n" + long + ": 1\nB: 2",
			[]string{">1</text>", ">2</text>", "<li><b>1</b><span>" + escaped + "</span></li>", "<li><b>2</b><span>B</span></li>", `viewBox="0 0 640 306"`}, []string{"…"}},
		{"short x labels stay on the axis", "line legend:bottom\nlabels: Q1, Q2\nWeb: 1, 2\nApp: 2, 3",
			[]string{">Q1</text>", `<i style="background:#4f46e5"></i><span>Web</span>`}, []string{"<li><b>", ">Web</text>"}},
		{"long series names", "area legend:bottom\nlabels: Q1, Q2\n" + long + ": 1, 2\n" + long + " 2: 2, 3",
			[]string{"<span>" + escaped + "</span>", "<span>" + escaped + " 2</span>"}, []string{"…"}},
		{"scatter", "scatter legend:bottom\n" + long + ": 1 2\nB: 2 3",
			[]string{"<span>" + escaped + "</span>"}, []string{"…", ">B</text>"}},
		{"donut lists every slice", "donut legend:bottom colors:\"red,blue\"\n" + slices,
			[]string{"<span>Slice 40 (2%)</span>", `<i style="background:red">`}, []string{"more</text>", "Slice 1 (2%)</text>"}},
		{"one short series needs no legend", "bar legend:bottom\nA: 1", nil, []string{`<ul class="orna-legend">`}},
		{"off by default", "bar\n" + long + ": 1\nB: 2", []string{"…", `viewBox="0 0 640 340"`}, []string{`<ul class="orna-legend">`}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, err := ornadoc.RenderBody("::: chart " + tc.chart + "\n:::\n")
			if err != nil {
				t.Fatal(err)
			}
			for _, w := range tc.want {
				if !strings.Contains(out, w) {
					t.Errorf("missing %q in %s", w, out)
				}
			}
			for _, n := range tc.not {
				if strings.Contains(out, n) {
					t.Errorf("unexpected %q", n)
				}
			}
		})
	}
	if _, err := ornadoc.RenderBody("::: chart bar legend:top\nA: 1\n:::\n"); err == nil || !strings.Contains(err.Error(), "use bottom") {
		t.Errorf("legend:top must fail, got %v", err)
	}
}
