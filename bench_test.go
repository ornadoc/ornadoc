package ornadoc

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func BenchmarkRender(b *testing.B) {
	for _, tc := range []struct {
		name string
		opts Options
	}{
		{"demo.orna", Options{Dir: "examples"}},
		{"sales-review.orna", Options{Dir: "examples"}},
		{"sales-review.orna/preview", Options{Dir: "examples", ExternalScripts: true}},
	} {
		file, _, _ := strings.Cut(tc.name, "/")
		src, err := os.ReadFile(filepath.Join("examples", file))
		if err != nil {
			b.Fatal(err)
		}
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := RenderWith(src, tc.opts); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
