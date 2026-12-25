package ornadoc

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"os"
	"path/filepath"
)

// pngCSS leaves only the slide's content on a transparent page: no
// background, code frame (around a mermaid <pre>), slide counter or what
// plugins add around the deck.
const pngCSS = `<style>html,body,.orna-deck,.orna-slide{background:none!important;box-shadow:none!important}pre{border:0!important}body>:not(.orna-deck){display:none!important}</style>`

// ErrEmptyDrawing is HTMLToPNG's error for a slide that shows nothing.
var ErrEmptyDrawing = errors.New("the drawing is empty")

// HTMLToPNG draws the first slide of a rendered deck with headless Chrome, at
// two pixels per CSS pixel, without its background and trimmed to its content.
// Files load as in HTMLToPDFRoot.
func HTMLToPNG(page []byte, baseDir, rootDir string) ([]byte, error) {
	dir, err := os.MkdirTemp("", "orna-png-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	out := filepath.Join(dir, "slide.png")
	// Taller than a slide: headless Chrome takes some of the window's height for itself.
	if err := runChrome(BeforeBodyEnd(page, pngCSS), baseDir, rootDir, out, "--screenshot="+out, "--window-size=1280,900",
		"--force-device-scale-factor=2", "--default-background-color=00000000", "--hide-scrollbars",
		"--force-prefers-reduced-motion"); err != nil { // animated charts show their final state
		return nil, err
	}
	data, err := os.ReadFile(out)
	if err != nil {
		return nil, err
	}
	return trimPNG(data)
}

// trimPNG cuts the transparent border off a picture.
func trimPNG(data []byte) ([]byte, error) {
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	var used image.Rectangle
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if _, _, _, a := img.At(x, y).RGBA(); a != 0 {
				used = used.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	if used.Empty() {
		return nil, ErrEmptyDrawing
	}
	return encodeCut(img, used)
}
