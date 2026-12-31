package ornadoc

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"image"
	"image/draw"
	"image/png"
	"math"
	"regexp"
	"runtime"
	"slices"
	"sync/atomic"

	"github.com/ornadoc/ornadoc/internal/parallel"
)

// SlideImage is a slide as a browser shows it.
type SlideImage struct {
	PNG   []byte // two pixels per CSS pixel
	Links []SlideLink
}

// SlideLink is where a web or mail link is on a slide, in CSS pixels.
type SlideLink struct {
	URL        string
	X, Y, W, H float64
}

// Slide sizes PowerPoint can hold: 1 to 56 inches, in CSS pixels.
const minSlidePx, maxSlidePx = 96, 5376

// slideFrameHTML shows %[4]d slides of the page from slide %[3]d on, one below
// the other. Each is in a frame of exactly the slide's size (headless Chrome
// takes some of the window's height for itself, which would change vh units), without the slide counter or what plugins add
// around the deck. The framed page writes the place of every slide's links on
// the outer <html>, again and again as scripts (math, diagrams) can move them.
const slideFrameHTML = `<style>body>:not(.orna-deck):not(iframe){display:none!important}</style>
<script>(function(){if(self===top){document.body.replaceChildren();for(var i=0;i<%[4]d;i++){var f=document.createElement("iframe");f.src=location.pathname+"?slide#"+(%[3]d+i);
f.style.cssText="position:fixed;left:0;top:"+i*%[2]d+"px;border:0;width:%[1]dpx;height:%[2]dpx";document.body.append(f)}return}
function links(){parent.document.documentElement.setAttribute("data-orna-links",JSON.stringify([].map.call(document.querySelectorAll(".orna-slide"),function(s){
var out=[];s.querySelectorAll("a[href]").forEach(function(a){var u=a.getAttribute("href");if(!/^(https?:|mailto:)/i.test(u))return;
[].forEach.call(a.getClientRects(),function(r){out.push({URL:u,X:r.left,Y:r.top,W:r.width,H:r.height})})});return out})))}
links();setInterval(links,500)})()</script>`

var slideLinksRe = regexp.MustCompile(`data-orna-links="([^"]*)"`)

// slideTag starts every slide of a rendered deck.
const slideTag = `<section class="orna-slide">`

// maxShotPx is the highest window Chrome makes a picture of: 16384 pixels, two per CSS pixel.
const maxShotPx = 8192

// DrawSlides draws every slide of a rendered deck with headless Chrome, at the
// deck's own size (core.SlideSize). Files load as in HTMLToPDFRoot.
func DrawSlides(page []byte, width, height float64, baseDir, rootDir string) ([]SlideImage, error) {
	if !(min(width, height) >= minSlidePx && max(width, height) <= maxSlidePx) {
		return nil, errors.New("slides must be 1 to 56 inches wide and high")
	}
	out := make([]SlideImage, bytes.Count(page, []byte(slideTag)))
	d := slideDrawer{page: withDesktopFont(page), w: int(math.Round(width)), h: int(math.Round(height)), baseDir: baseDir, rootDir: rootDir}
	// One Chrome finds the links while the others draw, each a part of the deck.
	const windowRoom = 200
	others := max(parallel.Chromes()-1, 1)
	size := max(min((len(out)+others-1)/others, (maxShotPx-windowRoom)/d.h), 1)
	parts := slices.Collect(slices.Chunk(out, size))
	var links [][]SlideLink
	errs := make([]error, 1+len(parts))
	var failed atomic.Bool // the export fails: do not draw the other slides
	parallel.Do(len(errs), parallel.Chromes(), func(i int) {
		switch {
		case failed.Load():
			return
		case i == 0:
			links, errs[i] = d.links(d.h + windowRoom)
		default:
			errs[i] = d.draw(parts[i-1], (i-1)*size, d.h*len(parts[i-1])+windowRoom)
		}
		if errs[i] != nil {
			failed.Store(true)
		}
	})
	if err := cmp.Or(errs...); err != nil {
		return nil, err
	}
	if len(links) != len(out) {
		return nil, fmt.Errorf("chrome shows %d slides, the page has %d", len(links), len(out))
	}
	for i := range out {
		out[i].Links = links[i]
	}
	return out, nil
}

type slideDrawer struct {
	page             []byte
	w, h             int // of a slide
	baseDir, rootDir string
}

// framed is a page with n slides from slide first on, which counts from 0.
func (d slideDrawer) framed(first, n int) []byte {
	return BeforeBodyEnd(d.page, fmt.Sprintf(slideFrameHTML, d.w, d.h, first+1, n))
}

func (d slideDrawer) window(height int) string {
	return fmt.Sprintf("--window-size=%d,%d", d.w, height)
}

// links finds the links of every slide.
func (d slideDrawer) links(window int) ([][]SlideLink, error) {
	dom, err := chromeOutput(d.framed(0, 1), d.baseDir, d.rootDir, d.window(window), "--force-prefers-reduced-motion", "--dump-dom")
	if err != nil {
		return nil, err
	}
	m := slideLinksRe.FindSubmatch(dom)
	if m == nil {
		return nil, errors.New("chrome did not show the slides")
	}
	var links [][]SlideLink
	if err := json.Unmarshal([]byte(html.UnescapeString(string(m[1]))), &links); err != nil {
		return nil, fmt.Errorf("slide links: %w", err)
	}
	return links, nil
}

// draw makes the pictures of the slides from first on, in one Chrome.
func (d slideDrawer) draw(slides []SlideImage, first, window int) error {
	name := fmt.Sprintf("slides %d to %d", first+1, first+len(slides))
	data, err := screenshot(d.framed(first, len(slides)), d.baseDir, d.rootDir, d.window(window))
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	if all := image.Rect(0, 0, 2*d.w, 2*d.h*len(slides)); !all.In(img.Bounds()) {
		return fmt.Errorf("%s: chrome drew %v, want at least %v", name, img.Bounds().Size(), all.Size())
	}
	errs := make([]error, len(slides))
	parallel.Do(len(slides), runtime.GOMAXPROCS(0), func(i int) {
		slides[i].PNG, errs[i] = encodeCut(img, image.Rect(0, 2*d.h*i, 2*d.w, 2*d.h*(i+1)))
	})
	return cmp.Or(errs...)
}

// encodeCut is the part r of img as a PNG.
func encodeCut(img image.Image, r image.Rectangle) ([]byte, error) {
	cut := image.NewNRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	draw.Draw(cut, cut.Bounds(), img, r.Min, draw.Src)
	var buf bytes.Buffer
	if err := png.Encode(&buf, cut); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
