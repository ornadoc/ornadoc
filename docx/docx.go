// Package docx exports a rendered Ornadoc document as an editable Word file,
// which Google Docs, LibreOffice and Pages open too. It reads the finished
// page, so every block, include, template and table is in it: text, headings,
// lists, tables, links and pictures become Word's own, a block with a
// background becomes a shaded box, and charts and diagrams become pictures.
// The layout is simpler than the page's: grids are one column, and pages are
// white in every theme.
package docx

import (
	"cmp"
	"fmt"
	"math"
	"strings"

	"github.com/ornadoc/ornadoc/core"
	"github.com/ornadoc/ornadoc/internal/ooxml"
)

// Draw turns a page that shows one chart, diagram or picture into a PNG at two
// pixels per CSS pixel, trimmed to what it shows, as ornadoc.HTMLToPNG does.
// kind is "chart", "mermaid", "qr" or "picture". On an error it is exported as text.
type Draw func(kind string, page []byte) ([]byte, error)

// Build converts a page rendered with the options o to a .docx file. Without
// draw, charts and diagrams are text.
func Build(page *core.Result, o core.Options, draw Draw) ([]byte, error) {
	head, content, tail, err := splitPage(string(page.HTML))
	if err != nil {
		return nil, err
	}
	root, err := parse(content)
	if err != nil {
		return nil, err
	}
	vars, err := themeVars(page.Meta)
	if err != nil {
		return nil, err
	}
	w := &writer{out: &strings.Builder{}, vars: vars, files: core.NewFiles(o)}
	plainHead, plainTail := noScripts(head), noScripts(tail)
	w.draw = func(kind string, n *node) []byte {
		if draw == nil {
			return nil
		}
		head, tail := head, tail
		if kind == "chart" || kind == "picture" { // finished without scripts, which are megabytes to load
			head, tail = plainHead, plainTail
		}
		png, err := draw(kind, []byte(head+drawCSS(vars)+`<main class="orna-page orna-deck"><section class="orna-slide"><div id="orna-drawn">`+n.src+`</div></section></main>`+tail))
		if err != nil {
			return nil // Draw's owner reports it
		}
		return png
	}
	paper := pageSetup(page.Meta)
	w.findAnchors(root)
	w.children(root, place{width: paper.w - paper.left - paper.right})
	w.flush()
	return w.file(page.Meta, paper)
}

// drawCSS shows the one thing on a page that is drawn on white paper, in the
// light theme's colors, and no larger than the window it is drawn in.
func drawCSS(vars map[string]string) string {
	var b strings.Builder
	b.WriteString(`<style>:root:root:root:root{color-scheme:light!important`)
	for _, k := range []string{"text", "muted", "surface", "surface-2", "border", "page-bg", "accent"} {
		b.WriteString(";--" + k + ":" + vars["--"+k])
	}
	b.WriteString(`}html,body,.orna-page.orna-page{background:none!important;color:var(--text);max-width:none;margin:0;padding:0}` +
		`.orna-slide.orna-slide{display:block;position:static;transform:none;visibility:visible;width:780px;height:auto;padding:10px;font-size:16px}#orna-drawn{width:760px}#orna-drawn>*{margin:0}#orna-drawn :is(svg,img){max-height:660px}</style>`)
	return b.String()
}

// paper is the size and margins of the pages, in twips.
type paper struct{ w, h, top, right, bottom, left int }

// minMargin is the least room at the edges: pages designed without any run to the edge of the paper, text should not.
const minMargin = 567 // 1 cm

func pageSetup(meta map[string]string) paper {
	size := meta["page-size"]
	if size == "" || meta["layout"] == "slides" {
		size = "A4"
	}
	w, h := core.SlideSize(size)
	m := strings.Fields(cmp.Or(meta["margin"], "16mm 18mm"))
	// CSS order: top, right, bottom, left; the missing ones are those across.
	for len(m) < 4 {
		m = append(m, m[max(len(m)-2, 0)])
	}
	side := func(i int, room float64) int {
		return min(max(int(points(m[i], bodySize)*20), minMargin), int(room*twipPerPx/3))
	}
	// Word's limit is 22 inches.
	return paper{min(int(math.Round(w*twipPerPx)), 31680), min(int(math.Round(h*twipPerPx)), 31680), side(0, h), side(1, w), side(2, h), side(3, w)}
}

const (
	wordNS = `xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" xmlns:r="` + ooxml.RelNS + `" xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing"` +
		` xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:pic="http://schemas.openxmlformats.org/drawingml/2006/picture"`
	wordType = "application/vnd.openxmlformats-officedocument.wordprocessingml."
)

func rel(id, kind, target string) string {
	return `<Relationship Id="` + id + `" Type="` + ooxml.RelNS + `/` + kind + `" Target="` + target + `"/>`
}

