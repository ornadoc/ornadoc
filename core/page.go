package core

import (
	"bytes"
	"cmp"
	"fmt"
	"html"
	"maps"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

type page struct {
	title, style, print string
	custom              string // custom.css, last so it wins
	seo, lang, favicon  string // <meta> tags, <html lang>, website icon
	hook                string // what head hooks add, last in <head>
	slides, draft       bool
	dark, auto          bool
}

// pageVars maps front matter keys (CSS names) to the page's CSS variables.
var pageVars = map[string]string{
	"background": "--page-bg", "background-color": "--page-bg", "background-image": "--page-image",
	"color": "--text", "font-family": "--font", "max-width": "--width", "accent": "--accent",
	"background-size": "--page-size", "background-position": "--page-pos", "background-repeat": "--page-repeat", "background-attachment": "--page-attach",
}

func newPage(meta map[string]string, pagePath string) (*page, error) {
	themeRules, themeVars, err := themeCSS(meta["theme"])
	if err != nil {
		return nil, fmt.Errorf("front matter theme.name: %w", err)
	}
	keys := slices.Sorted(maps.Keys(meta))
	var decl []string
	for _, k := range keys {
		v := meta[k]
		switch {
		case v == "":
		case k == "background-image":
			u, err := ImageURL(v)
			if err != nil {
				return nil, fmt.Errorf("front matter theme.%s: %w", k, err)
			}
			decl = append(decl, "--page-image:"+u)
		case pageVars[k] != "" || strings.HasPrefix(k, "--"):
			val, err := CSSValue(v)
			if err != nil {
				return nil, fmt.Errorf("front matter theme.%s: %w", k, err)
			}
			name := pageVars[k]
			if name == "" {
				name = k // custom variable: --primary: #6366f1
				if !varNameRe.MatchString(k) {
					return nil, fmt.Errorf("front matter theme.%s: invalid variable name (use letters, digits, - and _)", k)
				}
			}
			decl = append(decl, name+":"+val)
		}
	}
	p := &page{title: meta["title"], slides: meta["layout"] == "slides", draft: meta["draft"] == "true", dark: themes[meta["theme"]].Dark, auto: meta["theme"] == "auto"}
	if p.seo, p.lang, p.favicon, err = seoHead(meta, pagePath); err != nil {
		return nil, err
	}
	p.style = themeRules
	if len(decl) > 0 {
		p.style += ":root{" + strings.Join(decl, ";") + "}"
	}
	bg := meta["background"]
	if bg == "" {
		bg = meta["background-color"]
	}
	if bg == "" {
		bg = themeVars["page-bg"]
	}
	p.print, err = printCSS(meta, bg, themeVars["muted"], p.slides)
	return p, err
}

// varNameRe is a custom CSS variable name; it is written into <style> as is.
var varNameRe = regexp.MustCompile(`^--[A-Za-z0-9_-]+$`)

var pageSizeRe = regexp.MustCompile(`^(?i:(A[3-6]|B[45]|letter|legal|ledger)( (landscape|portrait))?|[0-9.]+(mm|cm|in|px) [0-9.]+(mm|cm|in|px))$`)

// paperMM is the portrait width and height of each named paper size, in mm.
var paperMM = map[string][2]float64{
	"a3": {297, 420}, "a4": {210, 297}, "a5": {148, 210}, "a6": {105, 148}, "b4": {250, 353}, "b5": {176, 250},
	"letter": {215.9, 279.4}, "legal": {215.9, 355.6}, "ledger": {279.4, 431.8},
}

// pxPer converts a CSS length unit to px (96 px per inch).
var pxPer = map[string]float64{"px": 1, "in": 96, "cm": 96 / 2.54, "mm": 96 / 25.4}

// slideSizeCSS sizes a deck's slides and PDF pages from pdf.size (already
// validated by pageSizeRe); empty keeps the 1280x720 default.
func slideSizeCSS(size string) string {
	if size == "" {
		return `@page{size:1280px 720px;margin:0}`
	}
	var w, h float64
	f := strings.Fields(strings.ToLower(size))
	if mm, ok := paperMM[f[0]]; ok {
		w, h = mm[0]*pxPer["mm"], mm[1]*pxPer["mm"]
		if len(f) == 2 && f[1] == "landscape" {
			w, h = h, w
		}
	} else {
		w, h = lengthPx(f[0]), lengthPx(f[1])
	}
	r := w / h * 100
	// Text follows width on 16:9 slides; taller slides get bigger text (sqrt of
	// how much taller than 16:9 they are), so a portrait carousel stays readable.
	// The slide's own font-size and padding can't use its cqw (that falls back to the
	// viewport), so they are shares of the slide width: min(vw, vh) like width.
	fs := 2.3 * math.Sqrt(math.Max(1, h/w*16/9))
	fv := fs * r / 100
	return fmt.Sprintf(`@page{size:%.6gpx %.6gpx;margin:0}.orna-slide{aspect-ratio:%.6g/%.6g;width:min(100vw,%.6gvh);width:min(100vw,%.6gdvh);`+
		`font-size:min(%.3gvw,%.3gvh);font-size:min(%.3gvw,%.3gdvh);padding:min(5vw,%.3gvh) min(7vw,%.3gvh)}`+
		// Print in px, so a preview that applies print rules in a bigger window (the editor's PDF view) still matches.
		`@media print{.orna-slide{width:%.6gpx;height:%.6gpx;font-size:%.4gpx;padding:%.4gpx %.4gpx}}`,
		w, h, w, h, r, r, fs, fv, fs, fv, 5*r/100, 7*r/100, w, h, fs*w/100, 5*w/100, 7*w/100)
}

// lengthPx turns a validated length like "285.75mm" into px.
func lengthPx(s string) float64 {
	n, _ := strconv.ParseFloat(s[:len(s)-2], 64)
	return n * pxPer[s[len(s)-2:]]
}

// marginBoxes maps front matter keys to @page margin boxes.
var marginBoxes = [][2]string{
	{"header-left", "top-left"}, {"header", "top-center"}, {"header-right", "top-right"},
	{"footer-left", "bottom-left"}, {"footer", "bottom-center"}, {"footer-right", "bottom-right"},
}

// printCSS builds the @page rule: size, margins, page background and
// header/footer text with {page}, {pages} and {title} placeholders.
func printCSS(meta map[string]string, bg, muted string, slides bool) (string, error) {
	size := meta["page-size"]
	if size != "" && !pageSizeRe.MatchString(size) {
		return "", fmt.Errorf("front matter pdf.size: %q (use A4, letter, \"A4 landscape\" or \"210mm 297mm\")", size)
	}
	if slides {
		return slideSizeCSS(size), nil
	}
	if size == "" {
		size = "A4"
	}
	margin := meta["margin"]
	if margin == "" {
		margin = "16mm 18mm"
	}
	margin, err := CSSValue(margin)
	if err != nil {
		return "", fmt.Errorf("front matter pdf.margin: %w", err)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "@page{size:%s;margin:%s;", size, margin)
	if bg != "" {
		if bg, err = CSSValue(bg); err != nil {
			return "", fmt.Errorf("front matter theme.background: %w", err)
		}
		fmt.Fprintf(&b, "background:%s;", bg)
	}
	img := meta["background-image"]
	if img != "" {
		// On the sheet itself, so it also covers the margins (CSS variables don't reach @page).
		u, err := ImageURL(img)
		if err != nil {
			return "", fmt.Errorf("front matter theme.background-image: %w", err)
		}
		fmt.Fprintf(&b, "background-image:%s;", u)
		for _, kv := range [][2]string{{"background-size", "cover"}, {"background-position", "center"}, {"background-repeat", "no-repeat"}} {
			v := cmp.Or(meta[kv[0]], kv[1])
			if v, err = CSSValue(v); err != nil {
				return "", fmt.Errorf("front matter theme.%s: %w", kv[0], err)
			}
			fmt.Fprintf(&b, "%s:%s;", kv[0], v)
		}
	}
	if muted == "" {
		muted = "#64748b"
	}
	for _, mb := range marginBoxes {
		if v := meta[mb[0]]; v != "" {
			fmt.Fprintf(&b, "@%s{content:%s;color:%s;font:9pt system-ui,sans-serif}", mb[1], cssContent(v, meta), muted)
		}
	}
	b.WriteString("}")
	if img != "" {
		b.WriteString("@media print{html{background:none}}") // the sheet already shows it; don't paint the text area twice
	}
	return b.String(), nil
}

var placeholderRe = regexp.MustCompile(`\{pages?\}`)

// cssContent turns "Page {page} of {pages}" into a safe CSS content value.
// headerVarRe matches {{name}} front matter variables in headers and footers.
var headerVarRe = regexp.MustCompile(`\{\{\s*([A-Za-z][\w-]*)\s*\}\}`)

func cssContent(s string, meta map[string]string) string {
	s = strings.ReplaceAll(s, "{title}", meta["title"])
	s = ExpandVars(s, meta)
	var parts []string
	last := 0
	for _, m := range placeholderRe.FindAllStringIndex(s, -1) {
		if m[0] > last {
			parts = append(parts, cssString(s[last:m[0]]))
		}
		parts = append(parts, "counter("+s[m[0]+1:m[1]-1]+")")
		last = m[1]
	}
	if last < len(s) || len(parts) == 0 {
		parts = append(parts, cssString(s[last:]))
	}
	return strings.Join(parts, " ")
}

// cssString quotes text for CSS; escapes keep it inside the string and the
// <style> element.
func cssString(s string) string {
	return `"` + cssEscaper.Replace(s) + `"`
}

var cssEscaper = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\A `, "\r", `\D `, "\f", `\C `, "<", `\3C `, ">", `\3E `)

func (p *page) wrap(body string, c *Context, res *Result) []byte {
	title := p.title
	if title == "" {
		title = "Document"
	}
	var css strings.Builder
	css.Grow(8 << 10) // the CSS of a typical page's blocks
	for _, a := range assets(c.used, func(d Directive) string { return d.CSS }) {
		css.WriteString(a.content)
		css.WriteByte('\n')
	}
	head := ""
	if c.opts.Site {
		head = `<meta name="orna-root" content="` + html.EscapeString(c.opts.SiteRoot) + `">` + "\n"
	}
	mainAttrs := ""
	if id := PageID(c.opts.Page); id != "" {
		mainAttrs = ` id="` + id + `"`
	}
	bodyClass := "orna-page"
	if p.slides {
		bodyClass = "orna-page orna-deck"
		css.WriteString(slidesCSS)
	}
	if usesAnimation(body) {
		css.WriteString(animationCSS)
	}
	// data-theme lets custom.css style dark mode: [data-theme=dark] .card{...}
	mode := "light"
	if p.dark {
		mode = "dark"
		head += `<meta name="color-scheme" content="dark">` + "\n"
	}
	theme := ` data-theme="` + mode + `"`
	switch {
	case p.auto:
		theme = ""
		head += themeJS("")
	case c.used["::theme-toggle"]:
		head += themeJS(mode)
	}
	js := scriptAssets(c, p.slides)
	// One buffer sized up front: scripts such as MathJax are megabytes, so each
	// intermediate string copy would cost real time and memory.
	n := len(body) + len(baseCSS) + len(p.style) + css.Len() + len(p.print) + len(p.custom) + len(head) + len(p.seo) + len(p.hook) + 512
	for _, a := range js {
		n += len(a.content) + 64
	}
	b := bytes.NewBuffer(make([]byte, 0, n))
	b.WriteString(`<!DOCTYPE html>
<html lang="` + p.lang + `"` + theme + `><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
`)
	for _, s := range []string{head, p.seo, faviconLink(p.favicon, c.opts.Site, c.opts.SiteRoot),
		`<title>`, html.EscapeString(title), "</title>\n<style>", baseCSS, p.style, css.String(), p.print, p.custom,
		"</style>\n", p.hook, "</head><body><main" + mainAttrs + " class=\"" + bodyClass + "\">\n", draftBadge(p.draft), body, "</main>"} {
		b.WriteString(s)
	}
	writeScripts(b, js, c, res)
	b.WriteString("</body></html>\n")
	return b.Bytes()
}

// scriptAssets lists each used block's JS, plus the deck script for slides.
func scriptAssets(c *Context, slides bool) []asset {
	list := assets(c.used, func(d Directive) string {
		if d.LoadJS != nil {
			return d.LoadJS()
		}
		return d.JS
	})
	if slides {
		list = append(list, asset{"deck", slidesJS})
	}
	return list
}

// writeScripts writes each script in its own <script>, so one failing script
// cannot stop the others. In site mode or with ExternalScripts each goes to its own file.
func writeScripts(b *bytes.Buffer, list []asset, c *Context, res *Result) {
	for _, a := range list {
		if c.opts.Site || c.opts.ExternalScripts {
			name := "_orna/" + assetFile(a.key) + ".js"
			if res.Scripts == nil {
				res.Scripts = map[string]string{}
			}
			res.Scripts[name] = a.content
			b.WriteString(`<script src="` + html.EscapeString(c.opts.SiteRoot+name) + `"></script>`)
			continue
		}
		b.WriteString("<script>")
		sep := ""
		for part := range strings.SplitSeq(a.content, "</script") { // escape without copying the script
			b.WriteString(sep)
			b.WriteString(part)
			sep = `<\/script`
		}
		b.WriteString("</script>")
	}
}

// assetFile turns an asset key ("“math", "::tabs", ":badge") into a file name.
func assetFile(key string) string {
	switch {
	case strings.HasPrefix(key, "``"):
		return "fence-" + key[2:]
	case strings.HasPrefix(key, "::"):
		return "block-" + key[2:]
	case strings.HasPrefix(key, ":"):
		return "inline-" + key[1:]
	}
	return key
}

const baseCSS = `
:root{--page-bg:#fff;--page-image:none;--page-size:cover;--page-pos:center;--page-repeat:no-repeat;--page-attach:fixed;--text:#1f2933;--muted:#556274;--accent:#4f46e5;--on-accent:#fff;--width:820px;
--surface:#fff;--surface-2:#f1f5f9;--border:#e2e8f0;--code-bg:rgba(127,127,127,.14);
--font:system-ui,-apple-system,"Segoe UI",Roboto,sans-serif}
*{box-sizing:border-box;-webkit-print-color-adjust:exact;print-color-adjust:exact}
html{background:var(--page-image) var(--page-pos)/var(--page-size) var(--page-repeat) var(--page-attach),var(--page-bg)}
body{margin:0;color:var(--text);font:16px/1.65 var(--font)}
.orna-page{max-width:var(--width);margin:0 auto;padding:48px 32px}
h1,h2,h3,h4{line-height:1.25;margin:1.6em 0 .6em;break-after:avoid;page-break-after:avoid}h1{font-size:2.2em;margin-top:0}
a{color:var(--accent)}img{max-width:100%}hr{border:0;border-top:1px solid var(--border);margin:2em 0}
code{font:.9em ui-monospace,Menlo,Consolas,monospace;background:var(--code-bg);padding:.1em .35em;border-radius:4px}
pre{background:#0d1117;color:#e6edf3;padding:16px;border-radius:10px;border:1px solid var(--border);overflow:auto;font-size:.9em;line-height:1.5}pre code{background:none;padding:0}
blockquote{margin:1em 0;padding:.2em 1em;border-left:4px solid var(--accent);color:var(--muted)}
table{border-collapse:collapse;width:100%;margin:1em 0}th,td{border:1px solid var(--border);padding:8px 12px;text-align:left}
th{background:var(--surface-2)}
[style*="background-image"]{background-size:cover;background-position:center}
.orna-wide{overflow-x:auto;margin:1em 0}.orna-wide>table{margin:0}
@media print{.orna-page{padding:0;max-width:none}.orna-wide{overflow:visible}}
`

// draftBadge marks a draft: true page, which orna build leaves out of the site.
func draftBadge(draft bool) string {
	if !draft {
		return ""
	}
	// Styled inline so pages that are not drafts carry no CSS for it.
	return `<div class="orna-draft" role="note" style="position:fixed;top:12px;right:12px;z-index:1000;padding:4px 12px;border-radius:999px;background:#b45309;color:#fff;font:600 12px/1.6 var(--font);letter-spacing:.06em;text-transform:uppercase;pointer-events:none">Draft</div>` + "\n"
}
