package blocks

import (
	"cmp"
	"fmt"
	"html"
	"math"
	"strings"

	"github.com/ornadoc/ornadoc/data"
)

// stepBar is a bar of a waterfall, between two values of the running total.
type stepBar struct {
	from, to, value float64
	color           string
	total           bool
}

// steps turns changes into bars. The labels in total: are bars from zero with
// the total so far: their value may be left out, and must be right if it is there.
func (c *chart) steps() ([]stepBar, error) {
	run := 0.0
	bars := make([]stepBar, len(c.labels))
	for i, v := range c.series[0].values {
		if c.totals[i] {
			if i == 0 && !math.IsNaN(v) {
				run = v
			}
			if !math.IsNaN(v) && math.Abs(v-run) > 1e-9*math.Max(1, math.Abs(run)) {
				return nil, fmt.Errorf("waterfall total %q: the values before it add up to %s, not %s", c.labels[i], data.Num(run), data.Num(v))
			}
			bars[i] = stepBar{0, run, run, c.colors[2], true}
			continue
		}
		if math.IsNaN(v) {
			bars[i] = stepBar{run, run, v, "", false}
			continue
		}
		fill := c.colors[0]
		if v < 0 {
			fill = c.colors[1]
		}
		next := data.Clean(run + v)
		bars[i] = stepBar{run, next, v, fill, false}
		run = next
	}
	return bars, nil
}

// drawWaterfall draws how changes lead from one total to another.
func (c *chart) drawWaterfall(w *strings.Builder) (frame, error) {
	bars, err := c.steps()
	if err != nil {
		return frame{}, err
	}
	lo, hi := 0.0, 0.0
	for _, b := range bars {
		lo, hi = math.Min(lo, math.Min(b.from, b.to)), math.Max(hi, math.Max(b.from, b.to))
	}
	s := niceScale(widen(lo, hi, c.refs, false))
	f := frame{left: drawGrid(w, s, c.format), height: chartH}
	step := (chartW - padL - padR) / float64(len(bars))
	drawXLabels(w, c.shown, step)
	for i, b := range bars {
		x, bw := padL+step*float64(i)+step*.15, step*.7
		if i+1 < len(bars) { // to the next bar, at the total so far
			fmt.Fprintf(w, `<line x1="%.1f" x2="%.1f" y1="%.1f" y2="%.1f" stroke="#94a3b8"/>`, x+bw, x+step, s.y(b.to), s.y(b.to))
		}
		if math.IsNaN(b.value) {
			continue
		}
		format := c.format
		if !b.total {
			format = format.Signed()
		}
		y0, y1 := s.y(b.from), s.y(b.to)
		text := format.Tick(b.value)
		fmt.Fprintf(w, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="%g" fill="%s"%s><title>%s</title></rect>`,
			x, math.Min(y0, y1), bw, math.Abs(y1-y0), math.Min(3, math.Round(bw*5)/10), cmp.Or(c.marks[i], b.color), c.st.at(i), html.EscapeString(c.labels[i]+" "+format.Full(b.value)))
		if float64(len([]rune(text)))*charW <= step {
			fmt.Fprintf(w, `<text x="%.1f" y="%.1f" text-anchor="middle" font-size="12" style="%s">%s</text>`, x+bw/2, math.Min(y0, y1)-5, haloText, html.EscapeString(text))
		}
	}
	drawRefLines(w, c.refs, func(r refLine) float64 { return s.y(r.value) }, c.look)
	return f, nil
}
