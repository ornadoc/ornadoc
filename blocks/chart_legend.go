package blocks

import (
	"fmt"
	"html"
	"strings"
)

// legendBelow reads the legend option.
func legendBelow(v string) (bool, error) {
	switch v {
	case "", "bottom":
		return v == "bottom", nil
	}
	return false, fmt.Errorf("chart legend: %q (use bottom)", v)
}

// legendHTML lists the names of a chart in full under its drawing. It is HTML,
// not SVG, so long names wrap. When x labels don't fit under their bar or point,
// it returns the numbers that replace them on the axis; otherwise labels as is.
func (c *chart) legendHTML() (legend string, labels []string) {
	d, colors := c.chartData, c.colors
	switch c.kind {
	case "pie", "donut":
		return pieLegend(d, colors), d.labels
	case "scatter":
		return seriesLegend(d, colors), d.labels
	case "funnel", "heatmap": // their names are beside the drawing
		return "", d.labels
	}
	legend = seriesLegend(d, colors)
	if c.horizontal || labelsFit(d.labels) {
		return legend, d.labels
	}
	var items strings.Builder
	for i, l := range d.labels {
		n := fmt.Sprint(i + 1)
		labels = append(labels, n)
		fmt.Fprintf(&items, `<li><b>%s</b><span>%s</span></li>`, n, html.EscapeString(l))
	}
	return legend + legendList(items.String()), labels
}

func labelsFit(labels []string) bool {
	step := (chartW - padL - padR) / float64(len(labels))
	for _, l := range labels {
		if float64(len([]rune(l)))*charW+8 > step {
			return false
		}
	}
	return true
}

func seriesLegend(d chartData, colors []string) string {
	if len(d.series) < 2 {
		return ""
	}
	var items strings.Builder
	for i, s := range d.series {
		items.WriteString(swatchItem(color(colors, i), s.title()))
	}
	return legendList(items.String())
}

func pieLegend(d chartData, colors []string) string {
	total := 0.0
	for _, v := range d.series[0].values {
		total += v
	}
	if total == 0 {
		return ""
	}
	var items strings.Builder
	for i, v := range d.series[0].values {
		items.WriteString(swatchItem(color(colors, i), fmt.Sprintf("%s (%.0f%%)", d.labels[i], v/total*100)))
	}
	return legendList(items.String())
}

func swatchItem(c, name string) string {
	return fmt.Sprintf(`<li><i style="background:%s"></i><span>%s</span></li>`, html.EscapeString(c), html.EscapeString(name))
}

func legendList(items string) string { return `<ul class="orna-legend">` + items + `</ul>` }
