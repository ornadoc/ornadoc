// Package pptx exports an Ornadoc slide deck (layout: slides) as an editable
// PowerPoint file, which Google Slides and Keynote open too. Headings,
// paragraphs, lists, tables and local pictures become real PowerPoint text,
// tables and pictures. Charts and mermaid diagrams become pictures with
// BuildWith; Build keeps a chart's data table and a diagram's source. The
// look of cards is not kept (their text is); BuildPictures keeps the exact look
// of every slide, as a picture.
package pptx

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"math"
	"path"
	"regexp"
	"strings"

	_ "github.com/ornadoc/ornadoc" // registers the blocks, so decks split like the HTML version
	"github.com/ornadoc/ornadoc/core"
)

const (
	emuPerInch = 914400
	slideW     = 12192000 // 13.333 in: 16:9
	slideH     = 6858000  // 7.5 in
	marginX    = 548640   // 0.6 in
	bodySize   = 20.0     // points
	maxSlides  = 500
	drawnPx    = slideW / 1280 / 2 // a pixel of a drawn block: slides are 1280 CSS pixels wide
)

// Draw turns a one-block deck into a PNG at two pixels per CSS pixel. block
// is "chart" or "mermaid". On an error the block is exported as text.
type Draw func(block string, deck []byte) ([]byte, error)

// Build converts an Ornadoc deck to a .pptx file, without pictures of charts and diagrams.
func Build(src []byte, o core.Options) ([]byte, error) { return BuildWith(src, o, nil) }

// BuildWith is Build with charts and mermaid diagrams drawn by draw.
func BuildWith(src []byte, o core.Options, draw Draw) ([]byte, error) {
	d, err := readDeck(src, o, draw)
	if err != nil {
		return nil, err
	}
	return write(d)
}

// deck is what goes in the file.
type deck struct {
	title  string
	slides []*slide
	colors palette
	bg     *picture // behind every slide, or nil
	w, h   int      // slide size in EMU
}

func readDeck(src []byte, o core.Options, draw Draw) (*deck, error) {
	meta, body, line, err := core.Prepare(src, o)
	if err != nil {
		return nil, err
	}
	if meta["layout"] != "slides" {
		return nil, errors.New("PowerPoint export needs a slide deck: add `layout: slides` to the front matter")
	}
	colors, err := deckColors(meta)
	if err != nil {
		return nil, err
	}
	// The front matter as written, so that a block is drawn with the deck's theme.
	front := strings.Join(strings.Split(strings.ReplaceAll(string(src), "\r\n", "\n"), "\n")[:line-1], "\n")
	parts := core.SlideParts(body, line)
	if len(parts) > maxSlides {
		return nil, fmt.Errorf("more than %d slides", maxSlides)
	}
	var slides []*slide
	for _, p := range parts {
		s, err := buildSlide(p.Src, o, meta, front, draw)
		if err != nil {
			return nil, fmt.Errorf("slide at line %d: %w", p.Line, err)
		}
		slides = append(slides, s)
	}
	var bg *picture
	if img := meta["background-image"]; img != "" {
		bg = (&builder{o: o}).localPicture(strings.Trim(strings.TrimSuffix(strings.TrimPrefix(img, "url("), ")"), `"' `))
	}
	return &deck{meta["title"], slides, colors, bg, slideW, slideH}, nil
}

var hexRe = regexp.MustCompile(`^#([0-9a-fA-F]{3}|[0-9a-fA-F]{6})$`)

// hexColor turns #abc / #aabbcc into AABBCC; anything else (gradients, rgb()) gives def.
func hexColor(v, def string) string {
	v = strings.TrimSpace(v)
	if !hexRe.MatchString(v) {
		return def
	}
	v = strings.ToUpper(v[1:])
	if len(v) == 3 {
		v = string([]byte{v[0], v[0], v[1], v[1], v[2], v[2]})
	}
	return v
}

type palette struct{ bg, text, accent, muted, onAccent, border string }

