package blocks_test

import (
	"strings"
	"testing"

	"github.com/ornadoc/ornadoc"
)

// Axis labels are 18px in narrow charts, where a digit is about 11.5 wide and
// 48 fit left of the axis: longer labels must widen the drawing, not be cut.
func TestChartMakesRoomForLongAxisLabels(t *testing.T) {
	for _, tc := range []struct{ name, chart, viewBox string }{
		{"four digits keep the size", "bar\nA: 8000", `viewBox="0 0 640 340"`},
		{"five digits", "bar\nA: 25118", `viewBox="-9.5 0 649.5 340"`},
		{"negative", "line\nA: -25000", `viewBox="-21 0 661 340"`},
		{"scatter", "scatter\nA: 1 25118, 2 9000", `viewBox="-9.5 0 649.5 340"`},
		{"pie has no axis", "pie\nA: 25118\nB: 9000", `viewBox="0 0 640 340"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, err := ornadoc.Render([]byte("::: chart " + tc.chart + "\n:::\n"))
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(out), tc.viewBox) {
				t.Errorf("want %s in the svg", tc.viewBox)
			}
		})
	}
}
