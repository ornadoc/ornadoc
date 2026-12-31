package docx

import (
	"cmp"
	"fmt"
	"strconv"
	"strings"
)

// box writes what is in n, in a box if n has a background or border: a table of one cell.
func (w *writer) box(n *node, p place) {
	css := w.css(n, boxStyles)
	shade := fill(css, p.fill)
	border, left := color(css["border"], p.fill), color(css["border-left"], p.fill)
	if shade == "" && border == "" && left == "" {
		w.children(n, p)
		return
	}
	p.look = p.look.apply(css)
	var lines string
	for _, side := range []string{"top", "left", "bottom", "right"} {
		switch {
		case side == "left" && left != "":
			lines += borderXML(side, 36, left)
		case border != "":
			lines += borderXML(side, 6, border)
		}
	}
	width := p.width - p.left
	inner := p
	inner.width, inner.left, inner.fill = width-2*boxPad, 0, cmp.Or(shade, p.fill)
	w.startTable(p, []int{width}, lines, boxPad, 120)
	w.out.WriteString(`<w:tr>`)
	w.cell(width, 1, shade, func() { w.children(n, inner) })
	w.out.WriteString(`</w:tr>`)
	w.endTable()
}

func borderXML(side string, size int, color string) string {
	return fmt.Sprintf(`<w:%s w:val="single" w:sz="%d" w:space="0" w:color="%s"/>`, side, size, color)
}

// startTable begins a table with columns of the given widths; pad and top are the room around text in a cell.
func (w *writer) startTable(p place, widths []int, borders string, pad, top int) {
	w.flush()
	if w.newPage && !w.inCell { // only a paragraph can start a page
		w.out.WriteString(`<w:p><w:pPr><w:pageBreakBefore/>` + thin + `</w:pPr></w:p>`)
		w.newPage = false
	}
	total := 0
	var grid strings.Builder
	for _, c := range widths {
		total += c
		fmt.Fprintf(&grid, `<w:gridCol w:w="%d"/>`, c)
	}
	if borders != "" {
		borders = `<w:tblBorders>` + borders + `</w:tblBorders>`
	}
	fmt.Fprintf(w.out, `<w:tbl><w:tblPr><w:tblW w:w="%d" w:type="dxa"/><w:tblInd w:w="%d" w:type="dxa"/>%s<w:tblLayout w:type="fixed"/>`+
		`<w:tblCellMar><w:top w:w="%d" w:type="dxa"/><w:left w:w="%d" w:type="dxa"/><w:bottom w:w="%d" w:type="dxa"/><w:right w:w="%d" w:type="dxa"/></w:tblCellMar></w:tblPr><w:tblGrid>%s</w:tblGrid>`,
		total, p.left, borders, top, pad, top/3, pad, grid.String())
}

// thin is the spacing of a paragraph that is only there because Word needs one.
const thin = `<w:spacing w:before="0" w:after="0" w:line="160" w:lineRule="exact"/>`

// endTable ends a table. A paragraph after it keeps it apart from the next one; Word also needs one at the end of a cell.
func (w *writer) endTable() {
	w.out.WriteString(`</w:tbl><w:p><w:pPr>` + thin + `</w:pPr></w:p>`)
}

// cell writes a table cell, filled by content.
func (w *writer) cell(width, span int, shade string, content func()) {
	var b strings.Builder
	outer, list, inCell := w.out, w.list, w.inCell
	w.out, w.list, w.inCell = &b, nil, true
	content()
	w.flush()
	w.out, w.list, w.inCell = outer, list, inCell
	fmt.Fprintf(w.out, `<w:tc><w:tcPr><w:tcW w:w="%d" w:type="dxa"/>`, width)
	if span > 1 {
		fmt.Fprintf(w.out, `<w:gridSpan w:val="%d"/>`, span)
	}
	if shade != "" {
		w.out.WriteString(shadeXML(shade))
	}
	w.out.WriteString(`</w:tcPr>`)
	if b.Len() == 0 {
		b.WriteString(`<w:p/>`)
	}
	w.out.WriteString(b.String() + `</w:tc>`)
}

func shadeXML(c string) string { return `<w:shd w:val="clear" w:color="auto" w:fill="` + c + `"/>` }

// tableRow is a row of a data table.
type tableRow struct {
	cells      []*node
	head, foot bool // foot: also of a group
}

func tableRows(n *node, section string) []tableRow {
	var out []tableRow
	for _, k := range n.kids {
		switch k.tag {
		case "thead", "tbody", "tfoot":
			out = append(out, tableRows(k, k.tag)...)
		case "tr":
			r := tableRow{head: section == "thead", foot: section == "tfoot" || k.has("orna-subtotal")}
			for _, c := range k.kids {
				if c.tag == "td" || c.tag == "th" {
					r.cells = append(r.cells, c)
				}
			}
			out = append(out, r)
		}
	}
	return out
}

func span(c *node) int {
	n, _ := strconv.Atoi(c.attrs["colspan"])
	return min(max(n, 1), maxCols)
}

// columnWidths shares width between the columns, by how much text each has.
func columnWidths(rows []tableRow, width int) []int {
	var weights []int
	for _, r := range rows {
		at := 0
		for _, c := range r.cells {
			for len(weights) < min(at+span(c), maxCols) {
				weights = append(weights, 5)
			}
			if span(c) == 1 && at < len(weights) {
				weights[at] = max(weights[at], min(len([]rune(strings.TrimSpace(c.content())))+2, 45))
			}
			at += span(c)
		}
	}
	total := 0
	for _, v := range weights {
		total += v
	}
	out := make([]int, len(weights))
	for i, v := range weights {
		out[i] = width * v / total
	}
	return out
}

func (w *writer) table(n *node, p place) {
	rows := tableRows(n, "")
	widths := columnWidths(rows, p.width-p.left)
	if len(widths) == 0 {
		return
	}
	line := color(w.vars["--border"], "")
	w.startTable(p, widths, borderXML("top", 4, line)+borderXML("bottom", 4, line)+borderXML("insideH", 4, line), 100, 60)
	cut := false
	for _, r := range rows {
		w.out.WriteString(`<w:tr><w:trPr><w:cantSplit/>`)
		if r.head {
			w.out.WriteString(`<w:tblHeader/>`)
		}
		w.out.WriteString(`</w:trPr>`)
		at := 0
		for _, c := range r.cells {
			if at+span(c) > len(widths) {
				cut = true
				break
			}
			w.dataCell(c, r, widths[at:at+span(c)], p)
			at += span(c)
		}
		for ; at < len(widths); at++ { // a short row
			w.cell(widths[at], 1, "", func() {})
		}
		w.out.WriteString(`</w:tr>`)
	}
	w.endTable()
	if cut {
		p.italic = true
		w.text(fmt.Sprintf("Word tables have at most %d columns: the others are left out.", maxCols), p)
	}
}

func (w *writer) dataCell(c *node, r tableRow, widths []int, p place) {
	css := w.css(c, classStyles)
	at := p
	at.look = at.look.apply(css)
	at.style, at.left, at.width = "TableText", 0, -200
	for _, v := range widths {
		at.width += v
	}
	at.bold = at.bold || r.head || r.foot || c.tag == "th"
	shade := fill(css, p.fill)
	if shade == "" && (r.head || r.foot) {
		shade = "F1F5F9"
	}
	at.fill = cmp.Or(shade, p.fill)
	w.cell(at.width+200, len(widths), shade, func() { w.children(c, at) })
}
