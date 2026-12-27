package blocks

import (
	"cmp"
	"errors"
	"fmt"
	"html"
	"math"
	"slices"
	"strings"

	"github.com/ornadoc/ornadoc/data"
)

// scale maps values to the plot's y (or x) pixels with readable ticks.
type scale struct{ lo, hi, step float64 }

// niceScale covers [lo, hi] (always including 0 for bars) with ~4 round steps.
func niceScale(lo, hi float64) scale {
	if hi == lo {
		hi = lo + math.Max(1, math.Abs(lo)*1e-9) // +1 is lost on huge numbers
	}
	raw := (hi - lo) / 4
	exp := math.Pow(10, math.Floor(math.Log10(raw)))
	step := 10 * exp
	for _, f := range []float64{1, 2, 2.5, 5, 10} {
		if f*exp >= raw {
			step = f * exp
			break
		}
	}
	return scale{math.Floor(lo/step) * step, math.Ceil(hi/step) * step, step}
}

// ticks lists the axis values. It counts steps: adding a step to a huge number
// can leave it unchanged, and a loop on the value would never end.
func (s scale) ticks() []float64 {
	n := math.Round((s.hi - s.lo) / s.step)
	if !(n >= 0 && n <= 20) { // NaN or infinite range; niceScale gives about 4
		return nil
	}
	out := make([]float64, 0, int(n)+1)
	for i := range int(n) + 1 {
		out = append(out, s.lo+float64(i)*s.step)
	}
	return out
}

func (s scale) y(v float64) float64 {
	return chartH - padB - (v-s.lo)/(s.hi-s.lo)*(chartH-padT-padB)
}

func (s scale) x(v float64) float64 {
	return padL + (v-s.lo)/(s.hi-s.lo)*(chartW-padL-padR)
}

// axisRange returns the value range of the left or the right axis; stacked bars and areas sum per label.
func (c *chart) axisRange(right bool) (lo, hi float64, err error) {
	for i := range c.labels {
		sum := 0.0
		for _, s := range c.series {
			v := s.values[i]
			if s.right != right || math.IsNaN(v) {
				continue
			}
			lo, hi = math.Min(lo, v), math.Max(hi, v)
			if !c.stacked || s.line {
				continue
			}
			if v < 0 {
				return 0, 0, errors.New("stacked charts need non-negative values")
			}
			sum += v
			hi = math.Max(hi, sum)
		}
	}
	return lo, hi, nil
}

// scales returns the left and the right axis, and whether there is a right one.
// Then both have their zero at the same height, and the same grid lines.
func (c *chart) scales() (left, right scale, two bool, err error) {
	lo, hi, err := c.axisRange(false)
	if err != nil {
		return left, right, false, err
	}
	left = niceScale(widen(lo, hi, c.refs, false))
	if !slices.ContainsFunc(c.series, func(s series) bool { return s.right }) {
		return left, right, false, nil
	}
	lo, hi, _ = c.axisRange(true) // nothing is stacked at the right
	right = niceScale(widen(lo, hi, c.refs, true))
	down := math.Max(math.Round(-left.lo/left.step), math.Round(-right.lo/right.step))
	up := math.Max(math.Round(left.hi/left.step), math.Round(right.hi/right.step))
	for _, s := range []*scale{&left, &right} {
		s.lo, s.hi = -down*s.step, up*s.step
	}
	return left, right, true, nil
}

// tidy drops the noise of adding up steps.
func tidy(v float64) float64 { return math.Round(v*1e9) / 1e9 }

// drawGrid returns how far its longest label would stick out on the left at the
// phone size (18px, a digit is about 11.5 wide); the drawing is widened by that.
func drawGrid(w *strings.Builder, s scale, f data.Format) float64 {
	longest := 0
	for _, v := range s.ticks() {
		op := ".35"
		if math.Abs(v) < s.step/1e6 {
			op = ".8" // zero line
		}
		fmt.Fprintf(w, `<line x1="%g" x2="%g" y1="%.1f" y2="%.1f" stroke="#94a3b8" stroke-opacity="%s"/>`, padL, chartW-padR, s.y(v), s.y(v), op)
		label := f.Tick(tidy(v))
		longest = max(longest, len([]rune(label)))
		fmt.Fprintf(w, `<text x="%g" y="%.1f" text-anchor="end" font-size="11" opacity=".7">%s</text>`, padL-8, s.y(v)+4, html.EscapeString(label))
	}
	return max(0, float64(longest)*11.5-(padL-8))
}

// drawRightAxis writes the values of the right axis and returns the room they need past the edge.
func drawRightAxis(w *strings.Builder, s scale, f data.Format) float64 {
	longest := 0
	for _, v := range s.ticks() {
		label := f.Tick(tidy(v))
		longest = max(longest, len([]rune(label)))
		fmt.Fprintf(w, `<text x="%g" y="%.1f" font-size="11" opacity=".7">%s</text>`, chartW-padR+8, s.y(v)+4, html.EscapeString(label))
	}
	return max(0, float64(longest)*wideW+12-padR)
}

