package pptx

import (
	"bytes"
	"cmp"
	"image"
	_ "image/gif" // image sizes for pictures
	_ "image/jpeg"
	_ "image/png"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/yuin/goldmark"
	emoji "github.com/yuin/goldmark-emoji"
	emojiast "github.com/yuin/goldmark-emoji/ast"
	"github.com/yuin/goldmark-emoji/definition"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	extast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"

	"github.com/ornadoc/ornadoc"
	"github.com/ornadoc/ornadoc/core"
	"github.com/ornadoc/ornadoc/fences"
)

// A slide is a title plus a column of items: text, tables and pictures.
type slide struct {
	title      []run
	big        bool // # heading: a title slide, centered
	items      []item
	links      []string // hyperlink targets, by rel order
	hasContent bool
	// shot is the whole slide as a picture, with links at hot; the rest is then unused.
	shot *picture
	hot  []ornadoc.SlideLink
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
	start  int // the number its run of numbered paragraphs starts at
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
	// drawn: a chart or diagram made by Draw.
	drawn bool
}

var (
	md = goldmark.New(goldmark.WithExtensions(extension.GFM, emoji.Emoji))

	fenceRe    = regexp.MustCompile("^\\s*(`{3,}|~{3,})\\s*([\\w-]*)([^`]*)$")
	codeSpanRe = regexp.MustCompile("``[^`]*``|`[^`\n]*`")
	inlineRe   = regexp.MustCompile(`:([a-z][a-z0-9-]*)\[([^\]\n]*)\](\{[^}\n]*\})?`)
)

// builder turns one slide's Ornadoc source into a slide.
type builder struct {
	s     *slide
	files *core.Files // the deck's, so its slides read a file once
	meta  map[string]string
	// front is the deck's front matter, draw makes pictures of blocks (nil: text only).
	front string
	draw  Draw
}