// file puts the parts together.
func (w *writer) file(meta map[string]string, p paper) ([]byte, error) {
	z := ooxml.NewWriter()
	rels := rel("rIdS", "styles", "styles.xml") + rel("rIdN", "numbering", "numbering.xml") + rel("rIdT", "settings", "settings.xml")
	var types, refs string
	for _, part := range []string{"header", "footer"} {
		s := marginText(meta, part, p)
		if s == "" {
			continue
		}
		tag := map[string]string{"header": "hdr", "footer": "ftr"}[part]
		z.XML("word/"+part+"1.xml", `<w:`+tag+` `+wordNS+`>`+s+`</w:`+tag+`>`)
		types += `<Override PartName="/word/` + part + `1.xml" ContentType="` + wordType + part + `+xml"/>`
		rels += rel("rId"+tag, part, part+"1.xml")
		refs += `<w:` + part + `Reference w:type="default" r:id="rId` + tag + `"/>`
	}
	var links strings.Builder // a long document has thousands
	for i, l := range w.links {
		fmt.Fprintf(&links, `<Relationship Id="rIdL%d" Type="%s/hyperlink" Target="%s" TargetMode="External"/>`, i+1, ooxml.RelNS, ooxml.Esc(l))
	}
	rels += links.String()
	exts := map[string]bool{}
	for i, pic := range w.pictures {
		name := fmt.Sprintf("media/image%d.%s", i+1, pic.ext)
		z.Add("word/"+name, pic.data)
		exts[pic.ext] = true
		rels += rel(fmt.Sprintf("rIdP%d", i+1), "image", name)
	}
	orient := ""
	if p.w > p.h {
		orient = ` w:orient="landscape"`
	}
	z.XML("word/document.xml", `<w:document `+wordNS+`><w:body>`+w.out.String()+fmt.Sprintf(
		`<w:sectPr>%s<w:pgSz w:w="%d" w:h="%d"%s/><w:pgMar w:top="%d" w:right="%d" w:bottom="%d" w:left="%d" w:header="400" w:footer="400" w:gutter="0"/></w:sectPr></w:body></w:document>`,
		refs, p.w, p.h, orient, p.top, p.right, p.bottom, p.left))
	z.XML("word/_rels/document.xml.rels", ooxml.Rels(rels))
	z.XML("word/styles.xml", stylesXML(meta, w.vars))
	z.XML("word/numbering.xml", numberingXML(w.starts))
	z.XML("word/settings.xml", `<w:settings `+wordNS+`><w:defaultTabStop w:val="480"/><w:compat><w:compatSetting w:name="compatibilityMode" w:uri="http://schemas.microsoft.com/office/word" w:val="15"/></w:compat></w:settings>`)
	z.XML("docProps/core.xml", `<cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>`+ooxml.Esc(meta["title"])+`</dc:title></cp:coreProperties>`)
	z.XML("_rels/.rels", ooxml.Rels(rel("rId1", "officeDocument", "word/document.xml")+
		`<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/package/2006/relationships/metadata/core-properties" Target="docProps/core.xml"/>`))
	z.XML("[Content_Types].xml", `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">`+
		`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/>`+ooxml.PictureTypes(exts)+
		`<Override PartName="/word/document.xml" ContentType="`+wordType+`document.main+xml"/>`+
		`<Override PartName="/word/styles.xml" ContentType="`+wordType+`styles+xml"/>`+
		`<Override PartName="/word/numbering.xml" ContentType="`+wordType+`numbering+xml"/>`+
		`<Override PartName="/word/settings.xml" ContentType="`+wordType+`settings+xml"/>`+types+
		`<Override PartName="/docProps/core.xml" ContentType="application/vnd.openxmlformats-package.core-properties+xml"/></Types>`)
	return z.Bytes()
}

// marginText is the page's header or footer: front matter header-left, header and header-right, with {page}, {pages} and {title}.
func marginText(meta map[string]string, part string, p paper) string {
	left, center, right := meta[part+"-left"], meta[part], meta[part+"-right"]
	if left+center+right == "" || meta["layout"] == "slides" {
		return ""
	}
	fields := strings.NewReplacer("{page}", "\x00PAGE\x00", "{pages}", "\x00NUMPAGES\x00", "{title}", meta["title"])
	var b strings.Builder
	width := p.w - p.left - p.right
	fmt.Fprintf(&b, `<w:p><w:pPr><w:pStyle w:val="Margin"/><w:tabs><w:tab w:val="center" w:pos="%d"/><w:tab w:val="right" w:pos="%d"/></w:tabs></w:pPr>`, width/2, width)
	for i, s := range []string{left, center, right} {
		if i > 0 {
			b.WriteString(`<w:r><w:tab/></w:r>`)
		}
		for j, t := range strings.Split(core.ExpandVars(fields.Replace(s), meta), "\x00") {
			switch {
			case t == "":
			case j%2 == 1:
				b.WriteString(`<w:fldSimple w:instr=" ` + t + ` "><w:r><w:t>1</w:t></w:r></w:fldSimple>`)
			default:
				b.WriteString(`<w:r>` + textXML(t) + `</w:r>`)
			}
		}
	}
	return b.String() + `</w:p>`
}

