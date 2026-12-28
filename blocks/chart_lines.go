package blocks

import (
	"cmp"
	"errors"
	"fmt"
	"html"
	"math"
	"slices"
	"strings"

	"github.com/ornadoc/ornadoc/core"
	"github.com/ornadoc/ornadoc/data"
)

// refLine is a horizontal line across the plot: a fixed marker from
// lines:"Target: 50" or a computed one from stats:"average, median".
type refLine struct {
	name   string
	text   string // the value as written after the name, never shortened
	value  float64
	color  string // "" = the text color
	right  bool   // measured on the right axis
	marker bool   // from lines: (dashed), else a stat (dotted)
}

// stroke returns the color and the dashes of the line.
func (r refLine) stroke() (color, dash string) {
	color, dash = html.EscapeString(cmp.Or(r.color, "currentColor")), "2 5"
	if r.marker {
		dash = "7 5"
	}
	return color, dash
}

// refStyle is the look of reference lines: line-color (marker lines),
// label-color and label-position (all labels).
type refStyle struct{ line, label, pos string }

func refLook(attrs map[string]string) (refStyle, error) {
	st := refStyle{pos: attrs["label-position"]}
	for _, f := range []struct {
		key string
		dst *string
	}{{"line-color", &st.line}, {"label-color", &st.label}} {
		if v := attrs[f.key]; v != "" {
			css, err := core.CSSValue(v)
			if err != nil {
				return st, fmt.Errorf("chart %s: %w", f.key, err)
			}
			*f.dst = css
		}
	}
	switch st.pos {
	case "", "right", "left", "center":
	default:
		return st, fmt.Errorf("chart label-position: %q (use left, center or right)", st.pos)
	}
	return st, nil
}

// refLines reads the lines: and stats: options. Stats are drawn per series in
// its color; stacked charts use the per-label totals, scatter charts the y values.
func (c *chart) refLines(lines, stats string) ([]refLine, error) {
	switch c.kind {
	case "pie", "donut", "funnel", "heatmap":
		if lines+stats != "" {
			return nil, fmt.Errorf("chart lines and stats do not work on %s charts", c.kind)
		}
	case "waterfall":
		if stats != "" {
			return nil, errors.New("chart stats do not work on waterfall charts")
		}
	}
	var out []refLine
	for _, l := range splitList(lines) {
		label, v, ok := strings.Cut(l, ":")
		if !ok {
			return nil, fmt.Errorf("chart lines: write `Label: value`, got %q", l)
		}
		x, err := data.ParseNum(v)
		if err != nil {
			return nil, fmt.Errorf("chart lines: %w", err)
		}
		out = append(out, refLine{name: strings.TrimSpace(label), text: c.format.Marker(x), value: x, color: c.look.line, marker: true})
	}
	groups := c.statGroups()
	for _, st := range splitList(stats) {
		st = strings.ToLower(st)
		if st == "avg" {
			st = "average"
		}
		if !slices.Contains([]string{"average", "median", "min", "max"}, st) {
			return nil, fmt.Errorf("chart stats: unknown %q (use average, median, min, max)", st)
		}
		for _, g := range groups {
			if len(g.values) == 0 {
				continue
			}
			x, err := data.Aggregate(st, g.values)
			if err != nil {
				return nil, err
			}
			name, format := strings.ToUpper(st[:1])+st[1:], c.format
			if len(groups) > 1 {
				name = g.name + " " + st
			}
			if g.right {
				format = c.rightFormat
			}
			out = append(out, refLine{name: name, text: format.Round(x), value: x, color: g.color, right: g.right})
		}
	}
	return out, nil
}

// statGroup is a list of values that stats are computed over.
type statGroup struct {
	name, color string
	values      []float64
	right       bool
}

func (c *chart) statGroups() []statGroup {
	var out []statGroup
	totals := slices.Repeat([]float64{data.Blank}, len(c.labels)) // a label without data is not a 0
	for i, s := range c.series {
		if c.stacked && !s.line {
			for i, v := range s.values {
				if math.IsNaN(totals[i]) {
					totals[i] = v
				} else if !math.IsNaN(v) {
					totals[i] = data.Add(totals[i], v)
				}
			}
			continue
		}
		g := statGroup{name: s.name, color: color(c.colors, i), values: numbers(s.values), right: s.right}
		for _, p := range s.points {
			g.values = append(g.values, p[1])
		}
		out = append(out, g)
	}
	if c.stacked {
		out = append([]statGroup{{name: "Total", color: c.colors[0], values: numbers(totals)}}, out...)
	}
	return out
}

func splitList(s string) []string {
	var out []string
	for p := range strings.SplitSeq(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// widen stretches the value range of an axis so its reference lines are on the plot.
func widen(lo, hi float64, refs []refLine, right bool) (float64, float64) {
	for _, r := range refs {
		if r.right != right {
			continue
		}
		lo, hi = math.Min(lo, r.value), math.Max(hi, r.value)
	}
	return lo, hi
}

// drawRefLines draws the lines, then their labels at the right end: top to
// bottom, pushed apart so close lines keep readable labels, with a halo in the
// background color so they read over bars.
func drawRefLines(w *strings.Builder, refs []refLine, height func(refLine) float64, look refStyle) {
	x, anchor := chartW-padR-2, "end"
	switch look.pos {
	case "left":
		x, anchor = padL+2, "start"
	case "center":
		x, anchor = (padL+chartW-padR)/2, "middle"
	}
	fill := ""
	if look.label != "" {
		fill = "fill:" + html.EscapeString(look.label) + ";"
	}
	sorted := slices.Clone(refs)
	slices.SortStableFunc(sorted, func(a, b refLine) int { return cmp.Compare(height(a), height(b)) })
	var labels strings.Builder
	prev := math.Inf(-1)
	for _, r := range sorted {
		stroke, dash := r.stroke()
		y := height(r)
		ly := math.Max(y-6, prev+14)
		prev = ly
		fmt.Fprintf(w, `<line class="orna-ref" x1="%g" x2="%g" y1="%.1f" y2="%.1f" stroke="%s" stroke-width="2" stroke-dasharray="%s" stroke-linecap="round"><title>%s</title></line>`,
			padL, chartW-padR, y, y, stroke, dash, html.EscapeString(r.name+" "+r.text))
		fmt.Fprintf(&labels, `<text x="%g" y="%.1f" text-anchor="%s" font-size="11" font-weight="600" style="%s">%s</text>`,
			x, ly, anchor, fill+haloText, fitText(r.name, int(math.Floor((chartW-padL-padR)/15)), " "+r.text)) // 15: a bold character at the 24px phone size
	}
	w.WriteString(labels.String())
}
