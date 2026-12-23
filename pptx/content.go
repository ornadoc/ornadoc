package pptx

import (
	"bytes"
	"encoding/csv"
	"image"
	_ "image/gif" // image sizes for pictures
	_ "image/jpeg"
	_ "image/png"
	"regexp"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	extast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"

	"github.com/ornadoc/ornadoc/core"
)

// A slide is a title plus a column of items: text, tables and pictures.
type slide struct {
	title      []run
	big        bool // # heading: a title slide, centered
	items      []item
	links      []string // hyperlink targets, by rel order
	hasContent bool
}

type item struct {
	paras []para     // text, or
	tbl   [][]string // a table, or
	pic   *picture
}

type para struct {
	runs   []run
	level  int  // list nesting, 0 = plain paragraph
	bullet bool // "•", else numbered when ordered
	number bool
	center bool
	mono   bool
	bold   bool
	italic bool
}

type run struct {
	text               string
	bold, italic, mono bool
	link               int // 1-based index into slide.links, 0 = none
}

type picture struct {
	data []byte
	ext  string // png, jpeg, gif
	w, h int    // pixels
	alt  string
}

var (
	md = goldmark.New(goldmark.WithExtensions(extension.GFM))

	openRe   = regexp.MustCompile(`^\s*:{3,}\s*([A-Za-z][\w-]*)(.*)$`)
	closeRe  = regexp.MustCompile(`^\s*:{3,}\s*$`)
	fenceRe  = regexp.MustCompile("^\\s*(`{3,}|~{3,})\\s*([\\w-]*)[^`]*$")
	titleRe  = regexp.MustCompile(`\btitle:(?:"([^"]*)"|(\S+))`)
	srcRe    = regexp.MustCompile(`\bsrc:(?:"([^"]*)"|(\S+))`)
	inlineRe = regexp.MustCompile(`:([a-z]+)\[([^\]\n]*)\](\{[^}\n]*\})?`)
	varRe    = regexp.MustCompile(`\{\{\s*([A-Za-z][\w-]*)\s*\}\}`)
)

// builder turns one slide's Ornadoc source into a slide.
type builder struct {
	s    *slide
	o    core.Options
	meta map[string]string
}

func buildSlide(src string, o core.Options, meta map[string]string) (*slide, error) {
	b := &builder{s: &slide{}, o: o, meta: meta}
	if err := b.source(src, false); err != nil {
		return nil, err
	}
	return b.s, nil
}

// source walks Ornadoc source: Markdown runs, ::: blocks and registered fences.
func (b *builder) source(src string, center bool) error {
	lines := strings.Split(src, "\n")
	var mdBuf []string
	flush := func() {
		if len(mdBuf) > 0 {
			b.markdown(strings.Join(mdBuf, "\n"), center)
			mdBuf = nil
		}
	}
	for i := 0; i < len(lines); i++ {
		l := lines[i]
		if f := fenceRe.FindStringSubmatch(l); f != nil {
			end := closingFence(lines, i, f[1])
			lang := strings.ToLower(f[2])
			body := strings.Join(lines[i+1:end], "\n")
			switch lang {
			case "csv":
				flush()
				b.csvTable(body, l)
			case "excel", "openapi":
				flush()
				b.add(item{paras: []para{{runs: []run{{text: "[" + lang + ": see the HTML or PDF version]", italic: true}}}}})
			case "mermaid", "math", "chart":
				flush()
				b.code(body)
			default:
				mdBuf = append(mdBuf, lines[i:min(end+1, len(lines))]...)
			}
			i = end
			continue
		}
		m := openRe.FindStringSubmatch(l)
		if m == nil {
			if !closeRe.MatchString(l) {
				mdBuf = append(mdBuf, l)
			}
			continue
		}
		flush()
		name := m[1]
		if core.IsVoid(name) {
			// shortcut: includes are not followed in PowerPoint export; inline the file if users need it
			if name == "figure" {
				b.figure(m[2])
			}
			continue
		}
		end := closingBlock(lines, i+1)
		body := strings.Join(lines[i+1:end], "\n")
		i = end
		if t := titleRe.FindStringSubmatch(m[2]); t != nil {
			b.add(item{paras: []para{{runs: []run{{text: b.inline(t[1] + t[2]), bold: true}}, center: center}}})
		}
		switch name {
		case "chart":
			b.chart(body, m[2])
		case "center", "cover":
			if err := b.source(body, true); err != nil {
				return err
			}
		default:
			if err := b.source(body, center); err != nil {
				return err
			}
		}
	}
	flush()
	return nil
}

