package blocks

import (
	"cmp"
	"fmt"
	"html"
	"math"
	"strings"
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

// yRange returns the value range to plot; stacked charts sum per label.
func yRange(d chartData, stacked bool) (float64, float64, error) {
	lo, hi := 0.0, 0.0
	for i := range d.labels {
		sum := 0.0
		for _, s := range d.series {
			v := s.values[i]
			if stacked && v < 0 {
				return 0, 0, fmt.Errorf("stacked charts need non-negative values")
			}
			sum += v
			lo, hi = math.Min(lo, v), math.Max(hi, v)
		}
		if stacked {
			hi = math.Max(hi, sum)
		}
	}
	return lo, hi, nil
}

// drawGrid returns how far its longest label would stick out on the left at the
// phone size (18px, a digit is about 11.5 wide); the drawing is widened by that.
func drawGrid(w *strings.Builder, s scale) float64 {
	longest := 0
	for _, v := range s.ticks() {
		op := ".35"
		if math.Abs(v) < s.step/1e6 {
			op = ".8" // zero line
		}
		fmt.Fprintf(w, `<line x1="%g" x2="%g" y1="%.1f" y2="%.1f" stroke="#94a3b8" stroke-opacity="%s"/>`, padL, chartW-padR, s.y(v), s.y(v), op)
		label := num(math.Round(v*1e9) / 1e9)
		longest = max(longest, len(label))
		fmt.Fprintf(w, `<text x="%g" y="%.1f" text-anchor="end" font-size="11" opacity=".7">%s</text>`, padL-8, s.y(v)+4, label)
	}
	return max(0, float64(longest)*11.5-(padL-8))
}

// drawCategory draws bar, line and area charts over labelled categories.
func drawCategory(w *strings.Builder, d chartData, colors []string, kind string, stacked bool, refs []refLine, look refStyle, st stagger) (float64, error) {
	lo, hi, err := yRange(d, stacked)
	if err != nil {
		return 0, err
	}
	s := niceScale(widen(lo, hi, refs))
	extra := drawGrid(w, s)
	step := (chartW - padL - padR) / float64(len(d.labels))
	every := labelEvery(d.labels, step)
	for i, l := range d.labels {
		if i%every != 0 {
			continue
		}
		x := padL + step*(float64(i)+.5)
		room := math.Min(step*float64(every), 2*math.Min(x-4, chartW-4-x)) // centered, so the edges count twice
		fmt.Fprintf(w, `<text x="%.1f" y="%g" text-anchor="middle" font-size="12">%s</text>`, x, chartH-padB+18, fitText(l, int((room-8)/charW)))
	}
	base := make([]float64, len(d.labels)) // running totals when stacked
	for si, sr := range d.series {
		c := color(colors, si)
		pts := make([]string, len(sr.values))
		for i, v := range sr.values {
			top := v
			if stacked {
				top = base[i] + v
			}
			cx := padL + step*(float64(i)+.5)
			switch kind {
			case "bar":
				bw := step * .75 / float64(len(d.series))
				x := padL + step*float64(i) + step*.125 + bw*float64(si)
				from := 0.0
				if stacked {
					bw, x, from = step*.6, padL+step*float64(i)+step*.2, base[i]
				}
				y0, y1 := s.y(from), s.y(top)
				bw -= math.Min(2, bw/4) // the gap between bars, which must not eat a thin bar
				fmt.Fprintf(w, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="%g" fill="%s"%s><title>%s</title></rect>`,
					x, math.Min(y0, y1), bw, math.Abs(y1-y0), math.Min(3, math.Round(bw*5)/10), cmp.Or(d.marks[i], c), st.at(i), html.EscapeString(strings.TrimSpace(sr.name+" "+num(v))))
			default:
				pts[i] = fmt.Sprintf("%.1f,%.1f", cx, s.y(top))
			}
		}
		if kind != "bar" {
			if kind == "area" {
				floor := make([]string, len(sr.values))
				for i := range sr.values {
					b := math.Max(s.lo, 0)
					if stacked {
						b = base[i]
					}
					floor[len(sr.values)-1-i] = fmt.Sprintf("%.1f,%.1f", padL+step*(float64(i)+.5), s.y(b))
				}
				fmt.Fprintf(w, `<polygon points="%s %s" fill="%s" fill-opacity=".25"%s/>`, strings.Join(pts, " "), strings.Join(floor, " "), c, st.at(len(pts)-1))
			}
			sw, dots := 3.0, step >= 12 // markers only while they stay apart
			if !dots {
				sw = 1.5
			}
			line := ""
			if st {
				line = ` class="orna-line" pathLength="1"`
			}
			fmt.Fprintf(w, `<polyline points="%s" fill="none" stroke="%s" stroke-width="%g" stroke-linejoin="round"%s/>`, strings.Join(pts, " "), c, sw, line)
			for i, p := range pts {
				if !dots && d.marks[i] == "" {
					continue
				}
				xy := strings.Split(p, ",")
				fmt.Fprintf(w, `<circle cx="%s" cy="%s" r="4" fill="%s"%s/>`, xy[0], xy[1], cmp.Or(d.marks[i], c), st.at(i))
			}
		}
		if stacked {
			for i, v := range sr.values {
				base[i] += v
			}
		}
	}
	drawRefLines(w, refs, s, look)
	return extra, nil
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
	ylo, yhi = widen(math.Min(ylo, 0), yhi, refs)
	xs, ys := niceScale(xlo, xhi), niceScale(ylo, yhi)
	extra := drawGrid(w, ys)
	for _, v := range xs.ticks() {
		fmt.Fprintf(w, `<text x="%.1f" y="%g" text-anchor="middle" font-size="11" opacity=".7">%s</text>`, xs.x(v), chartH-padB+18, num(math.Round(v*1e9)/1e9))
	}
	for si, sr := range d.series {
		for i, p := range sr.points {
			fmt.Fprintf(w, `<circle cx="%.1f" cy="%.1f" r="5" fill="%s" fill-opacity=".8"%s><title>%s</title></circle>`,
				xs.x(p[0]), ys.y(p[1]), color(colors, si), st.at(i), html.EscapeString(fmt.Sprintf("%s (%s, %s)", sr.name, num(p[0]), num(p[1]))))
		}
	}
	drawRefLines(w, refs, ys, look)
	return extra
}

func drawSeriesLegend(w *strings.Builder, d chartData, colors []string) {
	if len(d.series) < 2 {
		return
	}
	x, room := padL, chartW-padL-10
	for _, s := range d.series {
		room -= 34 + float64(len([]rune(s.name)))*11
	}
	longest := 1 << 30
	if room < 0 { // names share the row equally
		longest = max(1, int(((chartW-padL-10)/float64(len(d.series))-34)/11))
	}
	for i, s := range d.series {
		name := []rune(s.name)
		fmt.Fprintf(w, `<rect x="%.1f" y="%g" width="12" height="12" rx="2" fill="%s"/><text x="%.1f" y="%g" font-size="12">%s</text>`,
			x, chartH-22, color(colors, i), x+17, chartH-12, fitText(s.name, longest))
		x += 34 + float64(min(len(name), longest))*11 // room for the larger phone font too
	}
}
