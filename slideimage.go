package ornadoc

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"image"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"regexp"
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

// slideFrameHTML shows slide %[3]d of the page in a frame of exactly the
// slide's size (headless Chrome takes some of the window's height for itself,
// which would change vh units), without the slide counter or what plugins add
// around the deck. The framed page writes the place of every slide's links on
// the outer <html>, again and again as scripts (math, diagrams) can move them.
const slideFrameHTML = `<style>body>:not(.orna-deck):not(iframe){display:none!important}</style>
<script>(function(){if(self===top){var f=document.createElement("iframe");f.src=location.pathname+"?slide#%[3]d";
f.style.cssText="position:fixed;left:0;top:0;border:0;width:%[1]dpx;height:%[2]dpx";document.body.replaceChildren(f);return}
function links(){parent.document.documentElement.setAttribute("data-orna-links",JSON.stringify([].map.call(document.querySelectorAll(".orna-slide"),function(s){
var out=[];s.querySelectorAll("a[href]").forEach(function(a){var u=a.getAttribute("href");if(!/^(https?:|mailto:)/i.test(u))return;
[].forEach.call(a.getClientRects(),function(r){out.push({URL:u,X:r.left,Y:r.top,W:r.width,H:r.height})})});return out})))}
links();setInterval(links,500)})()</script>`

var slideLinksRe = regexp.MustCompile(`data-orna-links="([^"]*)"`)

// DrawSlides draws every slide of a rendered deck with headless Chrome, at the
// deck's own size (core.SlideSize). Files load as in HTMLToPDFRoot.
// shortcut: Chrome starts once per slide, about half a second each; drive one Chrome over DevTools if long decks get slow.
func DrawSlides(page []byte, width, height float64, baseDir, rootDir string) ([]SlideImage, error) {
	if !(min(width, height) >= minSlidePx && max(width, height) <= maxSlidePx) {
		return nil, errors.New("slides must be 1 to 56 inches wide and high")
	}
	page = withDesktopFont(page)
	w, h := int(math.Round(width)), int(math.Round(height))
	framed := func(n int) []byte { return BeforeBodyEnd(page, fmt.Sprintf(slideFrameHTML, w, h, n)) }
	window := []string{fmt.Sprintf("--window-size=%d,%d", w, h+200), "--force-prefers-reduced-motion"} // animations show their final state
	dom, err := chromeOutput(framed(1), baseDir, rootDir, append(window, "--dump-dom")...)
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
	dir, err := os.MkdirTemp("", "orna-slides-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	out := make([]SlideImage, len(links))
	for i := range links {
		file := filepath.Join(dir, fmt.Sprintf("%d.png", i+1))
		if err := runChrome(framed(i+1), baseDir, rootDir, file, append(window, "--screenshot="+file, "--force-device-scale-factor=2", "--hide-scrollbars")...); err != nil {
			return nil, fmt.Errorf("slide %d: %w", i+1, err)
		}
		data, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		if data, err = cropPNG(data, image.Rect(0, 0, 2*w, 2*h)); err != nil {
			return nil, fmt.Errorf("slide %d: %w", i+1, err)
		}
		out[i] = SlideImage{PNG: data, Links: links[i]}
	}
	return out, nil
}

// cropPNG cuts r out of a picture.
func cropPNG(data []byte, r image.Rectangle) ([]byte, error) {
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if !r.In(img.Bounds()) {
		return nil, fmt.Errorf("chrome drew %v, want at least %v", img.Bounds().Size(), r.Size())
	}
	return encodeCut(img, r)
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