func closingFence(lines []string, i int, marker string) int {
	for j := i + 1; j < len(lines); j++ {
		if t := strings.TrimSpace(lines[j]); strings.HasPrefix(t, marker[:3]) && strings.Trim(t, marker[:1]) == "" && len(t) >= len(marker) {
			return j
		}
	}
	return len(lines) // never closed: it runs to the end of the slide
}

func closingBlock(lines []string, start int) int {
	depth, inFence := 1, ""
	for j := start; j < len(lines); j++ {
		if f := fenceRe.FindStringSubmatch(lines[j]); f != nil {
			if inFence == "" {
				inFence = f[1]
			} else if strings.HasPrefix(f[1], inFence[:1]) && len(f[1]) >= len(inFence) {
				inFence = ""
			}
			continue
		}
		if inFence != "" {
			continue
		}
		if m := openRe.FindStringSubmatch(lines[j]); m != nil && !core.IsVoid(m[1]) {
			depth++
		} else if closeRe.MatchString(lines[j]) {
			if depth--; depth == 0 {
				return j
			}
		}
	}
	return len(lines)
}

// inline turns Ornadoc's inline syntax into plain text: :badge[x] -> x, {{name}} -> value.
func (b *builder) inline(s string) string {
	s = inlineRe.ReplaceAllStringFunc(s, func(m string) string {
		p := inlineRe.FindStringSubmatch(m)
		if p[1] == "icon" {
			return ""
		}
		return p[2]
	})
	return varRe.ReplaceAllStringFunc(s, func(m string) string {
		name := varRe.FindStringSubmatch(m)[1]
		if v, ok := core.Var(b.meta, name); ok {
			return v
		}
		return m
	})
}

func (b *builder) add(it item) {
	b.s.items = append(b.s.items, it)
	b.s.hasContent = true
}

func (b *builder) code(body string) {
	var ps []para
	for _, l := range strings.Split(strings.TrimRight(body, "\n"), "\n") {
		ps = append(ps, para{runs: []run{{text: l, mono: true}}, mono: true})
	}
	b.add(item{paras: ps})
}

func (b *builder) csvTable(body, opener string) {
	if s := srcRe.FindStringSubmatch(opener); s != nil {
		data, err := core.ReadDocFile(b.o, s[1]+s[2])
		if err != nil {
			b.add(item{paras: []para{{runs: []run{{text: "[table: " + err.Error() + "]", italic: true}}}}})
			return
		}
		body = string(data)
	}
	r := csv.NewReader(strings.NewReader(strings.TrimPrefix(body, "\ufeff")))
	r.FieldsPerRecord = -1
	rows, err := r.ReadAll()
	if err != nil || len(rows) == 0 {
		b.code(body)
		return
	}
	b.add(item{tbl: limitTable(rows)})
}

// chart data (`labels: a, b` + `Series: 1, 2`, or `Label: value`) becomes a table.
func (b *builder) chart(body, opener string) {
	if s := srcRe.FindStringSubmatch(opener); s != nil {
		b.csvTable("", opener)
		return
	}
	var labels []string
	var rows [][]string
	for _, l := range strings.Split(body, "\n") {
		k, v, ok := strings.Cut(l, ":")
		if !ok || strings.TrimSpace(k) == "" {
			continue
		}
		vals := strings.Split(v, ",")
		for i := range vals {
			vals[i] = strings.TrimSpace(vals[i])
		}
		if strings.EqualFold(strings.TrimSpace(k), "labels") {
			labels = vals
			continue
		}
		rows = append(rows, append([]string{strings.TrimSpace(k)}, vals...))
	}
	if len(rows) == 0 {
		return
	}
	if labels != nil {
		rows = append([][]string{append([]string{""}, labels...)}, rows...)
	}
	b.add(item{tbl: limitTable(rows)})
}

