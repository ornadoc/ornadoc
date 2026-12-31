package docx

import (
	"cmp"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/ornadoc/ornadoc/core"
	"github.com/ornadoc/ornadoc/internal/ooxml"
)

const (
	bodySize  = 11.0     // points
	bodyColor = "1F2933" // text without a color of its own
	emuPerPx  = 9525     // a CSS pixel, 96 to the inch
	twipPerPx = 15       // Word measures pages and tables in twentieths of a point
	indent    = 360      // twips, of a list level
	boxPad    = 200      // twips, left and right in a box
	maxPicH   = 860      // pixels: a picture leaves room for text on its page
	maxCols   = 63       // Word does not open tables with more columns
)

// writer turns the elements of a page into Word's paragraphs and tables.
type writer struct {
	out    *strings.Builder // the page, or the table cell that is being filled
	runs   *strings.Builder // the open paragraph, or nil
	open   place            // where the open paragraph began
	list   *item            // the list item whose bullet or number the next paragraph gets
	spaced bool             // the open paragraph ends with a space
	breaks int              // line ends in code that wait for more code
	inCell bool

	newPage bool              // the next paragraph starts a page
	slides  int               // slides seen
	anchors map[string]string // the bookmark of every id that something links to
	marks   []string          // bookmarks for the next paragraph
	made    int               // bookmarks and pictures made, for their numbers

	vars     map[string]string
	files    *core.Files
	draw     func(kind string, n *node) []byte
	links    []string // targets of links
	pictures []picture
	starts   []int // what each numbered list starts at
}

type picture struct {
	data []byte
	ext  string
}

type item struct{ list, level int }

// place is where text goes, and how it looks there.
type place struct {
	look
	style string // paragraph style
	left  int    // indent
	level int    // of lists
	width int    // room for tables and pictures
	fill  string // color of the box around
	code  bool   // spaces and line ends count
	keep  bool   // on one page with the next paragraph
}

// inlineTags are the elements that are part of a line of text.
var inlineTags = map[string]bool{"a": true, "abbr": true, "b": true, "br": true, "button": true, "cite": true, "code": true, "del": true, "em": true, "i": true,
	"img": true, "input": true, "ins": true, "kbd": true, "label": true, "mark": true, "q": true, "s": true, "small": true, "span": true, "strong": true, "sub": true, "sup": true, "time": true, "u": true, "wbr": true}

// skipped are elements that only work on a web page.
func skipped(n *node) bool {
	switch n.tag {
	case "svg", "iframe", "video", "audio", "template", "object":
		return true
	case "input":
		return n.attrs["type"] != "checkbox"
	case "button":
		return !n.has("orna-sort")
	}
	_, hidden := n.attrs["hidden"]
	return hidden || n.has("orna-nav") || n.has("orna-search") || n.has("orna-table-count") || n.has("footnote-backref")
}

func (w *writer) children(n *node, p place) {
	for _, k := range n.kids {
		if k.tag == "" {
			w.text(k.text, p)
			continue
		}
		w.element(k, p)
	}
}

func (w *writer) element(n *node, p place) {
	if skipped(n) {
		return
	}
	block := !inlineTags[n.tag] || n.has("orna-card")
	if block {
		w.flush()
		defer w.flush()
	}
	w.mark(n.attrs["id"])
	css := w.css(n, classStyles)
	if w.drawn(n, p) {
		return
	}
	p.look = p.look.apply(css)
	if block {
		w.block(n, css, p)
		return
	}
	w.inline(n, css, p)
}

func (w *writer) inline(n *node, css map[string]string, p place) {
	switch n.tag {
	case "br":
		w.run(`<w:br/>`, p)
		w.spaced = true
		return
	case "img":
		w.image(n, p)
		return
	case "input":
		if _, ok := n.attrs["checked"]; ok {
			w.text("☑", p)
		} else {
			w.text("☐", p)
		}
		return
	case "strong", "b":
		p.bold = true
	case "em", "i", "cite":
		p.italic = p.italic || !n.has("orna-icon")
	case "del", "s":
		p.strike = true
	case "u", "ins":
		p.underline = true
	case "sup":
		p.vert = "superscript"
	case "sub":
		p.vert = "subscript"
	case "code", "kbd":
		if p.mono = true; !p.code && n.tag == "code" && p.fill == "" && !n.has("orna-api-path") {
			p.look.mark = "F1F5F9"
		}
	case "a":
		p = w.anchor(n, css, p)
	}
	if n.has("qr") && len(n.kids) == 0 { // not drawn: the text of the code
		w.text(n.attrs["data-label"], p)
	}
	if n.has("orna-math") {
		w.math(n, p)
		return
	}
	p.look.mark = cmp.Or(fill(css, p.fill), p.look.mark)
	padded := p.look.mark != "" && (n.has("orna-badge") || n.has("orna-button") || n.has("orna-api-method"))
	if padded {
		w.text("\u00a0", p)
	}
	w.children(n, p)
	if padded {
		w.text("\u00a0", p)
	}
}