func stylesXML(meta, vars map[string]string) string {
	own, _ := core.ThemeColors(meta["theme"]) // themeVars has checked the name
	font := ooxml.Esc(fontName(cmp.Or(meta["font-family"], own["font"])))
	muted := color(vars["--muted"], "")
	var b strings.Builder
	style := func(id, name, para, text string) {
		b.WriteString(`<w:style w:type="paragraph" w:styleId="` + id + `"><w:name w:val="` + name + `"/><w:basedOn w:val="Normal"/><w:qFormat/><w:pPr>` + para + `</w:pPr><w:rPr>` + text + `</w:rPr></w:style>`)
	}
	b.WriteString(`<w:styles ` + wordNS + `><w:docDefaults><w:rPrDefault><w:rPr><w:rFonts w:ascii="` + font + `" w:hAnsi="` + font + `" w:eastAsia="` + font + `" w:cs="` + font + `"/>` +
		`<w:color w:val="` + bodyColor + `"/><w:sz w:val="22"/><w:szCs w:val="22"/><w:lang w:val="` + ooxml.Esc(cmp.Or(meta["seo.lang"], meta["website.lang"], "en")) + `"/></w:rPr></w:rPrDefault>` +
		`<w:pPrDefault><w:pPr><w:spacing w:after="140" w:line="276" w:lineRule="auto"/></w:pPr></w:pPrDefault></w:docDefaults>` +
		`<w:style w:type="paragraph" w:default="1" w:styleId="Normal"><w:name w:val="Normal"/><w:qFormat/></w:style>`)
	for i, size := range []int{52, 36, 28, 24, 22, 22} {
		n := i + 1
		style(fmt.Sprintf("Heading%d", n), fmt.Sprintf("heading %d", n), fmt.Sprintf(`<w:keepNext/><w:keepLines/><w:spacing w:before="%d" w:after="100" w:line="252" w:lineRule="auto"/><w:outlineLvl w:val="%d"/>`, max(320-i*40, 160), i),
			fmt.Sprintf(`<w:b/><w:bCs/><w:sz w:val="%[1]d"/><w:szCs w:val="%[1]d"/>`, size))
	}
	style("Quote", "Quote", `<w:pBdr><w:left w:val="single" w:sz="18" w:space="10" w:color="`+color(vars["--border"], "")+`"/></w:pBdr>`, `<w:color w:val="`+muted+`"/>`)
	style("Code", "Code", `<w:spacing w:before="60" w:after="180" w:line="252" w:lineRule="auto"/>`, `<w:sz w:val="18"/><w:szCs w:val="18"/>`)
	style("Caption", "caption", `<w:spacing w:before="40"/>`, `<w:color w:val="`+muted+`"/><w:sz w:val="19"/><w:szCs w:val="19"/>`)
	style("Figure", "Figure", `<w:spacing w:before="160" w:after="240"/>`, ``)
	style("Contents", "Contents", `<w:spacing w:after="40"/>`, ``)
	style("TableText", "Table Text", `<w:spacing w:before="0" w:after="40" w:line="252" w:lineRule="auto"/>`, `<w:sz w:val="20"/><w:szCs w:val="20"/>`)
	style("Margin", "Header and Footer", `<w:spacing w:after="0"/>`, `<w:color w:val="`+muted+`"/><w:sz w:val="18"/><w:szCs w:val="18"/>`)
	return b.String() + `</w:styles>`
}

// numberingXML defines the bullets, as list 1, and a list for each start number.
func numberingXML(starts []int) string {
	var b strings.Builder
	b.WriteString(`<w:numbering ` + wordNS + `>`)
	for id, format := range []string{"bullet", "decimal"} {
		fmt.Fprintf(&b, `<w:abstractNum w:abstractNumId="%d"><w:multiLevelType w:val="hybridMultilevel"/>`, id)
		for l := range 9 {
			text := fmt.Sprintf("%%%d.", l+1)
			if format == "bullet" {
				text = []string{"•", "◦", "▪"}[l%3]
			}
			fmt.Fprintf(&b, `<w:lvl w:ilvl="%d"><w:start w:val="1"/><w:numFmt w:val="%s"/><w:lvlText w:val="%s"/><w:lvlJc w:val="left"/><w:pPr><w:ind w:left="%d" w:hanging="%d"/></w:pPr></w:lvl>`, l, format, text, (l+1)*indent, indent)
		}
		b.WriteString(`</w:abstractNum>`)
	}
	b.WriteString(`<w:num w:numId="1"><w:abstractNumId w:val="0"/></w:num>`)
	for i, start := range starts {
		fmt.Fprintf(&b, `<w:num w:numId="%d"><w:abstractNumId w:val="1"/>`, i+2)
		for l := range 9 { // the list can be inside another one
			fmt.Fprintf(&b, `<w:lvlOverride w:ilvl="%d"><w:startOverride w:val="%d"/></w:lvlOverride>`, l, start)
		}
		b.WriteString(`</w:num>`)
	}
	return b.String() + `</w:numbering>`
}
