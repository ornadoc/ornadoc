package blocks

import (
	"cmp"
	"fmt"
	"html"
	"math"
	"slices"
	"strings"

	"github.com/ornadoc/ornadoc/core"
)

// refLine is a horizontal line across the plot: a fixed marker from
// lines:"Target: 50" or a computed one from stats:"average, median".
type refLine struct {
	label  string
	value  float64
	color  string // "" = the text color
	marker bool   // from lines: (dashed), else a stat (dotted)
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

var statFuncs = map[string]func([]float64) float64{
	"average": func(v []float64) float64 {
		sum := 0.0
		for _, x := range v {
			sum += x
		}
		return sum / float64(len(v))
	},
	"median": func(v []float64) float64 {
		s := slices.Sorted(slices.Values(v))
		if n := len(s); n%2 == 0 {
			return (s[n/2-1] + s[n/2]) / 2
		}
		return s[len(s)/2]
	},
	"min": func(v []float64) float64 { return minMax(v, math.Min) },
	"max": func(v []float64) float64 { return minMax(v, math.Max) },
}

func minMax(v []float64, pick func(a, b float64) float64) float64 {
	r := v[0]
	for _, x := range v[1:] {
		r = pick(r, x)
	}
	return r
}

// refLines reads the lines: and stats: options. Stats are drawn per series in
// its color; stacked charts use the per-label totals, scatter charts the y values.
func refLines(lines, stats string, d chartData, colors []string, stacked, scatter bool, lineColor string) ([]refLine, error) {
	var out []refLine
	for _, l := range splitList(lines) {
		label, v, ok := strings.Cut(l, ":")
		if !ok {
			return nil, fmt.Errorf("chart lines: write `Label: value`, got %q", l)
		}
		x, err := parseNum(v)
		if err != nil {
			return nil, fmt.Errorf("chart lines: %w", err)
		}
		out = append(out, refLine{strings.TrimSpace(label) + " " + fmtVal(x), x, lineColor, true})
	}
	groups, names := statGroups(d, stacked, scatter)
	for _, st := range splitList(stats) {
		st = strings.ToLower(st)
		if st == "avg" {
			st = "average"
		}
		f := statFuncs[st]
		if f == nil {
			return nil, fmt.Errorf("chart stats: unknown %q (use average, median, min, max)", st)
		}
		for i, g := range groups {
			if len(g) == 0 {
				continue
			}
			x := f(g)
			label := strings.ToUpper(st[:1]) + st[1:]
			if len(groups) > 1 {
				label = names[i] + " " + st
			}
			out = append(out, refLine{label + " " + fmtVal(x), x, color(colors, i), false})
		}
	}
	return out, nil
}

// statGroups returns the value lists that stats are computed over, and their names.
func statGroups(d chartData, stacked, scatter bool) ([][]float64, []string) {
	if stacked {
		totals := make([]float64, len(d.labels))
		for _, s := range d.series {
			for i, v := range s.values {
				totals[i] += v
			}
		}
		return [][]float64{totals}, []string{"Total"}
	}
	groups, names := make([][]float64, len(d.series)), make([]string, len(d.series))
	for i, s := range d.series {
		names[i], groups[i] = s.name, s.values
		if scatter {
			groups[i] = nil
			for _, p := range s.points {
				groups[i] = append(groups[i], p[1])
			}
		}
	}
	return groups, names
}

func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func fmtVal(v float64) string { return num(math.Round(v*100) / 100) }

// widen stretches a value range so every reference line is on the plot.
func widen(lo, hi float64, refs []refLine) (float64, float64) {
	for _, r := range refs {
		lo, hi = math.Min(lo, r.value), math.Max(hi, r.value)
	}
	return lo, hi
}

// drawRefLines draws the lines, then their labels at the right end: top to
// bottom, pushed apart so close lines keep readable labels, with a halo in the
// background color so they read over bars.
func drawRefLines(w *strings.Builder, refs []refLine, s scale, look refStyle) {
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
	slices.SortStableFunc(sorted, func(a, b refLine) int { return cmp.Compare(b.value, a.value) })
	var labels strings.Builder
	prev := math.Inf(-1)
	for _, r := range sorted {
		c, dash := r.color, "2 5"
		if r.marker {
			dash = "7 5"
		}
		if c == "" {
			c = "currentColor"
		}
		cut := strings.LastIndex(r.label, " ") // the label ends in its value, which stays whole
		name, val := r.label[:max(0, cut)], r.label[max(0, cut):]
		y := s.y(r.value)
		ly := math.Max(y-6, prev+14)
		prev = ly
		fmt.Fprintf(w, `<line class="orna-ref" x1="%g" x2="%g" y1="%.1f" y2="%.1f" stroke="%s" stroke-width="2" stroke-dasharray="%s" stroke-linecap="round"><title>%s</title></line>`,
			padL, chartW-padR, y, y, html.EscapeString(c), dash, html.EscapeString(r.label))
		fmt.Fprintf(&labels, `<text x="%g" y="%.1f" text-anchor="%s" font-size="11" font-weight="600" style="%spaint-order:stroke;stroke:var(--page-bg);stroke-width:4px;stroke-linejoin:round">%s</text>`,
			x, ly, anchor, fill, fitText(name, int(math.Floor((chartW-padL-padR)/15)), val)) // 15: a bold character at the 24px phone size
	}
	w.WriteString(labels.String())
}
