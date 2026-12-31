package ornadoc

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestTrim(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 50, 80))
	img.Set(10, 45, color.Black)
	img.Set(19, 64, color.Black)
	if out, err := trim(img, image.Rect(0, 0, 50, 40)); err != nil || out != nil {
		t.Errorf("an empty part: got %d bytes, %v", len(out), err)
	}
	out, err := trim(img, image.Rect(0, 40, 50, 200))
	if err != nil {
		t.Fatal(err)
	}
	if c, err := png.DecodeConfig(bytes.NewReader(out)); err != nil || c.Width != 10 || c.Height != 20 {
		t.Errorf("got %dx%d (%v), want 10x20", c.Width, c.Height, err)
	}
}

// Pages drawn together look as they do alone, in light and dark themes, with
// files of the folder and of the root.
func TestHTMLToPNGs(t *testing.T) {
	if testing.Short() {
		t.Skip("-short")
	}
	if _, err := findChrome(); err != nil {
		t.Skip(err)
	}
	t.Setenv("ORNA_CONFIG", "")
	root := t.TempDir()
	dir := filepath.Join(root, "docs")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for file, size := range map[string]string{filepath.Join(root, "top.svg"): "300", filepath.Join(dir, "near.svg"): "200"} {
		svg := `<svg xmlns="http://www.w3.org/2000/svg" width="` + size + `" height="100"><rect width="` + size + `" height="100" fill="red"/></svg>`
		if err := os.WriteFile(file, []byte(svg), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	page := func(theme, body string) []byte {
		p, err := Render([]byte("---\nlayout: slides\ntheme:\n  name: " + theme + "\n---\n" + body))
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	img := func(src string) []byte {
		return []byte(`<html><head></head><body><main class="orna-deck"><img src="` + src + `"></main></body></html>`)
	}
	chart := "::: chart bar\nQ1: 1\nQ2: 2\n:::\n"
	got, err := HTMLToPNGs([][]byte{page("light", chart), page("dark", chart), page("dark", ""), img("near.svg"), img("/top.svg")}, dir, root)
	if err != nil {
		t.Fatal(err)
	}
	if got[2] != nil {
		t.Error("an empty page must give no picture")
	}
	for i, want := range map[int][2]int{0: {1400, 700}, 1: {1400, 700}, 3: {400, 200}, 4: {600, 200}} {
		pic, err := decodePNG(got[i])
		if err != nil {
			t.Fatalf("page %d: %v", i, err)
		}
		if s := pic.Bounds().Size(); i > 2 && (s.X != want[0] || s.Y != want[1]) || s.X < want[0] || s.X > 2400 || s.Y < want[1] || s.Y > 1400 {
			t.Errorf("page %d is %v, want %v", i, s, want)
		}
		if i < 2 && pic.NRGBAAt(pic.Bounds().Dx()/2, 2).A == 255 {
			t.Errorf("page %d has a background", i)
		}
	}
	if _, err := HTMLToPNGs(make([][]byte, MaxPNGs+1), dir, root); err == nil {
		t.Error("too many pages must be refused")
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

// image/png does not decode a PNG with a palette as NRGBA.
func TestDecodePalettedPNG(t *testing.T) {
	red := color.NRGBA{R: 255, A: 255}
	img := image.NewPaletted(image.Rect(0, 0, 9, 9), color.Palette{color.NRGBA{}, red})
	img.Set(5, 2, red)
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	got, err := decodePNG(buf.Bytes())
	if err != nil || got.NRGBAAt(5, 2) != red || got.NRGBAAt(2, 5).A != 0 {
		t.Errorf("got %v, %v", got, err)
	}
}
