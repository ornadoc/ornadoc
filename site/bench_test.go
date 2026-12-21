package site

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"

	_ "github.com/ornadoc/ornadoc/inlines"
	_ "github.com/ornadoc/ornadoc/props"
	_ "github.com/ornadoc/ornadoc/themes"
)

// BenchmarkBuild builds a 200-page site (copies of examples/sales-review.orna:
// charts, CSV tables, grids, code). Run with -cpu 1,4,12 to see the scaling.
func BenchmarkBuild(b *testing.B) {
	b.Setenv("ORNA_PLUGINS", b.TempDir()) // no plugins: measure Ornadoc itself
	src := b.TempDir()
	page, err := os.ReadFile(filepath.Join("..", "examples", "sales-review.orna"))
	if err != nil {
		b.Fatal(err)
	}
	for _, f := range []string{"deals.csv", "revenue.csv"} {
		data, err := os.ReadFile(filepath.Join("..", "examples", f))
		if err != nil {
			b.Fatal(err)
		}
		write(b, src, f, string(data))
	}
	for i := range 200 {
		write(b, src, fmt.Sprintf("p%03d.orna", i), string(page))
	}
	out := filepath.Join(b.TempDir(), "out")
	b.ReportAllocs()
	for b.Loop() {
		if err := Build(src, out, io.Discard); err != nil {
			b.Fatal(err)
		}
	}
}
