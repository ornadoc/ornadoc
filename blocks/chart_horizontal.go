package blocks

import (
	"cmp"
	"fmt"
	"html"
	"math"
	"strings"
)

// haloText is text that reads over bars: outlined in the background color.
const haloText = `paint-order:stroke;stroke:var(--page-bg);stroke-width:4px;stroke-linejoin:round`

// wideW is charW for text that must not be cut at an edge: capitals and % are wider.
const wideW = 12.5

// refRow is the height of a line's label at the phone size.
const refRow = 28.0

// labelRoom is the width of a column of labels at the left, and how many characters fit in it.
func labelRoom(labels []string) (width float64, chars int) {
	longest := 1
	for _, l := range labels {
		longest = max(longest, len([]rune(l)))
	}
	chars = min(longest, 20)
	return float64(chars)*wideW + 16, chars
}

func rowLabel(w *strings.Builder, label string, right, middle float64, chars int) {
	fmt.Fprintf(w, `<text x="%g" y="%.1f" text-anchor="end" font-size="12">%s</text>`, right-10, middle+4, fitText(label, chars))
}

// drawHorizontal draws a bar chart on its side: a row for each label, so long
// names fit and the drawing grows with them.
func (c *chart) drawHorizontal(w *strings.Builder) (frame, error) {
	lo, hi, err := c.axisRange(false)
	if err != nil {
		return frame{}, err
	}
	s := niceScale(widen(lo, hi, c.refs, false))
	left, chars := labelRoom(c.labels)
	ticks, longest := s.ticks(), 0
	for _, v := range ticks {
		longest = max(longest, len([]rune(c.format.Tick(tidy(v)))))
	}
	right := chartW - math.Max(20, float64(longest)*11.5/2) // the last tick label is centered on the edge
	x := func(v float64) float64 { return left + (v-s.lo)/(s.hi-s.lo)*(right-left) }

	thick, bars := 18.0, len(c.series)
	if c.stacked {
		thick, bars = 24, 1
	}
	row := thick*float64(bars) + 14
	top := padT + refRow*float64(len(c.refs))
	bottom := top + row*float64(len(c.labels))
	every := 1
	if n := len(ticks); n > 1 {
		every = max(1, int(math.Ceil((float64(longest)*11.5+8)/((right-left)/float64(n-1)))))
	}
	for i, v := range ticks {
		op := ".35"
		if math.Abs(v) < s.step/1e6 {
			op = ".8" // zero line
		}
		fmt.Fprintf(w, `<line x1="%.1f" x2="%.1f" y1="%g" y2="%g" stroke="#94a3b8" stroke-opacity="%s"/>`, x(v), x(v), top, bottom, op)
		if i%every == 0 {
			fmt.Fprintf(w, `<text x="%.1f" y="%g" text-anchor="middle" font-size="11" opacity=".7">%s</text>`, x(v), bottom+18, html.EscapeString(c.format.Tick(tidy(v))))
		}
	}
	for i, l := range c.labels {
		y := top + row*float64(i)
		rowLabel(w, l, left, y+row/2, chars)
		base := 0.0
		for si, sr := range c.series {
			v := sr.values[i]
			if math.IsNaN(v) {
				continue
			}
			from, at := 0.0, y+7+thick*float64(si)
			if c.stacked {
				from, at = base, y+7
				base += v
			}
			x0, x1 := x(from), x(from+v)
			fmt.Fprintf(w, `<rect x="%.1f" y="%.1f" width="%.1f" height="%g" rx="3" fill="%s"%s><title>%s</title></rect>`,
				math.Min(x0, x1), at, math.Abs(x1-x0), thick-2, cmp.Or(c.marks[i], color(c.colors, si)), c.st.at(i),
				html.EscapeString(strings.TrimSpace(sr.name+" "+c.format.Full(v))))
		}
	}
	c.drawRefColumns(w, x, bottom)
	return frame{height: bottom + 30}, nil
}

// drawRefColumns draws lines: and stats: as upright lines, each with its label on a row of its own above the bars.
func (c *chart) drawRefColumns(w *strings.Builder, x func(float64) float64, bottom float64) {
	style := haloText
	if c.look.label != "" {
		style = "fill:" + html.EscapeString(c.look.label) + ";" + haloText
	}
	for i, r := range c.refs {
		y, at := padT+refRow*float64(i)+18, x(r.value)
		stroke, dash := r.stroke()
		half := math.Min(chartW/2, float64(len([]rune(r.name+r.text))+1)*7.5) // 15 a character at the phone size
		fmt.Fprintf(w, `<line class="orna-ref" x1="%.1f" x2="%.1f" y1="%.1f" y2="%.1f" stroke="%s" stroke-width="2" stroke-dasharray="%s" stroke-linecap="round"><title>%s</title></line>`,
			at, at, y+5, bottom, stroke, dash, html.EscapeString(r.name+" "+r.text))
		fmt.Fprintf(w, `<text x="%.1f" y="%.1f" text-anchor="middle" font-size="11" font-weight="600" style="%s">%s</text>`,
			math.Max(half, math.Min(at, chartW-half)), y, style, fitText(r.name, 42, " "+r.text)) // 42 bold characters at the phone size fill the width
	}
}
