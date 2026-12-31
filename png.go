package ornadoc

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"html"
	"image"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"runtime"

	"github.com/ornadoc/ornadoc/internal/parallel"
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
	pic, err := transparent(BeforeBodyEnd(page, pngCSS), baseDir, rootDir, frameH)
	if err != nil {
		return nil, err
	}
	out, err := trim(pic, pic.Bounds())
	if err == nil && out == nil {
		err = ErrEmptyDrawing
	}
	return out, err
}

// transparent draws a page without a background in a window of a frame's
// width. Headless Chrome takes some of its height for itself.
func transparent(page []byte, baseDir, rootDir string, height int) (*image.NRGBA, error) {
	data, err := screenshot(page, baseDir, rootDir, fmt.Sprintf("--window-size=%d,%d", frameW, height), "--default-background-color=00000000")
	if err != nil {
		return nil, err
	}
	return decodePNG(data)
}

// The frame a page is drawn in, and how many fit in the largest picture Chrome
// makes: 16384 pixels high.
const frameW, frameH, MaxPNGs = 1280, 900, 8

// frameHTML shows a page on the sheet. A frame with another color-scheme than
// its page is not transparent. A page in srcdoc has no address to change, so
// the deck's script must not try.
const frameHTML = `<iframe onload="this.style.colorScheme=getComputedStyle(this.contentDocument.documentElement).colorScheme" srcdoc="%s"></iframe>`

// HTMLToPNGs is HTMLToPNG for up to MaxPNGs pages, all in one Chrome, as
// starting it takes longer than drawing. The picture of a page that shows nothing is nil.
func HTMLToPNGs(pages [][]byte, baseDir, rootDir string) ([][]byte, error) {
	if len(pages) > MaxPNGs {
		return nil, fmt.Errorf("%d pages to draw at once, the most is %d", len(pages), MaxPNGs)
	}
	var sheet bytes.Buffer
	fmt.Fprintf(&sheet, `<!DOCTYPE html><html><head><style>body{margin:0}iframe{display:block;border:0;width:%dpx;height:%dpx}</style></head><body>`, frameW, frameH)
	for _, p := range pages {
		p = bytes.Replace(BeforeBodyEnd(p, pngCSS), []byte("<head>"), []byte("<head><script>history.replaceState=function(){}</script>"), 1)
		fmt.Fprintf(&sheet, frameHTML, html.EscapeString(string(p)))
	}
	sheet.WriteString("</body></html>")
	pic, err := transparent(sheet.Bytes(), baseDir, rootDir, frameH*len(pages)+200)
	if err != nil {
		return nil, err
	}
	out, errs := make([][]byte, len(pages)), make([]error, len(pages))
	parallel.Do(len(pages), runtime.GOMAXPROCS(0), func(i int) {
		out[i], errs[i] = trim(pic, image.Rect(0, 2*frameH*i, 2*frameW, 2*frameH*(i+1)))
	})
	return out, cmp.Or(errs...)
}

// screenshot draws a page with headless Chrome, at two pixels per CSS pixel;
// animations show their final state.
func screenshot(page []byte, baseDir, rootDir string, args ...string) ([]byte, error) {
	dir, err := os.MkdirTemp("", "orna-png-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	out := filepath.Join(dir, "page.png")
	if err := runChrome(page, baseDir, rootDir, out, append([]string{"--screenshot=" + out, "--force-device-scale-factor=2",
		"--hide-scrollbars", "--force-prefers-reduced-motion"}, args...)...); err != nil {
		return nil, err
	}
	return os.ReadFile(out)
}

func decodePNG(data []byte) (*image.NRGBA, error) {
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	pic, ok := img.(*image.NRGBA)
	if !ok {
		pic = image.NewNRGBA(img.Bounds())
		draw.Draw(pic, pic.Bounds(), img, img.Bounds().Min, draw.Src)
	}
	return pic, nil
}

// trim is the part r of a picture without its transparent border, as a PNG, or
// nil if there is nothing in it.
func trim(pic *image.NRGBA, r image.Rectangle) ([]byte, error) {
	r = r.Intersect(pic.Bounds())
	var used image.Rectangle
	for y := r.Min.Y; y < r.Max.Y; y++ {
		row := pic.Pix[pic.PixOffset(r.Min.X, y):pic.PixOffset(r.Max.X, y)] // not At: this looks at millions of pixels
		for x := range r.Dx() {
			if row[4*x+3] != 0 {
				used = used.Union(image.Rect(r.Min.X+x, y, r.Min.X+x+1, y+1))
			}
		}
	}
	if used.Empty() {
		return nil, nil
	}
	return encodeCut(pic, used)
}