// drawXLabels writes the labels under the plot, as many as fit.
func drawXLabels(w *strings.Builder, labels []string, step float64) {
	every := labelEvery(labels, step)
	for i, l := range labels {
		if i%every != 0 {
			continue
		}
		x := padL + step*(float64(i)+.5)
		room := math.Min(step*float64(every), 2*math.Min(x-4, chartW-4-x)) // centered, so the edges count twice
		fmt.Fprintf(w, `<text x="%.1f" y="%g" text-anchor="middle" font-size="12">%s</text>`, x, chartH-padB+18, fitText(l, int((room-8)/charW)))
	}
}

// drawCategory draws bar, line and area charts over labelled categories.
func (c *chart) drawCategory(w *strings.Builder) (frame, error) {
	left, right, two, err := c.scales()
	if err != nil {
		return frame{}, err
	}
	f := frame{left: drawGrid(w, left, c.format), height: chartH}
	if two {
		f.right = drawRightAxis(w, right, c.rightFormat)
	}
	step := (chartW - padL - padR) / float64(len(c.labels))
	drawXLabels(w, c.shown, step)
	bars := 0
	for _, sr := range c.series {
		if !sr.line {
			bars++
		}
	}
	base := make([]float64, len(c.labels)) // running totals when stacked
	bar := 0
	var lines strings.Builder // over the bars
	for si, sr := range c.series {
		s, format := left, c.format
		if sr.right {
			s, format = right, c.rightFormat
		}
		fill := color(c.colors, si)
		stacked := c.stacked && !sr.line
		if c.kind == "bar" && !sr.line {
			c.drawBars(w, sr, s, step, bar, bars, base, fill)
			bar++
		} else {
			c.drawSeries(&lines, sr, s, step, base, stacked, fill)
			if c.kind == "bar" { // the points of a line on a line chart have the axis and the grid
				c.drawTips(&lines, sr, s, step, format)
			}
		}
		if stacked {
			for i, v := range zeroBlanks(sr.values) {
				base[i] += v
			}
		}
	}
	w.WriteString(lines.String())
	drawRefLines(w, c.refs, func(r refLine) float64 {
		if r.right {
			return right.y(r.value)
		}
		return left.y(r.value)
	}, c.look)
	return f, nil
}

