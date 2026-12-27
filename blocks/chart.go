package blocks

import (
	"errors"
	"fmt"
	"html"
	"slices"
	"strings"

	"github.com/ornadoc/ornadoc/core"
	"github.com/ornadoc/ornadoc/data"
)

// ::: chart bar|line|area|pie|donut|scatter|waterfall|funnel|heatmap [stacked] [horizontal] title:"..." colors:"#f00,#0f0" src:data.csv
// colors:"#ccc, Q3: #f00" gives one series, bar, point or slice its own color (chart_colors.go).
// lines:"Target: 50, Floor: 10" stats:"average, median, min, max" (stats: not on waterfall),
// styled with line-color, label-color and label-position:left|center|right.
// legend:bottom lists long names in full under the chart (chart_legend.go).
// format:"$0.0a" writes values as $1.2M (chart_format.go).
// Data: `labels: a, b` + `Series: 1, 2` lines, `Label: value` lines, or
// src: a CSV or .xlsx file (first column = labels, header row = series names),
// with where:"Stage = Won", columns:"Month, Revenue", group:sum, sheet: and delimiter: (chart_data.go).
// A blank value is a gap. Bars can carry line-series:"Goal" and right-axis:"Margin" right-format:"0%".
// A waterfall draws changes; total:"Net" names the bars that show the sum so far.
// animate: on a chart also reveals its data in order, over animate-duration (props/animation.go).
// Scatter data: `Series: x y, x y`.
func init() {
	core.Register("chart", core.Directive{Render: renderChart, Options: []string{"title", "colors", "src", "columns", "sheet", "delimiter", "where", "group", "format", "line-series", "right-axis", "right-format", "total", "lines", "stats", "line-color", "label-color", "label-position", "legend"},
		CSS: `.orna-chart{margin:1.5em 0;break-inside:avoid}.orna-chart svg{width:100%;height:auto}.orna-chart{container-type:inline-size}
@container (max-width:520px){.orna-chart text{font-size:18px}.orna-chart text[font-weight]{font-size:24px}}
.orna-chart text{font-family:var(--font);fill:currentColor}
.orna-chart .orna-legend{display:flex;flex-wrap:wrap;justify-content:center;gap:.3em 1.4em;margin:.6em 0 0;padding:0;list-style:none;font-size:.85em;line-height:1.4}
.orna-legend li{display:flex;gap:.5em;margin:0;min-width:0;overflow-wrap:anywhere}.orna-legend i{flex:none;width:.85em;height:.85em;margin-top:.28em;border-radius:2px}
.orna-b{--p:clamp(0,var(--orna-t,1)*(var(--n) + 1) - var(--i),1);opacity:var(--p)}
.orna-chart rect.orna-b{transform:scaleY(var(--p));transform-box:fill-box;transform-origin:bottom}
.orna-chart .orna-h rect.orna-b{transform:scaleX(var(--p));transform-origin:left}
.orna-chart circle.orna-b{transform:scale(var(--p));transform-box:fill-box;transform-origin:center}
.orna-line{stroke-dasharray:1;stroke-dashoffset:calc(1 - clamp(0,(var(--orna-t,1)*(var(--n) + 1) - 1)/(var(--n) - 1),1))}`})
}

var palette = []string{"#4f46e5", "#f59e0b", "#10b981", "#ef4444", "#06b6d4", "#8b5cf6", "#ec4899", "#84cc16"}

const (
	chartW, chartH         = 640.0, 340.0
	padL, padR, padT, padB = 56.0, 20.0, 44.0, 64.0
)

type series struct {
	name   string
	values []float64
	points [][2]float64 // scatter only
	line   bool         // drawn as a line over the bars
	right  bool         // on the axis at the right
}

// title is the name of the series in the legend.
func (s series) title() string {
	if s.right {
		return s.name + " (right axis)"
	}
	return s.name
}

type chartData struct {
	labels []string
	series []series
	marks  map[int]string // label index -> its own color, from colors:"Q3: red"
	format data.Format
}

// parseChart reads the inline data format.
func parseChart(body string, scatter bool) (chartData, error) {
	var d chartData
	for n, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			return d, fmt.Errorf("data line %d: expected `name: values`", n+1)
		}
		k = strings.TrimSpace(k)
		if strings.EqualFold(k, "labels") {
			for l := range strings.SplitSeq(v, ",") {
				d.labels = append(d.labels, strings.TrimSpace(l))
			}
			continue
		}
		s := series{name: k}
		for f := range strings.SplitSeq(v, ",") {
			if scatter {
				xy := strings.Fields(f)
				if len(xy) != 2 {
					return d, fmt.Errorf("data line %d: scatter points are `x y`, got %q", n+1, strings.TrimSpace(f))
				}
				x, err := data.ParseNum(xy[0])
				if err != nil {
					return d, fmt.Errorf("data line %d: %w", n+1, err)
				}
				y, err := data.ParseNum(xy[1])
				if err != nil {
					return d, fmt.Errorf("data line %d: %w", n+1, err)
				}
				s.points = append(s.points, [2]float64{x, y})
				continue
			}
			if data.IsBlank(f) {
				s.values = append(s.values, data.Blank)
				continue
			}
			x, err := data.ParseNum(f)
			if err != nil {
				return d, fmt.Errorf("data line %d: %w", n+1, err)
			}
			s.values = append(s.values, x)
		}
		d.series = append(d.series, s)
	}
	return d, d.finish(scatter)
}

