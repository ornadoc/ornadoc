package ornadoc

import (
	"bytes"
	"fmt"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ornadoc/ornadoc/core"
)

func TestSlideSize(t *testing.T) {
	for size, want := range map[string][2]float64{"": {1280, 720}, "10in 5in": {960, 480}, "1080px 1350px": {1080, 1350}} {
		if w, h := core.SlideSize(size); w != want[0] || h != want[1] {
			t.Errorf("%q: got %g x %g", size, w, h)
		}
	}
	for _, bad := range [][2]float64{{0, 0}, {50, 500}, {500, 6000}} {
		if _, err := DrawSlides(nil, bad[0], bad[1], ".", "."); err == nil {
			t.Errorf("%v: want an error", bad)
		}
	}
}

// Slides are drawn whole, at the deck's size, with vh units of the slide.
func TestDrawSlides(t *testing.T) {
	if testing.Short() {
		t.Skip("-short")
	}
	if _, err := findChrome(); err != nil {
		t.Skip(err)
	}
	t.Setenv("ORNA_CONFIG", "")
	dir := t.TempDir()
	css := ".orna-slide{padding:0!important;display:block!important}.orna-section{margin:0!important;padding:0!important;height:50vh}"
	if err := os.WriteFile(filepath.Join(dir, "custom.css"), []byte(css), 0o600); err != nil {
		t.Fatal(err)
	}
	src := "---\nlayout: slides\npdf:\n  size: 600px 400px\ntheme:\n  background-color: #00ff00\n---\n" +
		"::: section background-color:#ff0000\n:::\n\n[web](https://example.com/?a=1&b=2) [page](other.html)\n\n---\n\n::: section background-color:#0000ff animate:fade\n:::\n"
	r, err := RenderWith([]byte(src), Options{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	got, err := DrawSlides(r.HTML, 600, 400, dir, dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d slides, want 2", len(got))
	}
	green := color.NRGBA{0, 255, 0, 255}
	for i, top := range []color.NRGBA{{255, 0, 0, 255}, {0, 0, 255, 255}} {
		img, err := png.Decode(bytes.NewReader(got[i].PNG))
		if err != nil {
			t.Fatal(err)
		}
		if s := img.Bounds().Size(); s.X != 1200 || s.Y != 800 {
			t.Errorf("slide %d is %v, want 1200x800", i+1, s)
		}
		for y, want := range map[int]color.NRGBA{4: top, 396: top, 404: green, 796: green} {
			if c := color.NRGBAModel.Convert(img.At(1100, y)); c != want {
				t.Errorf("slide %d at y %d: got %v, want %v", i+1, y, c, want)
			}
		}
	}
	if l := got[0].Links; len(l) != 1 || l[0].URL != "https://example.com/?a=1&b=2" || l[0].Y < 200 || l[0].W < 10 || l[0].H < 10 {
		t.Errorf("links of slide 1: %+v", l)
	}
	if len(got[1].Links) != 0 {
		t.Errorf("links of slide 2: %+v", got[1].Links)
	}
}

// In a longer deck slides share a Chrome: each picture and link must be that of its own slide.
func TestDrawSlidesTogether(t *testing.T) {
	if testing.Short() {
		t.Skip("-short")
	}
	if _, err := findChrome(); err != nil {
		t.Skip(err)
	}
	t.Setenv("ORNA_CONFIG", "")
	dir := t.TempDir()
	css := ".orna-slide{padding:0!important;display:block!important}.orna-section{margin:0!important;padding:0!important;height:50vh}"
	if err := os.WriteFile(filepath.Join(dir, "custom.css"), []byte(css), 0o600); err != nil {
		t.Fatal(err)
	}
	const slides = 7
	parts := make([]string, slides)
	for i := range parts {
		parts[i] = fmt.Sprintf("::: section background-color:#%02x0000\n:::\n\n[web](https://example.com/%d)\n", 100+20*i, i)
	}
	r, err := RenderWith([]byte("---\nlayout: slides\npdf:\n  size: 300px 200px\n---\n"+strings.Join(parts, "\n---\n\n")), Options{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	got, err := DrawSlides(r.HTML, 300, 200, dir, dir)
	if err != nil || len(got) != slides {
		t.Fatalf("got %d slides, %v", len(got), err)
	}
	for i, s := range got {
		img, err := png.Decode(bytes.NewReader(s.PNG))
		if err != nil {
			t.Fatal(err)
		}
		want := color.NRGBA{uint8(100 + 20*i), 0, 0, 255}
		if size := img.Bounds().Size(); size.X != 600 || size.Y != 400 {
			t.Errorf("slide %d is %v, want 600x400", i+1, size)
		}
		if c := color.NRGBAModel.Convert(img.At(500, 4)); c != want {
			t.Errorf("slide %d: got %v, want %v", i+1, c, want)
		}
		if len(s.Links) != 1 || s.Links[0].URL != fmt.Sprintf("https://example.com/%d", i) || s.Links[0].Y < 100 || s.Links[0].Y > 200 {
			t.Errorf("links of slide %d: %+v", i+1, s.Links)
		}
	}
}