// anchor is the place inside a link.
func (w *writer) anchor(n *node, css map[string]string, p place) place {
	p.link = w.link(n.attrs["href"])
	switch {
	case n.has("orna-button"):
		p.bold = true
		p.look.mark = color(w.vars["--accent"], "")
		if css["color"] == "" {
			p.color = color(w.vars["--on-accent"], "")
		}
	case p.link != "" && !n.has("orna-card") && css["color"] == "":
		p.color, p.underline = color(w.vars["--accent"], ""), p.vert == ""
	}
	return p
}

func (w *writer) math(n *node, p place) {
	p.mono = true
	tex := strings.TrimSpace(n.content())
	for _, d := range [][2]string{{`\(`, `\)`}, {`\[`, `\]`}} {
		tex = strings.TrimSuffix(strings.TrimPrefix(tex, d[0]), d[1])
	}
	w.text(tex, p)
}

func (w *writer) block(n *node, css map[string]string, p place) {
	switch {
	case n.has("orna-pagebreak"):
		w.newPage = true
		return
	case n.has("orna-math"):
		p.align = "center"
		w.math(n, p)
		return
	case n.has("orna-slide"):
		w.newPage = w.newPage || w.slides > 0
		w.slides++
	case n.has("orna-title"), n.has("orna-tab-title"), n.tag == "summary":
		p.bold, p.keep = true, true
	}
	switch n.tag {
	case "h1", "h2", "h3", "h4", "h5", "h6":
		p.style = "Heading" + n.tag[1:]
		p.size = points(css["font-size"], bodySize) // not that of the box around it
		w.children(n, p)
	case "ul", "ol":
		w.items(n, p)
	case "blockquote":
		p.style, p.left = "Quote", p.left+indent
		w.children(n, p)
	case "pre":
		p.style, p.code, p.mono, p.align = "Code", true, true, "left"
		p.fill = cmp.Or(fill(css, p.fill), "F1F5F9")
		w.children(n, p)
	case "hr":
		w.paragraph(p)
	case "table":
		w.table(n, p)
	case "figcaption":
		p.style = "Caption"
		w.children(n, p)
	case "a": // a card that is a link
		w.box(n, w.anchor(n, css, p))
	case "figure":
		if share, ok := strings.CutSuffix(css["width"], "%"); ok {
			if v, err := strconv.ParseFloat(share, 64); err == nil && v > 0 && v < 100 {
				p.width = int(float64(p.width) * v / 100)
			}
		}
		w.children(n, p)
	case "p":
		w.children(n, p)
	default:
		if n.has("orna-api-line") { // laid out with gaps on the page
			for _, k := range n.kids {
				w.element(k, p)
				w.text(" ", p)
			}
			return
		}
		w.box(n, p)
		if n.has("orna-cover") && !w.inCell {
			w.newPage = true
		}
	}
}

// items writes a list. A table of contents has no bullets.
func (w *writer) items(n *node, p place) {
	id := 0 // bullets
	if n.tag == "ol" {
		start, err := strconv.Atoi(n.attrs["start"])
		if err != nil || start < 0 {
			start = 1
		}
		w.starts = append(w.starts, min(start, 32767))
		id = len(w.starts)
	}
	level := p.level
	p.level++
	for _, li := range n.kids {
		if li.tag != "li" {
			continue
		}
		at := p
		if depth, ok := strings.CutPrefix(li.attrs["class"], "orna-toc-"); ok {
			d, _ := strconv.Atoi(depth)
			at.left += indent * max(d-2, 0)
			at.style = "Contents"
		} else {
			at.left += indent
			if box := li.find("input"); box == nil || box.attrs["type"] != "checkbox" {
				w.list = &item{id, min(level, 8)}
			}
		}
		w.element(li, at)
		w.list = nil
	}
}

// ---- Paragraphs and text ----

// paragraph opens a paragraph.
func (w *writer) paragraph(p place) {
	w.runs, w.open, w.spaced, w.breaks = &strings.Builder{}, p, true, 0
	for _, m := range w.marks {
		w.bookmark(m)
	}
	w.marks = nil
}

