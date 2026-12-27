package blocks

import (
	"encoding/csv"
	"fmt"
	"html"
	"math"
	"strconv"
	"strings"

	"github.com/ornadoc/ornadoc/core"
)

// ::: chart bar|line|area|pie|donut|scatter [stacked] title:"..." colors:"#f00,#0f0" src:data.csv
// colors:"#ccc, Q3: #f00" gives one series, bar, point or slice its own color (chart_colors.go).
// lines:"Target: 50, Floor: 10" stats:"average, median, min, max" (not on pie/donut),
// styled with line-color, label-color and label-position:left|center|right.
// legend:bottom lists long names in full under the chart (chart_legend.go).
// Data: `labels: a, b` + `Series: 1, 2` lines, `Label: value` lines, or
// src: a CSV file (first column = labels, header row = series names).
// animate: on a chart also reveals its data in order, over animate-duration (props/animation.go).
// Scatter data: `Series: x y, x y`.
func init() {
	core.Register("chart", core.Directive{Render: renderChart, Options: []string{"title", "colors", "src", "lines", "stats", "line-color", "label-color", "label-position", "legend"},
		CSS: `.orna-chart{margin:1.5em 0;break-inside:avoid}.orna-chart svg{width:100%;height:auto}.orna-chart{container-type:inline-size}
@container (max-width:520px){.orna-chart text{font-size:18px}.orna-chart text[font-weight]{font-size:24px}}
.orna-chart text{font-family:var(--font);fill:currentColor}
.orna-chart .orna-legend{display:flex;flex-wrap:wrap;justify-content:center;gap:.3em 1.4em;margin:.6em 0 0;padding:0;list-style:none;font-size:.85em;line-height:1.4}
.orna-legend li{display:flex;gap:.5em;margin:0;min-width:0;overflow-wrap:anywhere}.orna-legend i{flex:none;width:.85em;height:.85em;margin-top:.28em;border-radius:2px}
.orna-b{--p:clamp(0,var(--orna-t,1)*(var(--n) + 1) - var(--i),1);opacity:var(--p)}
.orna-chart rect.orna-b{transform:scaleY(var(--p));transform-box:fill-box;transform-origin:bottom}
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
}

type chartData struct {
	labels []string
	series []series
	marks  map[int]string // label index -> its own color, from colors:"Q3: red"
}

// maxNum leaves room to add values up: a sum past float64's range draws nothing.
const maxNum = 1e300

func parseNum(s string) (float64, error) {
	x, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || math.IsNaN(x) {
		return 0, fmt.Errorf("%q is not a number", strings.TrimSpace(s))
	}
	if math.Abs(x) > maxNum {
		return 0, fmt.Errorf("%q is too large", strings.TrimSpace(s))
	}
	return x, nil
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
				x, err := parseNum(xy[0])
				if err != nil {
					return d, fmt.Errorf("data line %d: %w", n+1, err)
				}
				y, err := parseNum(xy[1])
				if err != nil {
					return d, fmt.Errorf("data line %d: %w", n+1, err)
				}
				s.points = append(s.points, [2]float64{x, y})
				continue
			}
			x, err := parseNum(f)
			if err != nil {
				return d, fmt.Errorf("data line %d: %w", n+1, err)
			}
			s.values = append(s.values, x)
		}
		d.series = append(d.series, s)
	}
	return d, d.finish(scatter)
}

// parseChartCSV reads a CSV file: header row = series names, first column = labels.
func parseChartCSV(data []byte) (chartData, error) {
	r := csv.NewReader(strings.NewReader(strings.TrimPrefix(string(data), "\ufeff")))
	r.FieldsPerRecord = -1
	r.TrimLeadingSpace = true
	rows, err := r.ReadAll()
	if err != nil {
		return chartData{}, fmt.Errorf("csv: %w", err)
	}
	if len(rows) < 2 || len(rows[0]) < 2 {
		return chartData{}, fmt.Errorf("csv needs a header row and a label column plus at least one value column")
	}
	var d chartData
	for _, name := range rows[0][1:] {
		d.series = append(d.series, series{name: strings.TrimSpace(name)})
	}
	for i, row := range rows[1:] {
		if len(row) != len(rows[0]) {
			return d, fmt.Errorf("csv row %d has %d cells, expected %d", i+2, len(row), len(rows[0]))
		}
		d.labels = append(d.labels, strings.TrimSpace(row[0]))
		for j, cell := range row[1:] {
			x, err := parseNum(cell)
			if err != nil {
				return d, fmt.Errorf("csv row %d: %w", i+2, err)
			}
			d.series[j].values = append(d.series[j].values, x)
		}
	}
	return d, d.finish(false)
}

func (d *chartData) finish(scatter bool) error {
	if len(d.series) == 0 {
		return fmt.Errorf("chart has no data")
	}
	if scatter {
		return nil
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

func renderChart(ctx *core.Context, b *core.Block) (string, error) {
	kind := b.Arg(0, "bar")
	stacked := b.Arg(1, "") == "stacked"
	var d chartData
	var err error
	if src := b.Attrs["src"]; src != "" {
		data, rerr := ctx.ReadFile(src)
		if rerr != nil {
			return "", rerr
		}
		d, err = parseChartCSV(data)
	} else {
		d, err = parseChart(b.Body, kind == "scatter")
	}
	if err != nil {
		return "", err
	}
	colors, marks, err := chartColors(b.Attrs["colors"], d, kind)
	if err != nil {
		return "", err
	}
	d.marks = marks
	look, err := refLook(b.Attrs)
	if err != nil {
		return "", err
	}
	refs, err := refLines(b.Attrs["lines"], b.Attrs["stats"], d, colors, stacked, kind == "scatter", look.line)
	if err != nil {
		return "", err
	}
	if len(refs) > 0 && (kind == "pie" || kind == "donut") {
		return "", fmt.Errorf("chart lines and stats work on bar, line, area and scatter charts, not %s", kind)
	}
	below, err := legendBelow(b.Attrs["legend"])
	if err != nil {
		return "", err
	}
	legend, height := "", chartH
	if below {
		legend, d.labels = legendHTML(d, colors, kind)
	}
	st := stagger(b.Attrs["animate"] != "" && b.Attrs["animate"] != "none")
	var svg strings.Builder
	extra := 0.0 // added on the left for long axis labels
	if t := ctx.Vars(b.Attrs["title"]); t != "" {
		fmt.Fprintf(&svg, `<title>%s</title><text x="%g" y="24" text-anchor="middle" font-size="17" font-weight="700">%s</text>`,
			html.EscapeString(t), chartW/2, html.EscapeString(t))
	}
	switch kind {
	case "bar", "line", "area":
		if extra, err = drawCategory(&svg, d, colors, kind, stacked, refs, look, st); err != nil {
			return "", err
		}
	case "scatter":
		extra = drawScatter(&svg, d, colors, refs, look, st)
	case "pie", "donut":
		if err := drawPie(&svg, d, colors, kind == "donut", below, st); err != nil {
			return "", err
		}
	default:
		return "", fmt.Errorf("unknown chart type %q (bar, line, area, pie, donut, scatter)", kind)
	}
	if s := b.Arg(1, ""); s != "" && !(s == "stacked" && kind == "bar" || s == "stacked" && kind == "area") {
		return "", fmt.Errorf("unknown chart option %q (only bar and area can be stacked)", s)
	}
	if kind != "pie" && kind != "donut" {
		if below {
			height -= 34 // the row of the drawn legend
		} else {
			drawSeriesLegend(&svg, d, colors)
		}
	}
	open := fmt.Sprintf(`<svg viewBox="%g 0 %g %g" xmlns="http://www.w3.org/2000/svg" role="img"%s>`, 0-extra, chartW+extra, height, st.count(d, kind))
	style, err := b.Style()
	if err != nil {
		return "", err
	}
	return `<figure class="orna-chart"` + style + `>` + open + svg.String() + `</svg>` + legend + `</figure>`, nil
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

func num(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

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
func (s stagger) count(d chartData, kind string) string {
	if !s {
		return ""
	}
	n := len(d.labels)
	if kind == "scatter" {
		for _, sr := range d.series {
			n = max(n, len(sr.points))
		}
	}
	return fmt.Sprintf(` style="--n:%d"`, max(n, 1))
}
