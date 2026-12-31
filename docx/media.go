package docx

import (
	"bytes"
	"cmp"
	"fmt"
	"image"
	_ "image/gif" // sizes of pictures
	_ "image/jpeg"
	_ "image/png"
	"net/url"
	"strconv"
	"strings"

	"github.com/ornadoc/ornadoc/core"
	"github.com/ornadoc/ornadoc/internal/ooxml"
)

// ---- Links ----

// findAnchors names a bookmark for every id on the page that a link leads to.
func (w *writer) findAnchors(root *node) {
	w.anchors = map[string]string{}
	ids := map[string]bool{}
	for n := range root.all {
		ids[n.attrs["id"]] = true
	}
	for n := range root.all {
		if id := inPage(n.attrs["href"]); id != "" && ids[id] && !skipped(n) && w.anchors[id] == "" {
			w.anchors[id] = fmt.Sprintf("link_%d", len(w.anchors)+1)
		}
	}
}

// inPage is the id a link like "#caf%C3%A9" leads to, or "".
func inPage(href string) string {
	id, ok := strings.CutPrefix(href, "#")
	if !ok {
		return ""
	}
	if plain, err := url.PathUnescape(id); err == nil {
		return plain
	}
	return id
}

// mark puts the bookmark of id here, if it has one.
func (w *writer) mark(id string) {
	name := w.anchors[id]
	switch {
	case name == "":
	case w.runs != nil:
		w.bookmark(name)
	default:
		w.marks = append(w.marks, name)
	}
}

func (w *writer) bookmark(name string) {
	w.made++
	fmt.Fprintf(w.runs, `<w:bookmarkStart w:id="%d" w:name="%s"/><w:bookmarkEnd w:id="%d"/>`, w.made, name, w.made)
}

// link is the attribute of <w:hyperlink> for an address: a web or mail
// address, or a place in the document. Other pages mean nothing in Word.
func (w *writer) link(href string) string {
	if name := w.anchors[inPage(href)]; name != "" {
		return `w:anchor="` + name + `"`
	}
	lower := strings.ToLower(href)
	if !strings.HasPrefix(lower, "https://") && !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "mailto:") {
		return ""
	}
	if _, err := url.Parse(href); err != nil || core.SafeLink(href, true) != nil {
		return "" // Word does not open a file with an address it cannot read
	}
	w.links = append(w.links, strings.ReplaceAll(href, " ", "%20"))
	return fmt.Sprintf(`r:id="rIdL%d"`, len(w.links))
}

// ---- Pictures ----

// drawn adds the picture of a chart, diagram or QR code, and reports whether
// n is one that is done. What cannot be drawn is written as text.
func (w *writer) drawn(n *node, p place) bool {
	kind := ""
	for _, k := range [][2]string{{"orna-chart", "chart"}, {"mermaid", "mermaid"}, {"qr", "qr"}} {
		if n.has(k[0]) {
			kind = k[1]
		}
	}
	if kind == "" {
		return false
	}
	alt := map[string]string{"chart": "Chart", "mermaid": "Diagram", "qr": "QR code"}[kind]
	if t := n.find("title"); t != nil {
		alt = t.content()
	} else if len(n.kids) > 0 && n.kids[0].has("orna-title") {
		alt = n.kids[0].content()
	}
	if data := w.draw(kind, n); data != nil {
		if kind != "qr" || n.tag != "span" {
			p.align, p.style = "center", "Figure"
		}
		w.picture(data, "png", alt, 2, p)
		return true
	}
	if kind != "chart" {
		return false
	}
	p.italic = true
	w.text("["+alt+"] "+chartText(n, alt), p)
	return true
}

// chartText is what a chart says: its labels, then the values of its bars and points.
func chartText(n *node, title string) string {
	var labels, values []string
	for k := range n.all {
		s := k.content()
		_, err := strconv.ParseFloat(s, 64)
		switch {
		case s == title:
		case k.tag == "title":
			values = append(values, s)
		case k.tag == "text" && err != nil: // the numbers are those of an axis
			labels = append(labels, s)
		}
	}
	out := strings.Join(labels, ", ")
	if len(values) > 0 {
		out += ": " + strings.Join(values, ", ")
	}
	return out
}

func (w *writer) image(n *node, p place) {
	src, alt := n.attrs["src"], n.attrs["alt"]
	if data, ext := ooxml.PictureFile(w.files, src); ext != "" {
		if w.picture(data, ext, alt, 1, p) {
			return
		}
	} else if _, err := w.files.File(src); err == nil { // svg, webp: a browser can draw it
		if data := w.draw("picture", n); data != nil && w.picture(data, "png", alt, 2, p) {
			return
		}
	}
	if link := w.link(src); link != "" && p.link == "" { // pictures are not loaded from the web
		p.link, p.underline = link, true
	}
	w.text(cmp.Or(alt, src), p)
}

// picture adds a picture; it has density pixels to a CSS pixel.
func (w *writer) picture(data []byte, ext, alt string, density int, p place) bool {
	size, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || format != ext || size.Width == 0 || size.Height == 0 {
		return false
	}
	wide, high := float64(size.Width)/float64(density), float64(size.Height)/float64(density)
	scale := min(1, float64(max(p.width-p.left, indent))/twipPerPx/wide, maxPicH/high)
	cx, cy := max(int(wide*scale*emuPerPx), 1), max(int(high*scale*emuPerPx), 1)
	w.pictures = append(w.pictures, picture{data, ext})
	w.made++
	w.run(fmt.Sprintf(`<w:drawing><wp:inline distT="0" distB="0" distL="0" distR="0"><wp:extent cx="%[1]d" cy="%[2]d"/><wp:docPr id="%[3]d" name="Picture %[3]d" descr="%[4]s"/>`+
		`<wp:cNvGraphicFramePr><a:graphicFrameLocks noChangeAspect="1"/></wp:cNvGraphicFramePr><a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/picture">`+
		`<pic:pic><pic:nvPicPr><pic:cNvPr id="%[3]d" name="Picture %[3]d"/><pic:cNvPicPr/></pic:nvPicPr><pic:blipFill><a:blip r:embed="rIdP%[5]d"/><a:stretch><a:fillRect/></a:stretch></pic:blipFill>`+
		`<pic:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="%[1]d" cy="%[2]d"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom></pic:spPr></pic:pic></a:graphicData></a:graphic></wp:inline></w:drawing>`,
		cx, cy, w.made, ooxml.Esc(alt), len(w.pictures)), p)
	w.spaced = false
	return true
}