func buildSlide(src string, files *core.Files, meta map[string]string, front string, draw Draw) (*slide, error) {
	b := &builder{s: &slide{}, files: files, meta: meta, front: front, draw: draw}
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
			end := core.FenceEnd(lines, i+1, f[1]) // never closed: it runs to the end of the slide
			lang := strings.ToLower(f[2])
			_, attrs, err := core.ParseAttrs(f[3])
			if err != nil {
				return err
			}
			body := strings.Join(lines[i+1:end], "\n")
			switch lang {
			case "csv":
				flush()
				b.csvTable(body, attrs)
			case "excel", "openapi":
				flush()
				b.note("["+lang+": see the HTML or PDF version]", false)
			case "mermaid", "math", "chart":
				flush()
				if lang != "mermaid" || !b.drawn(lang, lines[i:min(end+1, len(lines))], cmp.Or(b.inline(attrs["title"]), "Diagram")) {
					b.code(body)
				}
			default:
				mdBuf = append(mdBuf, lines[i:min(end+1, len(lines))]...)
			}
			i = end
			continue
		}
		name, rest, ok := core.BlockOpen(l)
		if !ok {
			if !core.IsBlockClose(l) {
				mdBuf = append(mdBuf, l)
			}
			continue
		}
		flush()
		_, attrs, err := core.ParseAttrs(rest)
		if err != nil {
			return err
		}
		if core.IsVoid(name) {
			// shortcut: includes are not followed in PowerPoint export; inline the file if users need it
			if name == "figure" {
				b.figure(attrs)
			}
			continue
		}
		end := core.BlockEnd(lines, i+1)
		body := strings.Join(lines[i+1:end], "\n")
		block := lines[i:min(end+1, len(lines))]
		i = end
		if name == "chart" && b.drawn(name, block, cmp.Or(b.inline(attrs["title"]), "Chart")) {
			continue // the picture includes the title
		}
		if t := attrs["title"]; t != "" {
			b.add(item{paras: []para{{runs: b.titleRuns(t), center: center}}})
		}
		switch name {
		case "chart":
			b.chart(body, attrs)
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

// inline turns Ornadoc's inline syntax into plain text: :badge[x] -> x, {{name}} -> value.
func (b *builder) inline(s string) string {
	s = inlineRe.ReplaceAllStringFunc(s, func(m string) string {
		p := inlineRe.FindStringSubmatch(m)
		if !core.IsInline(p[1]) {
			return m // "arr:a[0]" is text
		}
		if p[1] == "icon" {
			if e, ok := definition.Github().Get(p[2]); ok && e.IsUnicode() {
				return string(e.Unicode)
			}
		}
		return p[2]
	})
	return core.ExpandVars(s, b.meta)
}

// inlineLine is inline for a line of Markdown: `code` stays as written.
func (b *builder) inlineLine(l string) string {
	var out strings.Builder
	last := 0
	for _, m := range codeSpanRe.FindAllStringIndex(l, -1) {
		out.WriteString(b.inline(l[last:m[0]]) + l[m[0]:m[1]])
		last = m[1]
	}
	return out.String() + b.inline(l[last:])
}

// titleRuns is a block's title, one line of Markdown, in bold.
func (b *builder) titleRuns(t string) []run {
	source := []byte(b.inlineLine(t))
	n := md.Parser().Parse(text.NewReader(source)).FirstChild()
	if n == nil || n.Kind() != ast.KindParagraph || n.NextSibling() != nil {
		return []run{{text: string(source), bold: true}}
	}
	return b.runs(n, source, run{bold: true})
}

func (b *builder) add(it item) {
	b.s.items = append(b.s.items, it)
	b.s.hasContent = true
}

// note adds a line of italic text.
func (b *builder) note(text string, center bool) {
	b.add(item{paras: []para{{runs: []run{{text: text, italic: true}}, center: center}}})
}

// drawn adds a picture of a block, given its source lines, and reports whether it could.
func (b *builder) drawn(name string, block []string, alt string) bool {
	if b.draw == nil {
		return false
	}
	data, err := b.draw(name, []byte(b.front+"\n"+strings.Join(block, "\n")+"\n"))
	if err != nil {
		return false // Draw's owner reports it; the block is exported as text
	}
	p := decodePicture(data, "png")
	if p == nil {
		return false
	}
	p.alt, p.drawn = alt, true
	b.add(item{pic: p})
	return true
}

func (b *builder) code(body string) {
	var ps []para
	for l := range strings.SplitSeq(strings.TrimRight(body, "\n"), "\n") {
		ps = append(ps, para{runs: []run{{text: l, mono: true}}, mono: true})
	}
	b.add(item{paras: ps})
}

func (b *builder) csvTable(body string, attrs map[string]string) {
	rows, err := fences.TextRows(b, body, b.query(attrs))
	switch {
	case err != nil && attrs["src"] != "":
		b.note("[table: "+err.Error()+"]", false)
	case err != nil || len(rows) == 0:
		b.code(body)
	default:
		b.add(item{tbl: limitTable(rows, attrs["total"] != "")})
	}
}

// File and Meta make the builder a fences.Source.
func (b *builder) File(name string) (core.File, error) { return b.files.File(name) }

// Meta returns a front matter value.
func (b *builder) Meta(key string) string { return b.meta[key] }

// query puts the variables in where:, as the web page does.
func (b *builder) query(attrs map[string]string) map[string]string {
	out := maps.Clone(attrs)
	out["where"] = core.Numbers(attrs["where"], b.meta)
	return out
}

// chart data (`labels: a, b` + `Series: 1, 2`, or `Label: value`) becomes a table.
func (b *builder) chart(body string, attrs map[string]string) {
	if attrs["src"] != "" {
		b.chartFile(attrs)
		return
	}
	var labels []string
	var rows [][]string
	for l := range strings.SplitSeq(body, "\n") {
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
	b.add(item{tbl: limitTable(rows, false)})
}

// chartFile shows the rows a chart reads from a CSV or Excel file.
func (b *builder) chartFile(attrs map[string]string) {
	attrs = b.query(attrs)
	t, err := fences.Load(b, attrs)
	if err == nil {
		t, err = fences.Query(t, attrs, true)
	}
	if err != nil {
		b.note("[chart: "+err.Error()+"]", false)
		return
	}
	if len(t.Header) > 0 {
		b.add(item{tbl: limitTable(append([][]string{t.Header}, t.Rows...), false)})
	}
}

// limitTable keeps a slide table readable: at most 15 rows, the total among them, and 8 columns.
// shortcut: bigger tables are cut, not split over slides; split them if users hit it.
func limitTable(rows [][]string, total bool) [][]string {
	if len(rows) > 15 {
		last := rows[len(rows)-1]
		rows = slices.Clone(rows[:15])
		if total {
			rows[14] = last
		}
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
	// blocks adds what is inside parent. like gives its paragraphs their level
	// and style; a bullet or number is for the first one only.
	var blocks func(parent ast.Node, like para)
	list := func(l *ast.List, like para) {
		num := max(l.Start, 1)
		start := num
		for li := l.FirstChild(); li != nil; li = li.NextSibling() {
			blocks(li, para{level: like.level + 1, bullet: !l.IsOrdered(), number: l.IsOrdered(), start: start, center: like.center, italic: like.italic})
			num++
			if c := li.FirstChild(); c != nil && c.NextSibling() != nil {
				start = num // PowerPoint may count afresh after paragraphs of another kind
			}
		}
	}
	blocks = func(parent ast.Node, like para) {
		put := func(p para, runs []run) {
			p.runs = runs
			cur = append(cur, p)
			like.bullet, like.number = false, false
		}
		for n := parent.FirstChild(); n != nil; n = n.NextSibling() {
			switch n.Kind() {
			case ast.KindHeading:
				h := n.(*ast.Heading)
				if parent == doc && b.s.title == nil && !b.s.hasContent && h.Level <= 2 {
					b.s.title = b.runs(n, source, run{})
					b.s.big = h.Level == 1
					continue
				}
				p := like
				p.bold = true
				put(p, b.runs(n, source, run{bold: true, italic: like.italic}))
			case ast.KindParagraph, ast.KindTextBlock:
				if parent == doc {
					if pic := b.onlyImage(n, source); pic != nil {
						flush()
						b.add(item{pic: pic})
						continue
					}
				}
				put(like, b.runs(n, source, run{italic: like.italic}))
			case ast.KindList:
				list(n.(*ast.List), like)
			case ast.KindBlockquote:
				quote := like
				quote.italic = true
				blocks(n, quote)
				like.bullet, like.number = false, false
			case ast.KindFencedCodeBlock, ast.KindCodeBlock:
				lines := n.Lines()
				for i := 0; i < lines.Len(); i++ {
					seg := lines.At(i)
					p := like
					p.mono, p.center = true, false
					put(p, []run{{text: strings.TrimRight(string(seg.Value(source)), "\n"), mono: true}})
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
				b.add(item{tbl: limitTable(rows, false)})
			}
		}
	}
	blocks(doc, para{center: center})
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
			case *extast.TaskCheckBox:
				r := f
				r.text = "☐ "
				if x.IsChecked {
					r.text = "☑ "
				}
				out = append(out, r)
			case *emojiast.Emoji:
				r := f
				r.text = ":" + string(x.ShortName) + ":"
				if x.Value.IsUnicode() {
					r.text = string(x.Value.Unicode)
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
	return joinRuns(out)
}

// joinRuns merges neighbors that look the same: the parser splits text at spaces.
func joinRuns(rs []run) []run {
	var out []run
	for _, r := range rs {
		if n := len(out); n > 0 {
			prev := out[n-1]
			joined := r
			joined.text = prev.text
			if joined == prev {
				out[n-1].text += r.text
				continue
			}
		}
		out = append(out, r)
	}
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
		if inFence = core.Fence(l, inFence); inFence == "" {
			lines[i] = b.inlineLine(l)
		}
	}
	return strings.Join(lines, "\n")
}

// figure: ::: figure src:chart.png caption:"..." becomes a picture and its caption.
func (b *builder) figure(attrs map[string]string) {
	src, caption := attrs["src"], b.inline(attrs["caption"])
	if src == "" {
		return
	}
	if p := b.localPicture(src); p != nil {
		p.alt = cmp.Or(b.inline(attrs["alt"]), caption)
		b.add(item{pic: p})
	}
	if caption != "" {
		b.note(caption, true)
	}
}