func deckColors(meta map[string]string) (palette, error) {
	vars, err := core.ThemeColors(meta["theme"])
	if err != nil {
		return palette{}, err
	}
	pick := func(def string, vals ...string) string {
		for _, v := range vals {
			if c := hexColor(v, ""); c != "" {
				return c
			}
		}
		return def
	}
	return palette{
		bg:       pick("FFFFFF", meta["background-color"], meta["background"], vars["page-bg"]),
		text:     pick("1F2933", meta["color"], vars["text"]),
		accent:   pick("4F46E5", meta["accent"], vars["accent"]),
		muted:    pick("556274", vars["muted"]),
		onAccent: pick("FFFFFF", vars["on-accent"]),
		border:   pick("E2E8F0", vars["border"]),
	}, nil
}

// zipWriter adds parts; the first error sticks.
type zipWriter struct {
	z   *zip.Writer
	err error
}

func (w *zipWriter) add(name string, data []byte) {
	if w.err != nil {
		return
	}
	f, err := w.z.Create(name)
	if err == nil {
		_, err = f.Write(data)
	}
	w.err = err
}

func (w *zipWriter) xml(name, s string) {
	w.add(name, []byte(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`+"\n"+s))
}

func write(d *deck) ([]byte, error) {
	title, slides, c, bg := d.title, d.slides, d.colors, d.bg
	var buf bytes.Buffer
	w := &zipWriter{z: zip.NewWriter(&buf)}
	var types, presRels, sldIDs strings.Builder
	exts := map[string]bool{}
	for i, s := range slides {
		n := i + 1
		var shapes string
		var rels []*picture
		if s.shot != nil {
			shapes, rels = shotXML(s, d.w, d.h), []*picture{s.shot}
		} else {
			shapes, rels = slideXML(s, c)
		}
		xmlBody := `<p:sld ` + ns + `><p:cSld><p:spTree>` + groupProps + shapes + `</p:spTree></p:cSld><p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr></p:sld>`
		w.xml(fmt.Sprintf("ppt/slides/slide%d.xml", n), xmlBody)
		var r strings.Builder
		r.WriteString(`<Relationship Id="rId1" Type="` + relNS + `/slideLayout" Target="../slideLayouts/slideLayout1.xml"/>`)
		for j, l := range s.links {
			fmt.Fprintf(&r, `<Relationship Id="rIdL%d" Type="%s/hyperlink" Target="%s" TargetMode="External"/>`, j+1, relNS, esc(l))
		}
		for j, p := range rels {
			name := fmt.Sprintf("s%dimage%d.%s", n, j+1, p.ext)
			w.add("ppt/media/"+name, p.data)
			exts[p.ext] = true
			fmt.Fprintf(&r, `<Relationship Id="rIdP%d" Type="%s/image" Target="../media/%s"/>`, j+1, relNS, name)
		}
		w.xml(fmt.Sprintf("ppt/slides/_rels/slide%d.xml.rels", n), relsXML(r.String()))
		fmt.Fprintf(&types, `<Override PartName="/ppt/slides/slide%d.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.slide+xml"/>`, n)
		fmt.Fprintf(&presRels, `<Relationship Id="rIdS%d" Type="%s/slide" Target="slides/slide%d.xml"/>`, n, relNS, n)
		fmt.Fprintf(&sldIDs, `<p:sldId id="%d" r:id="rIdS%d"/>`, 255+n, n)
	}
	masterRels := `<Relationship Id="rId1" Type="` + relNS + `/slideLayout" Target="../slideLayouts/slideLayout1.xml"/><Relationship Id="rId2" Type="` + relNS + `/theme" Target="../theme/theme1.xml"/>`
	masterBg := `<p:bgRef idx="1001"><a:schemeClr val="bg1"/></p:bgRef>`
	if bg != nil {
		w.add("ppt/media/background."+bg.ext, bg.data)
		exts[bg.ext] = true
		masterRels += `<Relationship Id="rId3" Type="` + relNS + `/image" Target="../media/background.` + bg.ext + `"/>`
		masterBg = `<p:bgPr><a:blipFill><a:blip r:embed="rId3"/><a:stretch><a:fillRect/></a:stretch></a:blipFill><a:effectLst/></p:bgPr>`
	}
	var defaults strings.Builder
	for _, e := range []string{"png", "jpeg", "gif"} {
		if exts[e] {
			fmt.Fprintf(&defaults, `<Default Extension="%s" ContentType="image/%s"/>`, e, e)
		}
	}
	w.xml("[Content_Types].xml", `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">`+
		`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/>`+defaults.String()+
		`<Override PartName="/ppt/presentation.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.presentation.main+xml"/>`+
		`<Override PartName="/ppt/slideMasters/slideMaster1.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.slideMaster+xml"/>`+
		`<Override PartName="/ppt/slideLayouts/slideLayout1.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.slideLayout+xml"/>`+
		`<Override PartName="/ppt/theme/theme1.xml" ContentType="application/vnd.openxmlformats-officedocument.theme+xml"/>`+
		`<Override PartName="/ppt/presProps.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.presProps+xml"/>`+
		`<Override PartName="/ppt/viewProps.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.viewProps+xml"/>`+
		`<Override PartName="/ppt/tableStyles.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.tableStyles+xml"/>`+
		`<Override PartName="/docProps/core.xml" ContentType="application/vnd.openxmlformats-package.core-properties+xml"/>`+
		`<Override PartName="/docProps/app.xml" ContentType="application/vnd.openxmlformats-officedocument.extended-properties+xml"/>`+
		types.String()+`</Types>`)
	w.xml("_rels/.rels", relsXML(`<Relationship Id="rId1" Type="`+relNS+`/officeDocument" Target="ppt/presentation.xml"/>`+
		`<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/package/2006/relationships/metadata/core-properties" Target="docProps/core.xml"/>`+
		`<Relationship Id="rId3" Type="`+relNS+`/extended-properties" Target="docProps/app.xml"/>`))
	w.xml("docProps/core.xml", `<cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>`+esc(title)+`</dc:title></cp:coreProperties>`)
	w.xml("docProps/app.xml", `<Properties xmlns="http://schemas.openxmlformats.org/officeDocument/2006/extended-properties"><Application>Ornadoc</Application></Properties>`)
	w.xml("ppt/presentation.xml", `<p:presentation `+ns+` saveSubsetFonts="1"><p:sldMasterIdLst><p:sldMasterId id="2147483648" r:id="rIdM"/></p:sldMasterIdLst>`+
		`<p:sldIdLst>`+sldIDs.String()+`</p:sldIdLst>`+fmt.Sprintf(`<p:sldSz cx="%d" cy="%d"/>`, d.w, d.h)+`<p:notesSz cx="6858000" cy="9144000"/></p:presentation>`)
	w.xml("ppt/_rels/presentation.xml.rels", relsXML(`<Relationship Id="rIdM" Type="`+relNS+`/slideMaster" Target="slideMasters/slideMaster1.xml"/>`+
		`<Relationship Id="rIdT" Type="`+relNS+`/theme" Target="theme/theme1.xml"/>`+
		`<Relationship Id="rIdP" Type="`+relNS+`/presProps" Target="presProps.xml"/>`+
		`<Relationship Id="rIdV" Type="`+relNS+`/viewProps" Target="viewProps.xml"/>`+
		`<Relationship Id="rIdY" Type="`+relNS+`/tableStyles" Target="tableStyles.xml"/>`+presRels.String()))
	w.xml("ppt/presProps.xml", `<p:presentationPr `+ns+`/>`)
	w.xml("ppt/viewProps.xml", `<p:viewPr `+ns+`><p:gridSpacing cx="76200" cy="76200"/></p:viewPr>`)
	w.xml("ppt/tableStyles.xml", `<a:tblStyleLst xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" def="{5C22544A-7EE6-4342-B048-85BDC9FD1C3A}"/>`)
	w.xml("ppt/slideMasters/slideMaster1.xml", `<p:sldMaster `+ns+`><p:cSld><p:bg>`+masterBg+`</p:bg><p:spTree>`+groupProps+titleShape(2, nil, false, c)+`</p:spTree></p:cSld>`+
		`<p:clrMap bg1="lt1" tx1="dk1" bg2="lt2" tx2="dk2" accent1="accent1" accent2="accent2" accent3="accent3" accent4="accent4" accent5="accent5" accent6="accent6" hlink="hlink" folHlink="folHlink"/>`+
		`<p:sldLayoutIdLst><p:sldLayoutId id="2147483649" r:id="rId1"/></p:sldLayoutIdLst>`+
		`<p:txStyles><p:titleStyle><a:lvl1pPr><a:defRPr sz="3600" b="1"><a:solidFill><a:schemeClr val="tx1"/></a:solidFill><a:latin typeface="+mj-lt"/></a:defRPr></a:lvl1pPr></p:titleStyle>`+
		`<p:bodyStyle><a:lvl1pPr><a:defRPr sz="2000"><a:solidFill><a:schemeClr val="tx1"/></a:solidFill><a:latin typeface="+mn-lt"/></a:defRPr></a:lvl1pPr></p:bodyStyle>`+
		`<p:otherStyle><a:lvl1pPr><a:defRPr sz="1800"><a:solidFill><a:schemeClr val="tx1"/></a:solidFill><a:latin typeface="+mn-lt"/></a:defRPr></a:lvl1pPr></p:otherStyle></p:txStyles></p:sldMaster>`)
	w.xml("ppt/slideMasters/_rels/slideMaster1.xml.rels", relsXML(masterRels))
	w.xml("ppt/slideLayouts/slideLayout1.xml", `<p:sldLayout `+ns+` type="titleOnly" preserve="1"><p:cSld name="Title Only"><p:spTree>`+groupProps+
		`<p:sp><p:nvSpPr><p:cNvPr id="2" name="Title 1"/><p:cNvSpPr><a:spLocks noGrp="1"/></p:cNvSpPr><p:nvPr><p:ph type="title"/></p:nvPr></p:nvSpPr><p:spPr/><p:txBody><a:bodyPr/><a:lstStyle/><a:p><a:endParaRPr lang="en-US"/></a:p></p:txBody></p:sp>`+
		`</p:spTree></p:cSld><p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr></p:sldLayout>`)
	w.xml("ppt/slideLayouts/_rels/slideLayout1.xml.rels", relsXML(`<Relationship Id="rId1" Type="`+relNS+`/slideMaster" Target="../slideMasters/slideMaster1.xml"/>`))
	w.xml("ppt/theme/theme1.xml", themeXML(c))
	if w.err != nil {
		return nil, w.err
	}
	if err := w.z.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

const (
	relNS      = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
	ns         = `xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"`
	groupProps = `<p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="0" cy="0"/><a:chOff x="0" y="0"/><a:chExt cx="0" cy="0"/></a:xfrm></p:grpSpPr>`
)

func relsXML(s string) string {
	return `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` + s + `</Relationships>`
}

// esc escapes text for XML; characters XML cannot hold become U+FFFD.
func esc(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

// layout sizes, in EMU.
type box struct{ x, y, w, h int }

// slideXML lays out a slide top to bottom and returns its shapes and pictures.
func slideXML(s *slide, c palette) (string, []*picture) {
	var shapes strings.Builder
	id := 2
	top := 457200
	if s.title != nil {
		if s.big {
			shapes.WriteString(titleShape(id, s.title, true, c))
			top = int(slideH * 0.55)
		} else {
			shapes.WriteString(titleShape(id, s.title, false, c))
			top = 1371600
		}
		id++
	}
	bottom := slideH - 365760
	width := slideW - 2*marginX
	// Text and tables shrink together (to 45% at most) until they fit; pictures share what is left.
	pics := 0
	fixedAt := func(scale float64) int {
		h := 0
		for _, it := range s.items {
			switch {
			case it.pic != nil:
			case it.tbl != nil:
				h += int(float64(len(it.tbl)*rowH) * scale)
			default:
				h += textHeight(it.paras, width, bodySize*scale)
			}
			h += int(gap * scale)
		}
		return h
	}
	for _, it := range s.items {
		if it.pic != nil {
			pics++
		}
	}
	avail := bottom - top
	scale := 1.0
	for scale > 0.45 && fixedAt(scale)+pics*emuPerInch > avail {
		scale -= 0.05
	}
	picH := 0
	if pics > 0 {
		picH = max(emuPerInch/2, (avail-fixedAt(scale))/pics)
	}
	var pictures []*picture
	y := top
	for _, it := range s.items {
		switch {
		case it.pic != nil:
			p := it.pic
			h := picH
			w := int(float64(h) * float64(p.w) / float64(p.h))
			if w > width {
				w, h = width, int(float64(width)*float64(p.h)/float64(p.w))
			}
			if p.drawn && w > p.w*drawnPx { // no larger than in the deck
				w, h = p.w*drawnPx, p.h*drawnPx
			}
			pictures = append(pictures, p)
			fmt.Fprintf(&shapes, `<p:pic><p:nvPicPr><p:cNvPr id="%d" name="Picture %d" descr="%s"/><p:cNvPicPr><a:picLocks noChangeAspect="1"/></p:cNvPicPr><p:nvPr/></p:nvPicPr>`+
				`<p:blipFill><a:blip r:embed="rIdP%d"/><a:stretch><a:fillRect/></a:stretch></p:blipFill><p:spPr>%s<a:prstGeom prst="rect"><a:avLst/></a:prstGeom></p:spPr></p:pic>`,
				id, id, esc(p.alt), len(pictures), xfrm(box{(slideW - w) / 2, y, w, h}))
			y += h
		case it.tbl != nil:
			h := int(float64(len(it.tbl)*rowH) * scale)
			shapes.WriteString(tableXML(id, it.tbl, box{marginX, y, width, h}, scale, c))
			y += h
		default:
			h := textHeight(it.paras, width, bodySize*scale)
			ps := it.paras
			if s.big { // a title slide: text centered under the title
				ps = append([]para(nil), ps...)
				for i := range ps {
					ps[i].center = true
				}
			}
			shapes.WriteString(textShape(id, ps, box{marginX, y, width, h}, bodySize*scale, s.links, c))
			y += h
		}
		y += int(gap * scale)
		id++
	}
	return shapes.String(), pictures
}

const (
	rowH = 400000 // a table row
	gap  = 120000 // between items
)

// textHeight estimates the height of paragraphs at size points in a box width wide.
// shortcut: a rough average character width; PowerPoint's own autofit fixes small misses when the text is edited.
func textHeight(ps []para, width int, size float64) int {
	lineH := size * 1.25 / 72 * emuPerInch
	perLine := float64(width) / (size * 0.52 / 72 * emuPerInch)
	h := 0.0
	for _, p := range ps {
		n := len([]rune(plain(p.runs))) + 4*p.level
		lines := math.Max(1, math.Ceil(float64(n)/perLine))
		h += lines*lineH + size*0.35/72*emuPerInch
	}
	return int(h)
}

func xfrm(b box) string {
	return fmt.Sprintf(`<a:xfrm><a:off x="%d" y="%d"/><a:ext cx="%d" cy="%d"/></a:xfrm>`, b.x, b.y, b.w, b.h)
}

func titleShape(id int, runs []run, big bool, c palette) string {
	b, size, algn, anchor := box{marginX, 365760, slideW - 2*marginX, 914400}, 3600, "l", "b"
	if big {
		b, size, algn = box{marginX, int(slideH * 0.22), slideW - 2*marginX, int(slideH * 0.3)}, 5400, "ctr"
	}
	body := `<a:p><a:endParaRPr lang="en-US"/></a:p>`
	if runs != nil {
		body = `<a:p><a:pPr algn="` + algn + `"/>` + runsXML(runs, float64(size)/100, nil, c) + `</a:p>`
	}
	return fmt.Sprintf(`<p:sp><p:nvSpPr><p:cNvPr id="%d" name="Title %d"/><p:cNvSpPr><a:spLocks noGrp="1"/></p:cNvSpPr><p:nvPr><p:ph type="title"/></p:nvPr></p:nvSpPr>`+
		`<p:spPr>%s<a:prstGeom prst="rect"><a:avLst/></a:prstGeom></p:spPr><p:txBody><a:bodyPr wrap="square" lIns="0" rIns="0" anchor="%s"><a:normAutofit/></a:bodyPr><a:lstStyle/>%s</p:txBody></p:sp>`,
		id, id, xfrm(b), anchor, body)
}

func textShape(id int, ps []para, b box, size float64, links []string, c palette) string {
	var body strings.Builder
	for _, p := range ps {
		body.WriteString(`<a:p><a:pPr`)
		if p.level > 0 {
			indent := 0
			if p.bullet || p.number {
				indent = -285750
			}
			fmt.Fprintf(&body, ` marL="%d" indent="%d" lvl="%d"`, 285750+(p.level-1)*457200, indent, min(p.level-1, 8))
		}
		if p.center {
			body.WriteString(` algn="ctr"`)
		}
		fmt.Fprintf(&body, `><a:spcBef><a:spcPts val="%d"/></a:spcBef>`, int(size*30))
		switch {
		case p.number:
			start := ""
			if p.start > 1 {
				start = fmt.Sprintf(` startAt="%d"`, min(p.start, 32767)) // the format's limit
			}
			body.WriteString(`<a:buFont typeface="+mj-lt"/><a:buAutoNum type="arabicPeriod"` + start + `/>`)
		case p.bullet:
			body.WriteString(`<a:buFont typeface="Arial"/><a:buChar char="•"/>`)
		default:
			body.WriteString(`<a:buNone/>`)
		}
		body.WriteString(`</a:pPr>`)
		sz := size
		if p.mono {
			sz = size * 0.8
		}
		body.WriteString(runsXML(p.runs, sz, links, c))
		fmt.Fprintf(&body, `<a:endParaRPr lang="en-US" sz="%d"/></a:p>`, int(sz*100))
	}
	return fmt.Sprintf(`<p:sp><p:nvSpPr><p:cNvPr id="%d" name="Text %d"/><p:cNvSpPr txBox="1"/><p:nvPr/></p:nvSpPr><p:spPr>%s<a:prstGeom prst="rect"><a:avLst/></a:prstGeom><a:noFill/></p:spPr>`+
		`<p:txBody><a:bodyPr wrap="square" lIns="0" tIns="0" rIns="0" bIns="0"><a:spAutoFit/></a:bodyPr><a:lstStyle/>%s</p:txBody></p:sp>`, id, id, xfrm(b), body.String())
}

func runsXML(rs []run, size float64, links []string, c palette) string {
	var b strings.Builder
	for _, r := range rs {
		if r.text == "" {
			continue
		}
		linked := r.link > 0 && r.link <= len(links)
		fmt.Fprintf(&b, `<a:r><a:rPr lang="en-US" sz="%d"`, int(size*100))
		if r.bold {
			b.WriteString(` b="1"`)
		}
		if r.italic {
			b.WriteString(` i="1"`)
		}
		if linked {
			b.WriteString(` u="sng"`)
		}
		b.WriteString(` dirty="0">`)
		if linked {
			b.WriteString(`<a:solidFill><a:srgbClr val="` + c.accent + `"/></a:solidFill>`)
		} else {
			b.WriteString(`<a:solidFill><a:schemeClr val="tx1"/></a:solidFill>`)
		}
		if r.mono {
			b.WriteString(`<a:latin typeface="Consolas"/><a:cs typeface="Consolas"/>`)
		} else {
			b.WriteString(`<a:latin typeface="+mn-lt"/>`)
		}
		if linked {
			fmt.Fprintf(&b, `<a:hlinkClick r:id="rIdL%d"/>`, r.link)
		}
		b.WriteString(`</a:rPr><a:t>` + esc(r.text) + `</a:t></a:r>`)
	}
	return b.String()
}

func tableXML(id int, rows [][]string, b box, scale float64, c palette) string {
	cols := 0
	for _, r := range rows {
		cols = max(cols, len(r))
	}
	if cols == 0 {
		return ""
	}
	var t strings.Builder
	fmt.Fprintf(&t, `<p:graphicFrame><p:nvGraphicFramePr><p:cNvPr id="%d" name="Table %d"/><p:cNvGraphicFramePr><a:graphicFrameLocks noGrp="1"/></p:cNvGraphicFramePr><p:nvPr/></p:nvGraphicFramePr>`, id, id)
	fmt.Fprintf(&t, `<p:xfrm><a:off x="%d" y="%d"/><a:ext cx="%d" cy="%d"/></p:xfrm>`, b.x, b.y, b.w, b.h)
	t.WriteString(`<a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/table"><a:tbl><a:tblPr firstRow="1"/><a:tblGrid>`)
	for range cols {
		fmt.Fprintf(&t, `<a:gridCol w="%d"/>`, b.w/cols)
	}
	t.WriteString(`</a:tblGrid>`)
	size := int(1600 * scale)
	// Colors from the deck's theme: a header row in the accent color, then plain rows with a line under each.
	line := `<a:lnB w="12700"><a:solidFill><a:srgbClr val="` + c.border + `"/></a:solidFill></a:lnB>`
	for ri, r := range rows {
		fg, fill, bold := c.text, `<a:noFill/>`, 0
		if ri == 0 {
			fg, fill, bold = c.onAccent, `<a:solidFill><a:srgbClr val="`+c.accent+`"/></a:solidFill>`, 1
		}
		fmt.Fprintf(&t, `<a:tr h="%d">`, b.h/len(rows))
		for i := range cols {
			cell := ""
			if i < len(r) {
				cell = r[i]
			}
			fmt.Fprintf(&t, `<a:tc><a:txBody><a:bodyPr/><a:lstStyle/><a:p><a:r><a:rPr lang="en-US" sz="%d" b="%d" dirty="0"><a:solidFill><a:srgbClr val="%s"/></a:solidFill><a:latin typeface="+mn-lt"/></a:rPr><a:t>%s</a:t></a:r></a:p></a:txBody><a:tcPr>%s%s</a:tcPr></a:tc>`, size, bold, fg, esc(cell), line, fill)
		}
		t.WriteString(`</a:tr>`)
	}
	t.WriteString(`</a:tbl></a:graphicData></a:graphic></p:graphicFrame>`)
	return t.String()
}

// localPicture reads a png/jpeg/gif from the document's folder, or returns nil.
func (b *builder) localPicture(dest string) *picture {
	ext := strings.ToLower(strings.TrimPrefix(path.Ext(dest), "."))
	if ext == "jpg" {
		ext = "jpeg"
	}
	if ext != "png" && ext != "jpeg" && ext != "gif" {
		return nil
	}
	data, err := core.ReadDocFile(b.o, dest)
	if err != nil {
		return nil
	}
	return decodePicture(data, ext)
}

func themeXML(c palette) string {
	clr := func(name, hex string) string {
		return `<a:` + name + `><a:srgbClr val="` + hex + `"/></a:` + name + `>`
	}
	solid := `<a:solidFill><a:schemeClr val="phClr"/></a:solidFill>`
	line := `<a:ln w="9525"><a:solidFill><a:schemeClr val="phClr"/></a:solidFill></a:ln>`
	return `<a:theme xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" name="Ornadoc"><a:themeElements><a:clrScheme name="Ornadoc">` +
		clr("dk1", c.text) + clr("lt1", c.bg) + clr("dk2", c.muted) + clr("lt2", "E2E8F0") +
		clr("accent1", c.accent) + clr("accent2", "F59E0B") + clr("accent3", "10B981") + clr("accent4", "EF4444") + clr("accent5", "06B6D4") + clr("accent6", "8B5CF6") +
		clr("hlink", c.accent) + clr("folHlink", c.accent) + `</a:clrScheme>` +
		`<a:fontScheme name="Ornadoc"><a:majorFont><a:latin typeface="Calibri"/><a:ea typeface=""/><a:cs typeface=""/></a:majorFont><a:minorFont><a:latin typeface="Calibri"/><a:ea typeface=""/><a:cs typeface=""/></a:minorFont></a:fontScheme>` +
		`<a:fmtScheme name="Ornadoc"><a:fillStyleLst>` + solid + solid + solid + `</a:fillStyleLst><a:lnStyleLst>` + line + line + line + `</a:lnStyleLst>` +
		`<a:effectStyleLst><a:effectStyle><a:effectLst/></a:effectStyle><a:effectStyle><a:effectLst/></a:effectStyle><a:effectStyle><a:effectLst/></a:effectStyle></a:effectStyleLst>` +
		`<a:bgFillStyleLst>` + solid + solid + solid + `</a:bgFillStyleLst></a:fmtScheme></a:themeElements><a:objectDefaults/><a:extraClrSchemeLst/></a:theme>`
}
