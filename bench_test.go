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

// BenchmarkRenderLarge renders a long Markdown document: 300 sections with a table, links and code.
func BenchmarkRenderLarge(b *testing.B) {
	src := []byte(strings.Repeat("## Section\n\nSee [this](https://example.com) and *that*.\n\n"+
		"| Region | Q1 |\n|--------|---:|\n"+strings.Repeat("| North | 120 |\n", 20)+
		"\n```go\nfunc main() { fmt.Println(\"hello\") }\n```\n\n", 300))
	b.ReportAllocs()
	for b.Loop() {
		if _, err := RenderWith(src, Options{}); err != nil {
			b.Fatal(err)
		}
	}
}