var errNoNumbers = errors.New("the data has no numbers")

func (d *chartData) finish(scatter bool) error {
	if len(d.series) == 0 {
		return fmt.Errorf("chart has no data")
	}
	if scatter {
		if !slices.ContainsFunc(d.series, func(s series) bool { return len(s.points) > 0 }) {
			return errNoNumbers
		}
		return nil
	}
	if !slices.ContainsFunc(d.series, func(s series) bool { return len(numbers(s.values)) > 0 }) {
		return errNoNumbers
	}
	if d.labels == nil { // `Label: value` form -> one series
		one := series{}
		for _, s := range d.series {
			if len(s.values) > 1 {
				return fmt.Errorf("%q has %d values: add a `labels:` line that names them", s.name, len(s.values))
			}
			d.labels = append(d.labels, s.name)
			one.values = append(one.values, s.values[0])
		}
		d.series = []series{one}
	}
	for _, s := range d.series {
		if len(s.values) != len(d.labels) {
			return fmt.Errorf("series %q has %d values, expected %d (one per label)", s.name, len(s.values), len(d.labels))
		}
	}
	return nil
}

// chart is a chart ready to draw.
type chart struct {
	chartData
	kind        string
	stacked     bool
	horizontal  bool
	below       bool     // the legend is under the drawing
	shown       []string // labels as drawn: numbers if the legend explains them
	totals      map[int]bool
	colors      []string
	rightFormat data.Format
	refs        []refLine
	look        refStyle
	st          stagger
}

// frame is the room a drawing takes: what axis labels add at the sides, and its height.
type frame struct{ left, right, height float64 }

const chartKinds = "bar, line, area, pie, donut, scatter, waterfall, funnel, heatmap"

func renderChart(ctx *core.Context, b *core.Block) (string, error) {
	c, err := newChart(ctx, b)
	if err != nil {
		return "", err
	}
	legend := ""
	if c.below {
		legend, c.shown = c.legendHTML()
	}
	var svg strings.Builder
	if t := ctx.Vars(b.Attrs["title"]); t != "" {
		fmt.Fprintf(&svg, `<title>%s</title><text x="%g" y="24" text-anchor="middle" font-size="17" font-weight="700">%s</text>`,
			html.EscapeString(t), chartW/2, html.EscapeString(t))
	}
	f, err := c.draw(&svg)
	if err != nil {
		return "", err
	}
	open := fmt.Sprintf(`<svg viewBox="%g 0 %g %g" xmlns="http://www.w3.org/2000/svg" role="img"%s>`, 0-f.left, chartW+f.left+f.right, f.height, c.st.count(c.chartData, c.kind, c.horizontal))
	style, err := b.Style()
	if err != nil {
		return "", err
	}
	return `<figure class="orna-chart"` + style + `>` + open + svg.String() + `</svg>` + legend + `</figure>`, nil
}

// newChart reads the data and the options of a chart.
func newChart(ctx *core.Context, b *core.Block) (*chart, error) {
	c := &chart{kind: b.Arg(0, "bar")}
	if !slices.Contains(strings.Split(chartKinds, ", "), c.kind) {
		return nil, fmt.Errorf("unknown chart type %q (%s)", c.kind, chartKinds)
	}
	for _, w := range b.Args[min(1, len(b.Args)):] {
		switch {
		case w == "stacked" && (c.kind == "bar" || c.kind == "area"):
			c.stacked = true
		case w == "horizontal" && c.kind == "bar":
			c.horizontal = true
		default:
			return nil, fmt.Errorf("unknown chart option %q (bar and area can be stacked, bar can be horizontal)", w)
		}
	}
	d, err := readChart(ctx, b, c.kind == "scatter")
	if err != nil {
		return nil, err
	}
	c.chartData = d
	switch c.kind {
	case "pie", "donut":
		c.series = []series{{name: d.series[0].name, values: zeroBlanks(d.series[0].values)}}
	case "waterfall", "funnel":
		if len(d.series) > 1 {
			return nil, fmt.Errorf("%s charts draw one series: choose it with columns:%q", c.kind, "label, "+d.series[0].name)
		}
	}
	if err := c.axes(b.Attrs); err != nil {
		return nil, err
	}
	if c.format, err = data.ParseFormat(b.Attrs["format"]); err != nil {
		return nil, err
	}
	if c.rightFormat, err = data.ParseFormat(b.Attrs["right-format"]); err != nil {
		return nil, err
	}
	if c.totals, err = c.findLabels("total", b.Attrs["total"]); err != nil {
		return nil, err
	}
	if c.colors, c.marks, err = chartColors(b.Attrs["colors"], c.chartData, c.kind); err != nil {
		return nil, err
	}
	if c.look, err = refLook(b.Attrs); err != nil {
		return nil, err
	}
	if c.refs, err = c.refLines(ctx.Numbers(b.Attrs["lines"]), b.Attrs["stats"]); err != nil {
		return nil, err
	}
	if c.below, err = legendBelow(b.Attrs["legend"]); err != nil {
		return nil, err
	}
	c.shown = c.labels
	c.st = stagger(b.Attrs["animate"] != "" && b.Attrs["animate"] != "none")
	return c, nil
}