// limitTable keeps a slide table readable: at most 15 rows and 8 columns.
// shortcut: bigger tables are cut, not split over slides; split them if users hit it.
func limitTable(rows [][]string) [][]string {
	if len(rows) > 15 {
		rows = rows[:15]
	}
	out := make([][]string, len(rows))
	for i, r := range rows {
		out[i] = r[:min(len(r), 8)]
	}
	return out
}

// markdown converts a Markdown run into paragraphs, tables and pictures.
func (b *builder) markdown(src string, center bool) {
	source := []byte(b.inlineOutsideCode(src))
	doc := md.Parser().Parse(text.NewReader(source))
	var cur []para
	flush := func() {
		if len(cur) > 0 {
			b.add(item{paras: cur})
			cur = nil
		}
	}
	var walkList func(n ast.Node, level int)
	walkList = func(n ast.Node, level int) {
		list := n.(*ast.List)
		for li := n.FirstChild(); li != nil; li = li.NextSibling() {
			for c := li.FirstChild(); c != nil; c = c.NextSibling() {
				switch c.Kind() {
				case ast.KindList:
					walkList(c, level+1)
				default:
					cur = append(cur, para{runs: b.runs(c, source, run{}), level: level, bullet: !list.IsOrdered(), number: list.IsOrdered(), center: center})
				}
			}
		}
	}
	for n := doc.FirstChild(); n != nil; n = n.NextSibling() {
		switch n.Kind() {
		case ast.KindHeading:
			h := n.(*ast.Heading)
			if b.s.title == nil && !b.s.hasContent && h.Level <= 2 {
				b.s.title = b.runs(n, source, run{})
				b.s.big = h.Level == 1
				continue
			}
			cur = append(cur, para{runs: b.runs(n, source, run{bold: true}), bold: true, center: center})
		case ast.KindParagraph, ast.KindTextBlock:
			if pic := b.onlyImage(n, source); pic != nil {
				flush()
				b.add(item{pic: pic})
				continue
			}
			cur = append(cur, para{runs: b.runs(n, source, run{}), center: center})
		case ast.KindList:
			walkList(n, 1)
		case ast.KindBlockquote:
			for c := n.FirstChild(); c != nil; c = c.NextSibling() {
				cur = append(cur, para{runs: b.runs(c, source, run{italic: true}), italic: true, center: center})
			}
		case ast.KindFencedCodeBlock, ast.KindCodeBlock:
			lines := n.Lines()
			for i := 0; i < lines.Len(); i++ {
				seg := lines.At(i)
				cur = append(cur, para{runs: []run{{text: strings.TrimRight(string(seg.Value(source)), "\n"), mono: true}}, mono: true})
			}
		case extast.KindTable:
			flush()
			var rows [][]string
			for r := n.FirstChild(); r != nil; r = r.NextSibling() {
				var row []string
				for c := r.FirstChild(); c != nil; c = c.NextSibling() {
					row = append(row, plain(b.runs(c, source, run{})))
				}
				rows = append(rows, row)
			}
			b.add(item{tbl: limitTable(rows)})
		}
	}
	flush()
}

func plain(rs []run) string {
	var s strings.Builder
	for _, r := range rs {
		s.WriteString(r.text)
	}
	return s.String()
}

