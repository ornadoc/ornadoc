package pptx

import (
	"fmt"
	"math"
	"strings"

	"github.com/ornadoc/ornadoc"
	"github.com/ornadoc/ornadoc/core"
	"github.com/ornadoc/ornadoc/internal/ooxml"
)

const emuPerPx = 9525 // a CSS pixel, 96 to the inch

// BuildPictures converts a deck to a .pptx file that looks exactly like its
// HTML: every slide is its picture from ornadoc.DrawSlides, width x height CSS
// pixels in size. A slide's text is the picture's description, for screen
// readers, and its web links can be clicked.
func BuildPictures(src []byte, o core.Options, width, height float64, images []ornadoc.SlideImage) ([]byte, error) {
	d, err := readDeck(src, o, nil)
	if err != nil {
		return nil, err
	}
	if len(images) != len(d.slides) {
		return nil, fmt.Errorf("the deck has %d slides, but %d were drawn", len(d.slides), len(images))
	}
	for i, img := range images {
		p := decodePicture(img.PNG, "png")
		if p == nil {
			return nil, fmt.Errorf("slide %d: not a picture", i+1)
		}
		p.alt = slideText(d.slides[i])
		d.slides[i] = &slide{shot: p, hot: img.Links}
	}
	d.bg = nil // part of the pictures
	d.w, d.h = int(math.Round(width))*emuPerPx, int(math.Round(height))*emuPerPx
	return write(d)
}

// slideText is the text of a slide, one paragraph or table row per line.
func slideText(s *slide) string {
	var lines []string
	if s.title != nil {
		lines = append(lines, plain(s.title))
	}
	for _, it := range s.items {
		for _, p := range it.paras {
			lines = append(lines, plain(p.runs))
		}
		for _, row := range it.tbl {
			lines = append(lines, strings.Join(row, ", "))
		}
		if it.pic != nil {
			lines = append(lines, it.pic.alt)
		}
	}
	return strings.Join(lines, "\n")
}

// shotXML is a slide that is one picture, with an invisible shape over each link.
func shotXML(s *slide, w, h int) string {
	var b strings.Builder
	fmt.Fprintf(&b, `<p:pic><p:nvPicPr><p:cNvPr id="2" name="Slide" descr="%s"/><p:cNvPicPr><a:picLocks noChangeAspect="1"/></p:cNvPicPr><p:nvPr/></p:nvPicPr>`+
		`<p:blipFill><a:blip r:embed="rIdP1"/><a:stretch><a:fillRect/></a:stretch></p:blipFill><p:spPr>%s<a:prstGeom prst="rect"><a:avLst/></a:prstGeom></p:spPr></p:pic>`,
		ooxml.Esc(s.shot.alt), xfrm(box{0, 0, w, h}))
	emu := func(px float64, limit int) int { return int(min(max(px*emuPerPx, 0), float64(limit))) }
	for i, l := range s.hot {
		x, y := emu(l.X, w), emu(l.Y, h)
		r := box{x, y, emu(l.X+l.W, w) - x, emu(l.Y+l.H, h) - y}
		n := 0
		if r.w > 0 && r.h > 0 { // else outside the slide
			n = (&builder{s: s}).link(l.URL)
		}
		if n == 0 {
			continue
		}
		// Fully transparent, not unfilled: only the outline of an unfilled shape can be clicked.
		fmt.Fprintf(&b, `<p:sp><p:nvSpPr><p:cNvPr id="%d" name="Link %d" descr="%s"><a:hlinkClick r:id="rIdL%d"/></p:cNvPr><p:cNvSpPr/><p:nvPr/></p:nvSpPr><p:spPr>%s<a:prstGeom prst="rect"><a:avLst/></a:prstGeom>`+
			`<a:solidFill><a:srgbClr val="FFFFFF"><a:alpha val="0"/></a:srgbClr></a:solidFill><a:ln><a:noFill/></a:ln></p:spPr></p:sp>`, i+3, n, ooxml.Esc(l.URL), n, xfrm(r))
	}
	return b.String()
}
