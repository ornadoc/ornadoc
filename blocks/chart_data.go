package blocks

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"

	"github.com/ornadoc/ornadoc/core"
	"github.com/ornadoc/ornadoc/data"
	"github.com/ornadoc/ornadoc/fences"
)

// readChart reads the data of a chart from its body or its src: file.
func readChart(ctx *core.Context, b *core.Block, scatter bool) (chartData, error) {
	if b.Attrs["src"] == "" {
		for _, o := range []string{"columns", "sheet", "delimiter", "where", "group"} {
			if b.Attrs[o] != "" {
				return chartData{}, fmt.Errorf("chart %s: works only with a src: file", o)
			}
		}
		return parseChart(b.Body, scatter)
	}
	t, err := fences.Load(ctx, b.Attrs)
	if err == nil {
		err = t.Ragged
	}
	if err != nil {
		return chartData{}, err
	}
	attrs := maps.Clone(b.Attrs)
	attrs["where"] = ctx.Numbers(attrs["where"])
	if t, err = fences.Query(t, attrs, true); err != nil {
		return chartData{}, fmt.Errorf("chart %w", err)
	}
	if len(t.Header) >= 2 && len(t.Rows) == 0 && attrs["where"] != "" {
		return chartData{}, fmt.Errorf("no row of the file passes where:%q", attrs["where"])
	}
	if len(t.Rows) == 0 || len(t.Header) < 2 {
		return chartData{}, errors.New("a chart file needs a header row, and a column of labels before the columns of values")
	}
	return tableData(t, scatter)
}

// tableData turns rows into series: the first column has the labels (x on
// scatter charts), every other one is a series named by its header.
func tableData(t data.Table, scatter bool) (chartData, error) {
	var d chartData
	for _, name := range t.Header[1:] {
		d.series = append(d.series, series{name: name})
	}
	cell := func(r []string, c int) (float64, error) {
		x, err := t.Cell(r, c)
		if err != nil {
			err = fmt.Errorf("%w (columns:\"%s, ...\" chooses the columns to draw)", err, t.Header[0])
		}
		return x, err
	}
	for _, r := range t.Rows {
		x := 0.0
		if scatter {
			var err error
			if x, err = cell(r, 0); err != nil {
				return d, err
			}
		} else {
			d.labels = append(d.labels, r[0])
		}
		for c := 1; c < len(r); c++ {
			y, err := cell(r, c)
			if err != nil {
				return d, err
			}
			s := &d.series[c-1]
			if !scatter {
				s.values = append(s.values, y)
			} else if !math.IsNaN(x + y) {
				s.points = append(s.points, [2]float64{x, y})
			}
		}
	}
	return d, d.finish(scatter)
}

// numbers returns the values that are not blank.
func numbers(v []float64) []float64 {
	return slices.DeleteFunc(slices.Clone(v), math.IsNaN)
}

// zeroBlanks returns v with 0 for blanks, where a gap cannot be drawn: slices and stacks.
func zeroBlanks(v []float64) []float64 {
	out := slices.Clone(v)
	for i, x := range out {
		if math.IsNaN(x) {
			out[i] = 0
		}
	}
	return out
}
