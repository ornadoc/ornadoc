package blocks

import (
	"errors"
	"fmt"
	"strings"

	"github.com/ornadoc/ornadoc/core"
)

type namedColor struct{ name, color string }

// parseColors splits the colors option into plain colors and `Name: color` ones.
func parseColors(option string) (plain []string, own []namedColor, err error) {
	if option == "" {
		return palette, nil, nil
	}
	for _, entry := range splitColors(option) {
		cut := strings.LastIndex(entry, ":") // a color has no colon, a label can
		c, err := core.CSSValue(entry[cut+1:])
		if err != nil {
			return nil, nil, err
		}
		if cut < 0 {
			plain = append(plain, c)
			continue
		}
		name := strings.TrimSpace(entry[:cut])
		if name == "" || c == "" {
			return nil, nil, fmt.Errorf("chart colors: write `Name: color`, got %q", strings.TrimSpace(entry))
		}
		own = append(own, namedColor{name, c})
	}
	if plain == nil {
		plain = palette
	}
	return plain, own, nil
}

// chartColors applies the colors option: plain colors are used in order, and a
// named one colors one series, bar, point or slice. It returns a color per
// series (per slice on pie and donut) and those of single labels, by index.
func chartColors(option string, d chartData, kind string) (colors []string, marks map[int]string, err error) {
	plain, own, err := parseColors(option)
	if err != nil {
		return nil, nil, err
	}
	if kind == "heatmap" && len(own) > 0 {
		return nil, nil, errors.New("chart colors: a heatmap has one color, and shades of it")
	}
	pie := kind == "pie" || kind == "donut"
	names := d.labels
	if kind == "waterfall" {
		names = []string{"up", "down", "total"}
		if option == "" || len(own) > 0 && len(own) == len(splitColors(option)) { // no plain colors
			plain = []string{palette[2], palette[3], palette[0]}
		}
	} else if !pie {
		names = make([]string, len(d.series))
		for i, s := range d.series {
			names[i] = s.name
		}
	}
	colors = make([]string, len(names))
	for i := range colors {
		colors[i] = color(plain, i)
	}
	marks = map[int]string{}
	for _, o := range own {
		if paint(names, o.name, func(i int) { colors[i] = o.color }) {
			continue
		}
		if pie {
			return nil, nil, fmt.Errorf("chart colors: no slice %q", o.name)
		}
		if !paint(d.labels, o.name, func(i int) { marks[i] = o.color }) {
			return nil, nil, fmt.Errorf("chart colors: no series or label %q", o.name)
		}
		if len(d.series) > 1 { // its bars would lose the colors that tell the series apart
			return nil, nil, fmt.Errorf("chart colors: %q is a label, and those take a color only in charts with one series", o.name)
		}
	}
	return colors, marks, nil
}

// paint calls set for every index of name in names and reports if there was one.
func paint(names []string, name string, set func(i int)) bool {
	found := false
	for i, n := range names {
		if n == name {
			set(i)
			found = true
		}
	}
	return found
}