// drawBars draws a series of bars: number bar of bars side by side, or on top of base when stacked.
func (c *chart) drawBars(w *strings.Builder, sr series, s scale, step float64, bar, bars int, base []float64, fill string) {
	for i, v := range sr.values {
		if math.IsNaN(v) {
			continue
		}
		bw := step * .75 / float64(bars)
		x := padL + step*float64(i) + step*.125 + bw*float64(bar)
		from := 0.0
		if c.stacked {
			bw, x, from = step*.6, padL+step*float64(i)+step*.2, base[i]
		}
		y0, y1 := s.y(from), s.y(from+v)
		bw -= math.Min(2, bw/4) // the gap between bars, which must not eat a thin bar
		fmt.Fprintf(w, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="%g" fill="%s"%s><title>%s</title></rect>`,
			x, math.Min(y0, y1), bw, math.Abs(y1-y0), math.Min(3, math.Round(bw*5)/10), cmp.Or(c.marks[i], fill), c.st.at(i), html.EscapeString(strings.TrimSpace(sr.name+" "+c.format.Full(v))))
	}
}

// drawSeries draws a series as a line or an area.
func (c *chart) drawSeries(w *strings.Builder, sr series, s scale, step float64, base []float64, stacked bool, stroke string) {
	values := sr.values
	if stacked {
		values = zeroBlanks(values)
	}
	pts, floor := make([]string, len(values)), make([]string, len(values)) // "" at blanks
	for i, v := range values {
		if math.IsNaN(v) {
			continue
		}
		bottom := math.Max(s.lo, 0)
		if stacked {
			bottom = base[i]
			v += base[i]
		}
		cx := padL + step*(float64(i)+.5)
		pts[i], floor[i] = fmt.Sprintf("%.1f,%.1f", cx, s.y(v)), fmt.Sprintf("%.1f,%.1f", cx, s.y(bottom))
	}
	if c.kind != "area" {
		floor = nil
	}
	drawLine(w, pts, floor, stroke, c.marks, step >= 12, c.st) // markers only while they stay apart
}

// drawTips puts the value of each point of a line over bars in a tooltip.
func (c *chart) drawTips(w *strings.Builder, sr series, s scale, step float64, format data.Format) {
	for i, v := range sr.values {
		if !math.IsNaN(v) {
			fmt.Fprintf(w, `<circle cx="%.1f" cy="%.1f" r="9" fill="transparent"><title>%s</title></circle>`, padL+step*(float64(i)+.5), s.y(v), html.EscapeString(sr.name+" "+format.Full(v)))
		}
	}
}

// drawLine draws the line of a series, and its area down to floor if it has
// one, in a piece for each run of points: "" is a blank, where the line breaks.
func drawLine(w *strings.Builder, pts, floor []string, c string, marks map[int]string, dots bool, st stagger) {
	sw, line := 3.0, ""
	if !dots {
		sw = 1.5
	}
	if st {
		line = ` class="orna-line" pathLength="1"`
	}
	alone := map[int]bool{} // points between two blanks, which have no line to show them
	for from := 0; from < len(pts); from++ {
		if pts[from] == "" {
			continue
		}
		to := from
		for to < len(pts) && pts[to] != "" {
			to++
		}
		if floor != nil {
			under := slices.Clone(floor[from:to])
			slices.Reverse(under)
			fmt.Fprintf(w, `<polygon points="%s %s" fill="%s" fill-opacity=".25"%s/>`, strings.Join(pts[from:to], " "), strings.Join(under, " "), c, st.at(to-1))
		}
		fmt.Fprintf(w, `<polyline points="%s" fill="none" stroke="%s" stroke-width="%g" stroke-linejoin="round"%s/>`, strings.Join(pts[from:to], " "), c, sw, line)
		alone[from] = to == from+1
		from = to
	}
	for i, p := range pts {
		if p == "" || !dots && marks[i] == "" && !alone[i] {
			continue
		}
		x, y, _ := strings.Cut(p, ",")
		fmt.Fprintf(w, `<circle cx="%s" cy="%s" r="4" fill="%s"%s/>`, x, y, cmp.Or(marks[i], c), st.at(i))
	}
}

// charW is the width of a character of chart text at its phone size (18px),
// so labels that fit on a phone fit everywhere.
const charW = 10.0

// labelEvery returns n so that drawing every nth x label keeps them from
// overlapping, once labels longer than 8 characters are shortened.
func labelEvery(labels []string, step float64) int {
	longest := 0
	for _, l := range labels {
		longest = max(longest, min(8, len([]rune(l))))
	}
	return max(1, int(math.Ceil((float64(longest)*charW+8)/step)))
}

// fitText escapes s, shortened to n characters with "…" if longer; a shortened
// text keeps the whole one as its tooltip. keep is a suffix that is never cut.
func fitText(s string, n int, keep ...string) string {
	tail := strings.Join(keep, "")
	r := []rune(s)
	if len(r)+len([]rune(tail)) <= n {
		return html.EscapeString(s + tail)
	}
	short := string(r[:max(0, min(len(r), n-len([]rune(tail))-1))]) + "…" + tail
	return html.EscapeString(short) + "<title>" + html.EscapeString(s+tail) + "</title>"
}

func drawScatter(w *strings.Builder, d chartData, colors []string, refs []refLine, look refStyle, st stagger) float64 {
	xlo, xhi, ylo, yhi := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
	for _, sr := range d.series {
		for _, p := range sr.points {
			xlo, xhi = math.Min(xlo, p[0]), math.Max(xhi, p[0])
			ylo, yhi = math.Min(ylo, p[1]), math.Max(yhi, p[1])
		}
	}
	if math.IsInf(xlo, 0) {
		return 0
	}
	ylo, yhi = widen(math.Min(ylo, 0), yhi, refs, false)
	xs, ys := niceScale(xlo, xhi), niceScale(ylo, yhi)
	extra := drawGrid(w, ys, d.format)
	for _, v := range xs.ticks() {
		fmt.Fprintf(w, `<text x="%.1f" y="%g" text-anchor="middle" font-size="11" opacity=".7">%s</text>`, xs.x(v), chartH-padB+18, data.Num(tidy(v)))
	}
	for si, sr := range d.series {
		for i, p := range sr.points {
			fmt.Fprintf(w, `<circle cx="%.1f" cy="%.1f" r="5" fill="%s" fill-opacity=".8"%s><title>%s</title></circle>`,
				xs.x(p[0]), ys.y(p[1]), color(colors, si), st.at(i), html.EscapeString(fmt.Sprintf("%s (%s, %s)", sr.name, data.Num(p[0]), d.format.Full(p[1]))))
		}
	}
	drawRefLines(w, refs, func(r refLine) float64 { return ys.y(r.value) }, look)
	return extra
}

// drawSeriesLegend names the series in the last row of a drawing of this height.
func drawSeriesLegend(w *strings.Builder, d chartData, colors []string, height float64) {
	if len(d.series) < 2 {
		return
	}
	x, room := padL, chartW-padL-10
	for _, s := range d.series {
		room -= 34 + float64(len([]rune(s.title())))*11
	}
	longest := 1 << 30
	if room < 0 { // names share the row equally
		longest = max(1, int(((chartW-padL-10)/float64(len(d.series))-34)/11))
	}
	for i, s := range d.series {
		name := []rune(s.title())
		fmt.Fprintf(w, `<rect x="%.1f" y="%g" width="12" height="12" rx="2" fill="%s"/><text x="%.1f" y="%g" font-size="12">%s</text>`,
			x, height-22, color(colors, i), x+17, height-12, fitText(s.title(), longest))
		x += 34 + float64(min(len(name), longest))*11 // room for the larger phone font too
	}
}