// flush ends the open paragraph.
func (w *writer) flush() {
	if w.runs == nil {
		return
	}
	p := w.open
	var b strings.Builder
	b.WriteString(`<w:p><w:pPr>`)
	if p.style != "" {
		b.WriteString(`<w:pStyle w:val="` + p.style + `"/>`)
	}
	if p.keep {
		b.WriteString(`<w:keepNext/>`)
	}
	if w.newPage && !w.inCell {
		b.WriteString(`<w:pageBreakBefore/>`)
		w.newPage = false
	}
	if w.list != nil {
		fmt.Fprintf(&b, `<w:numPr><w:ilvl w:val="%d"/><w:numId w:val="%d"/></w:numPr>`, w.list.level, w.list.list+1)
	}
	if w.runs.Len() == 0 { // <hr>
		b.WriteString(`<w:pBdr>` + borderXML("bottom", 6, color(w.vars["--border"], "")) + `</w:pBdr>`)
	}
	if p.code {
		b.WriteString(shadeXML(p.fill))
	}
	if p.left > 0 {
		fmt.Fprintf(&b, `<w:ind w:left="%d"`, p.left)
		if w.list != nil {
			fmt.Fprintf(&b, ` w:hanging="%d"`, indent)
		}
		b.WriteString(`/>`)
	}
	if p.align != "" && p.align != "left" {
		b.WriteString(`<w:jc w:val="` + p.align + `"/>`)
	}
	w.out.WriteString(b.String() + `</w:pPr>` + w.runs.String() + `</w:p>`)
	w.runs, w.list = nil, nil
}

var spaceRe = regexp.MustCompile(`[ \t\r\n]+`)

// text adds text to the open paragraph, or to a new one.
func (w *writer) text(s string, p place) {
	if p.code {
		w.codeText(s, p)
		return
	}
	s = spaceRe.ReplaceAllString(s, " ")
	if w.runs == nil && s == " " {
		return
	}
	if w.runs == nil {
		w.paragraph(p)
	}
	if w.spaced {
		s = strings.TrimPrefix(s, " ")
	}
	if s == "" {
		return
	}
	w.spaced = strings.HasSuffix(s, " ")
	w.run(textXML(s), p)
}

func textXML(s string) string { return `<w:t xml:space="preserve">` + ooxml.Esc(s) + `</w:t>` }

// codeText keeps spaces and line ends, but not the line ends after the last line.
func (w *writer) codeText(s string, p place) {
	for i, l := range strings.Split(strings.ReplaceAll(s, "\r", ""), "\n") {
		if i > 0 {
			w.breaks++
		}
		if l == "" {
			continue
		}
		if w.runs == nil {
			w.paragraph(p)
			w.breaks = 0
		}
		in := strings.Repeat(`<w:br/>`, w.breaks)
		w.breaks = 0
		for j, part := range strings.Split(l, "\t") {
			if j > 0 {
				in += `<w:tab/>`
			}
			if part != "" {
				in += textXML(part)
			}
		}
		w.run(in, p)
	}
}

// run adds a run: text, a line break or a picture.
func (w *writer) run(in string, p place) {
	if w.runs == nil {
		w.paragraph(p)
	}
	r := `<w:r>` + w.lookXML(p) + in + `</w:r>`
	if p.link != "" {
		r = `<w:hyperlink ` + p.link + `>` + r + `</w:hyperlink>`
	}
	w.runs.WriteString(r)
}

// lookXML is a run's formatting. Word needs these elements in this order.
func (w *writer) lookXML(p place) string {
	var b strings.Builder
	flag := func(on bool, tag string) {
		if on {
			b.WriteString(`<w:` + tag + `/>`)
		}
	}
	if p.mono {
		b.WriteString(`<w:rFonts w:ascii="Consolas" w:hAnsi="Consolas" w:cs="Consolas"/>`)
	}
	flag(p.bold, "b")
	flag(p.italic, "i")
	flag(p.caps, "caps")
	flag(p.strike, "strike")
	behind, text := cmp.Or(p.look.mark, p.fill), cmp.Or(p.color, bodyColor)
	if !readable(text, behind) {
		if text = "FFFFFF"; !readable(text, behind) {
			text = bodyColor
		}
	}
	if text != bodyColor {
		b.WriteString(`<w:color w:val="` + text + `"/>`)
	}
	if p.size > 0 {
		fmt.Fprintf(&b, `<w:sz w:val="%d"/>`, int(p.size*2))
	}
	if p.underline {
		b.WriteString(`<w:u w:val="single"/>`)
	}
	if p.look.mark != "" {
		b.WriteString(shadeXML(p.look.mark))
	}
	if p.vert != "" {
		b.WriteString(`<w:vertAlign w:val="` + p.vert + `"/>`)
	}
	if b.Len() == 0 {
		return ""
	}
	return `<w:rPr>` + b.String() + `</w:rPr>`
}
