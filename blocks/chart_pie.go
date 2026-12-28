package blocks

import (
	"fmt"
	"html"
	"math"
	"strings"
)

func drawPie(w *strings.Builder, d chartData, colors []string, donut, below bool, st stagger) error {
	vals := d.series[0].values
	total := 0.0
	for _, v := range vals {
		if v < 0 {
			return fmt.Errorf("pie and donut charts need non-negative values")
		}
		total += v
	}
	if total == 0 {
		return nil
	}
	cx, cy, r := chartW*.35, (chartH+padT-10)/2, (chartH-padT-30)/2
	if below {
		cx = chartW / 2
	}
	r0 := 0.0
	if donut {
		r0 = r * .58
	}
	angle := -math.Pi / 2
	rows := int(math.Floor((chartH - padT - 10) / 24)) // legend rows that fit; the last one counts the rest
	for i, v := range vals {
		c := color(colors, i)
		frac := v / total
		if frac > 0 {
			end := angle + frac*2*math.Pi
			if frac >= .9999 {
				end = angle + 2*math.Pi - 1e-4
			}
			fmt.Fprintf(w, `<path d="%s" fill="%s" stroke="#fff" stroke-width="2"%s><title>%s</title></path>`,
				arc(cx, cy, r, r0, angle, end), c, st.at(i), html.EscapeString(d.labels[i]+" "+d.format.Full(v)))
			angle = end
		}
		if below {
			continue
		}
		ly := padT + 10 + float64(i)*24
		if len(vals) > rows && i >= rows-1 {
			if i == rows-1 {
				fmt.Fprintf(w, `<text x="%g" y="%.1f" font-size="13" opacity=".7">+%d more</text>`, chartW*.65+22, ly+12, len(vals)-i)
			}
			continue
		}
		fmt.Fprintf(w, `<rect x="%g" y="%.1f" width="14" height="14" rx="3" fill="%s"/><text x="%g" y="%.1f" font-size="13">%s (%s)</text>`,
			chartW*.65, ly, c, chartW*.65+22, ly+12, fitText(d.labels[i], int(math.Floor((chartW*.35-26)/charW))-7), percent(frac, 1))
	}
	return nil
}

// arc draws a pie slice (r0 == 0) or a ring segment from angle a0 to a1.
func arc(cx, cy, r, r0, a0, a1 float64) string {
	large := 0
	if a1-a0 > math.Pi {
		large = 1
	}
	pt := func(rad, a float64) (float64, float64) { return cx + rad*math.Cos(a), cy + rad*math.Sin(a) }
	x0, y0 := pt(r, a0)
	x1, y1 := pt(r, a1)
	if r0 == 0 {
		return fmt.Sprintf("M%.1f,%.1f L%.2f,%.2f A%.1f,%.1f 0 %d 1 %.2f,%.2f Z", cx, cy, x0, y0, r, r, large, x1, y1)
	}
	ix1, iy1 := pt(r0, a1)
	ix0, iy0 := pt(r0, a0)
	return fmt.Sprintf("M%.2f,%.2f A%.1f,%.1f 0 %d 1 %.2f,%.2f L%.2f,%.2f A%.1f,%.1f 0 %d 0 %.2f,%.2f Z",
		x0, y0, r, r, large, x1, y1, ix1, iy1, r0, r0, large, ix0, iy0)
}
