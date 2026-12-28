package blocks

import (
	"cmp"
	"errors"
	"fmt"
	"html"
	"math"
	"strings"

	"github.com/ornadoc/ornadoc/data"
)

// percent writes how much of the whole a part is, rounded like all results.
func percent(part, whole float64) string {
	return data.Percent.Round(part / whole * 100)
}

// drawFunnel draws the steps of a process as centered bars, with how much of the first step is left.
func (c *chart) drawFunnel(w *strings.Builder) (frame, error) {
	const row, thick = 42.0, 34.0
	vals := zeroBlanks(c.series[0].values)
	texts := make([]string, len(vals))
	top, longest := 0.0, 0
	for i, v := range vals {
		if v < 0 {
			return frame{}, errors.New("funnel charts need non-negative values")
		}
		top = math.Max(top, v)
		texts[i] = c.format.Tick(v)
		if i > 0 && vals[0] > 0 {
			texts[i] += " (" + percent(v, vals[0]) + ")"
		}
		longest = max(longest, len([]rune(texts[i])))
	}
	left, chars := labelRoom(c.labels)
	right := chartW - float64(longest)*charW - 26
	for i, v := range vals {
		y := padT + row*float64(i)
		rowLabel(w, c.labels[i], left, y+thick/2, chars)
		bw := 0.0
		if top > 0 {
			bw = (right - left) * v / top
		}
		fmt.Fprintf(w, `<rect x="%.1f" y="%.1f" width="%.1f" height="%g" rx="3" fill="%s"%s><title>%s</title></rect>`,
			(left+right-bw)/2, y, bw, thick, cmp.Or(c.marks[i], c.colors[0]), c.st.at(i), html.EscapeString(c.labels[i]+" "+c.format.Full(v)))
		fmt.Fprintf(w, `<text x="%g" y="%.1f" font-size="12">%s</text>`, right+10, y+thick/2+4, html.EscapeString(texts[i]))
	}
	return frame{height: padT + row*float64(len(vals)) + 6}, nil
}

// drawHeatmap draws a row of cells for each series: the higher the value, the stronger the color.
func (c *chart) drawHeatmap(w *strings.Builder) frame {
	const row = 34.0
	names := make([]string, len(c.series))
	lo, hi := math.Inf(1), math.Inf(-1)
	for i, s := range c.series {
		names[i] = s.name
		for _, v := range numbers(s.values) {
			lo, hi = math.Min(lo, v), math.Max(hi, v)
		}
	}
	strength := func(v float64) float64 {
		if hi == lo {
			return 1
		}
		return (v - lo) / (hi - lo)
	}
	opacity := func(t float64) float64 { return .12 + .88*t }
	left, chars := labelRoom(names)
	cw := (chartW - left - 10) / float64(len(c.labels))
	for si, s := range c.series {
		y := padT + row*float64(si)
		rowLabel(w, s.name, left, y+row/2, chars)
		for i, v := range s.values {
			if math.IsNaN(v) {
				continue
			}
			x, t, text := left+cw*float64(i), strength(v), c.format.Tick(v)
			fmt.Fprintf(w, `<rect x="%.1f" y="%.1f" width="%.1f" height="%g" rx="2" fill="%s" fill-opacity="%.2f"%s><title>%s</title></rect>`,
				x, y, cw-math.Min(2, cw/4), row-2, c.colors[0], opacity(t), c.st.at(i), html.EscapeString(strings.TrimSpace(s.name+", "+c.labels[i]+": "+c.format.Full(v))))
			if float64(len([]rune(text)))*charW+4 <= cw {
				ink := ""
				if t > .75 { // below it, white is hard to read on the paler shades
					ink = ` style="fill:#fff"`
				}
				fmt.Fprintf(w, `<text x="%.1f" y="%.1f" text-anchor="middle" font-size="12"%s>%s</text>`, x+cw/2-1, y+row/2+3, ink, html.EscapeString(text))
			}
		}
	}
	bottom := padT + row*float64(len(c.series))
	every := labelEvery(c.labels, cw)
	for i, l := range c.labels {
		if i%every == 0 {
			fmt.Fprintf(w, `<text x="%.1f" y="%.1f" text-anchor="middle" font-size="12">%s</text>`, left+cw*(float64(i)+.5), bottom+16, fitText(l, int((cw*float64(every)-8)/charW)))
		}
	}
	// The scale: from the lowest to the highest value.
	low, high := c.format.Tick(lo), c.format.Tick(hi)
	x := chartW - 10 - float64(len([]rune(high)))*charW
	fmt.Fprintf(w, `<text x="%.1f" y="%.1f" font-size="11">%s</text>`, x, bottom+44, html.EscapeString(high))
	for i := range 5 {
		fmt.Fprintf(w, `<rect x="%.1f" y="%.1f" width="16" height="12" fill="%s" fill-opacity="%.2f"/>`, x-88+16*float64(i), bottom+34, c.colors[0], opacity(float64(i)/4))
	}
	fmt.Fprintf(w, `<text x="%.1f" y="%.1f" text-anchor="end" font-size="11">%s</text>`, x-94, bottom+44, html.EscapeString(low))
	return frame{height: bottom + 54}
}
