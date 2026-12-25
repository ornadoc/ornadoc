package ornadoc

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func TestTrimPNG(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 50, 40))
	var empty, buf bytes.Buffer
	if err := png.Encode(&empty, img); err != nil {
		t.Fatal(err)
	}
	if _, err := trimPNG(empty.Bytes()); err == nil {
		t.Error("an empty drawing must be an error")
	}
	img.Set(10, 5, color.Black)
	img.Set(19, 24, color.Black)
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	out, err := trimPNG(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if c, err := png.DecodeConfig(bytes.NewReader(out)); err != nil || c.Width != 10 || c.Height != 20 {
		t.Errorf("got %dx%d (%v), want 10x20", c.Width, c.Height, err)
	}
}

func TestHTMLToPNG(t *testing.T) {
	if testing.Short() {
		t.Skip("-short")
	}
	if _, err := findChrome(); err != nil {
		t.Skip(err)
	}
	page, err := Render([]byte("---\nlayout: slides\n---\n::: chart bar animate:draw animate-duration:9s\nQ1: 1\nQ2: 2\n:::\n"))
	if err != nil {
		t.Fatal(err)
	}
	data, err := HTMLToPNG(page, t.TempDir(), "")
	if err == nil {
		t.Fatal("an empty root must be refused")
	}
	dir := t.TempDir()
	if data, err = HTMLToPNG(page, dir, dir); err != nil {
		t.Fatal(err)
	}
	c, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || c.Width < 800 || c.Width > 2400 || c.Height < 400 || c.Height > 1200 {
		t.Errorf("a chart of %dx%d (%v), want it trimmed and whole", c.Width, c.Height, err)
	}
}