// runs collects the inline text of n with its formatting.
func (b *builder) runs(n ast.Node, source []byte, f run) []run {
	var out []run
	var walk func(n ast.Node, f run)
	walk = func(n ast.Node, f run) {
		for c := n.FirstChild(); c != nil; c = c.NextSibling() {
			switch x := c.(type) {
			case *ast.Text:
				r := f
				r.text = string(x.Segment.Value(source))
				if x.SoftLineBreak() || x.HardLineBreak() {
					r.text += " "
				}
				out = append(out, r)
			case *ast.RawHTML: // shown as text, as the HTML output does
				r := f
				for i := 0; i < x.Segments.Len(); i++ {
					seg := x.Segments.At(i)
					r.text += string(seg.Value(source))
				}
				out = append(out, r)
			case *ast.String:
				r := f
				r.text = string(x.Value)
				out = append(out, r)
			case *ast.CodeSpan:
				r := f
				r.mono = true
				var s strings.Builder
				for t := x.FirstChild(); t != nil; t = t.NextSibling() {
					if tx, ok := t.(*ast.Text); ok {
						s.Write(tx.Segment.Value(source))
					}
				}
				r.text = s.String()
				out = append(out, r)
			case *ast.Emphasis:
				g := f
				if x.Level >= 2 {
					g.bold = true
				} else {
					g.italic = true
				}
				walk(x, g)
			case *ast.Link:
				g := f
				g.link = b.link(string(x.Destination))
				walk(x, g)
			case *ast.AutoLink:
				r := f
				url := string(x.URL(source))
				r.text, r.link = url, b.link(url)
				out = append(out, r)
			case *ast.Image:
				r := f
				r.text = plain(b.runs(x, source, f))
				out = append(out, r)
			default:
				walk(c, f)
			}
		}
	}
	walk(n, f)
	return out
}

// link records a safe link target (http, https, mailto) and returns its number.
func (b *builder) link(dest string) int {
	if !strings.HasPrefix(dest, "https://") && !strings.HasPrefix(dest, "http://") && !strings.HasPrefix(dest, "mailto:") {
		return 0 // links to other pages or #anchors mean nothing in a deck
	}
	if err := core.SafeLink(dest, true); err != nil {
		return 0
	}
	b.s.links = append(b.s.links, dest)
	return len(b.s.links)
}

// onlyImage returns the picture of a paragraph that is just one local image.
func (b *builder) onlyImage(n ast.Node, source []byte) *picture {
	img, ok := n.FirstChild().(*ast.Image)
	if !ok || img.NextSibling() != nil {
		return nil
	}
	p := b.localPicture(string(img.Destination)) // shortcut: svg and remote images are left out; rasterize them if users need them
	if p != nil {
		p.alt = plain(b.runs(img, source, run{}))
	}
	return p
}

func decodePicture(data []byte, ext string) *picture {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width == 0 || cfg.Height == 0 {
		return nil
	}
	return &picture{data: data, ext: ext, w: cfg.Width, h: cfg.Height}
}

// inlineOutsideCode applies inline to every line outside code fences, before
// Markdown parsing splits ":badge[x]" into separate text pieces.
func (b *builder) inlineOutsideCode(src string) string {
	lines := strings.Split(src, "\n")
	inFence := ""
	for i, l := range lines {
		if f := fenceRe.FindStringSubmatch(l); f != nil {
			if inFence == "" {
				inFence = f[1]
			} else if strings.HasPrefix(f[1], inFence[:1]) && len(f[1]) >= len(inFence) {
				inFence = ""
			}
			continue
		}
		if inFence == "" {
			lines[i] = b.inline(l)
		}
	}
	return strings.Join(lines, "\n")
}

var captionRe = regexp.MustCompile(`\bcaption:(?:"([^"]*)"|(\S+))`)

// figure: ::: figure src:chart.png caption:"..." becomes a picture and its caption.
func (b *builder) figure(attrs string) {
	s := srcRe.FindStringSubmatch(attrs)
	if s == nil {
		return
	}
	c := captionRe.FindStringSubmatch(attrs)
	if p := b.localPicture(s[1] + s[2]); p != nil {
		if c != nil {
			p.alt = c[1] + c[2]
		}
		b.add(item{pic: p})
	}
	if c != nil {
		b.add(item{paras: []para{{runs: []run{{text: b.inline(c[1] + c[2]), italic: true}}, center: true}}})
	}
}