// axes reads line-series: (drawn as a line over the bars) and right-axis: (measured at the right).
func (c *chart) axes(attrs map[string]string) error {
	c.series = slices.Clone(c.series)
	for _, o := range []string{"line-series", "right-axis"} {
		for _, name := range splitList(attrs[o]) {
			if c.kind != "bar" && (o == "line-series" || c.kind != "line") || c.horizontal {
				return fmt.Errorf("chart %s: does not work on this chart (use it on upright bars, right-axis: also on lines)", o)
			}
			i := slices.IndexFunc(c.series, func(s series) bool { return s.name == name })
			if i < 0 {
				return fmt.Errorf("chart %s: no series %q", o, name)
			}
			c.series[i].line = c.kind == "bar" // bars measured on two axes cannot be compared
			c.series[i].right = c.series[i].right || o == "right-axis"
		}
	}
	if !slices.ContainsFunc(c.series, func(s series) bool { return !s.line && !s.right }) {
		return errors.New("chart line-series and right-axis: leave one series for the bars and the left axis")
	}
	if attrs["right-format"] != "" && attrs["right-axis"] == "" {
		return errors.New("chart right-format: needs right-axis:")
	}
	return nil
}

// findLabels finds the bars named in total:.
func (c *chart) findLabels(option, names string) (map[int]bool, error) {
	if names != "" && c.kind != "waterfall" {
		return nil, fmt.Errorf("chart %s: works on waterfall charts", option)
	}
	out := map[int]bool{}
	for _, name := range splitList(names) {
		if !paint(c.labels, name, func(i int) { out[i] = true }) {
			return nil, fmt.Errorf("chart %s: no label %q", option, name)
		}
	}
	return out, nil
}

func (c *chart) draw(w *strings.Builder) (f frame, err error) {
	f.height = chartH
	switch c.kind {
	case "scatter":
		f.left = drawScatter(w, c.chartData, c.colors, c.refs, c.look, c.st)
	case "pie", "donut":
		return f, drawPie(w, c.chartData, c.colors, c.kind == "donut", c.below, c.st)
	case "waterfall":
		if f, err = c.drawWaterfall(w); c.below {
			f.height -= 34
		}
		return f, err
	case "funnel":
		return c.drawFunnel(w)
	case "heatmap":
		return c.drawHeatmap(w), nil
	default:
		if c.horizontal {
			if f, err = c.drawHorizontal(w); len(c.series) > 1 {
				f.height += 34
			}
		} else {
			f, err = c.drawCategory(w)
		}
		if err != nil {
			return f, err
		}
	}
	if c.below {
		if !c.horizontal || len(c.series) > 1 {
			f.height -= 34 // the row of the drawn legend
		}
	} else {
		drawSeriesLegend(w, c.chartData, c.colors, f.height)
	}
	return f, nil
}

// splitColors splits at commas outside parentheses: "rgb(1,2,3),#fff" is two colors.
func splitColors(s string) []string {
	var out []string
	depth, start := 0, 0
	for i, r := range s {
		switch {
		case r == '(':
			depth++
		case r == ')':
			depth--
		case r == ',' && depth == 0:
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	return append(out, s[start:])
}

func color(colors []string, i int) string { return colors[i%len(colors)] }

// stagger marks the data of an animated chart: item i of n shows as the
// animation's --orna-t passes i/(n+1), so the last item still holds a moment.
type stagger bool

func (s stagger) at(i int) string {
	if !s {
		return ""
	}
	return fmt.Sprintf(` class="orna-b" style="--i:%d"`, i)
}

// count gives the svg its --n: the number of steps the data appears in.
func (s stagger) count(d chartData, kind string, sideways bool) string {
	if !s {
		return ""
	}
	n := len(d.labels)
	if kind == "scatter" {
		for _, sr := range d.series {
			n = max(n, len(sr.points))
		}
	}
	class := ""
	if sideways {
		class = ` class="orna-h"` // its bars grow from the left
	}
	return fmt.Sprintf(`%s style="--n:%d"`, class, max(n, 1))
}
