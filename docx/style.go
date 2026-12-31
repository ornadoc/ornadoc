package docx

import (
	"cmp"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/ornadoc/ornadoc/core"
)

// look is how text looks. Elements inside another start with its look.
type look struct {
	bold, italic, strike, underline, caps, mono bool
	color, mark                                 string // of the text and behind it: AABBCC, or "" for none
	size                                        float64
	vert                                        string // superscript, subscript
	align                                       string // left, center, right, both
	link                                        string // attribute of <w:hyperlink>
}

// classStyles is the CSS of the blocks' own classes, as far as Word can show
// it: "a.b" is for elements with both. Later ones win.
var classStyles = [][2]string{
	{"orna-title", "font-weight:700"},
	{"orna-toc-title", "font-weight:700"},
	{"orna-tab-title", "font-weight:700"},
	{"orna-center", "text-align:center"},
	{"orna-figure", "text-align:center"},
	{"mermaid", "text-align:center"},
	{"orna-num", "text-align:right"},
	{"orna-badge", "background:var(--accent);color:var(--on-accent);font-weight:700"},
	{"orna-badge.info", "background:#2563eb;color:#fff"},
	{"orna-badge.success", "background:#15803d;color:#fff"},
	{"orna-badge.warning", "background:#b45309;color:#fff"},
	{"orna-badge.danger", "background:#dc2626;color:#fff"},
	{"orna-badge.neutral", "background:var(--surface-2);color:var(--text)"},
	{"orna-mark", "background:#fde68a;color:#1f2933"},
	{"orna-kbd", "background:var(--surface-2)"},
	{"orna-button.orna-button-secondary", "background:var(--surface-2);color:var(--text)"},
	{"orna-api-title", "font-weight:700;font-size:16pt"},
	{"orna-api-tag", "font-weight:700;font-size:14pt"},
	{"orna-api-sub", "font-weight:700;color:var(--muted);text-transform:uppercase"},
	{"orna-api-schema-name", "font-weight:700"},
	{"orna-api-path", "font-weight:700"},
	{"orna-api-method", "background:#2563eb;color:#fff;font-weight:700"},
	{"orna-api-sum", "color:var(--muted)"},
}

// boxStyles are the blocks that become a box: their background and border.
// The boxes of ::: box have the background their mixed color has on white.
var boxStyles = [][2]string{
	{"orna-card", "background:var(--surface);border:var(--border)"},
	{"orna-details", "background:var(--surface);border:var(--border)"},
	{"orna-api-op", "background:var(--surface);border:var(--border)"},
	{"orna-api-schema", "background:var(--surface);border:var(--border)"},
	{"orna-api-head", "background:#0f172a;color:#e2e8f0"},
	{"orna-box.note", "background:#f4f6f8;border-left:#94a3b8"},
	{"orna-box.info", "background:#ebf2fe;border-left:#3b82f6"},
	{"orna-box.tip", "background:#e9f9ef;border-left:#22c55e"},
	{"orna-box.success", "background:#e9f9ef;border-left:#22c55e"},
	{"orna-box.warning", "background:#fef4e4;border-left:#f59e0b"},
	{"orna-box.danger", "background:#fdecec;border-left:#ef4444"},
}

// css is the declarations for n: from its classes in list, then its own style.
func (w *writer) css(n *node, list [][2]string) map[string]string {
	out := map[string]string{}
	add := func(style string) {
		for d := range strings.SplitSeq(style, ";") {
			if k, v, ok := strings.Cut(d, ":"); ok {
				out[strings.ToLower(strings.TrimSpace(k))] = w.expand(strings.TrimSpace(v))
			}
		}
	}
	for _, c := range list {
		a, b, both := strings.Cut(c[0], ".")
		if n.has(a) && (!both || n.has(b)) {
			add(c[1])
		}
	}
	add(n.attrs["style"])
	return out
}

var varRe = regexp.MustCompile(`var\((--[\w-]+)(?:\s*,\s*([^()]*))?\)`)

// expand puts the values of CSS variables in v. A variable can use others, a few levels deep.
func (w *writer) expand(v string) string {
	for range 4 {
		if !strings.Contains(v, "var(") {
			break
		}
		v = varRe.ReplaceAllStringFunc(v, func(m string) string {
			p := varRe.FindStringSubmatch(m)
			return cmp.Or(w.vars[p[1]], p[2])
		})
	}
	return v
}

// apply gives l what css says about text. The background is not text's: see fill.
func (l look) apply(css map[string]string) look {
	if v := css["font-weight"]; v != "" {
		n, _ := strconv.Atoi(v)
		l.bold = n >= 600 || strings.HasPrefix(v, "bold")
	}
	if v := css["font-style"]; v != "" {
		l.italic = v == "italic" || v == "oblique"
	}
	if v := css["text-decoration"]; v != "" {
		l.underline, l.strike = strings.Contains(v, "underline"), strings.Contains(v, "line-through")
	}
	if v := css["text-transform"]; v != "" {
		l.caps = v == "uppercase"
	}
	switch v := css["text-align"]; v {
	case "left", "center", "right":
		l.align = v
	case "justify":
		l.align = "both"
	case "start", "end":
		l.align = map[string]string{"start": "left", "end": "right"}[v]
	}
	if c := color(css["color"], ""); c != "" {
		l.color = c
	}
	if s := points(css["font-size"], cmp.Or(l.size, bodySize)); s > 0 {
		l.size = min(max(s, 6), 96)
	}
	return l
}

// fill is the background of css: a color, or the first one of a gradient. under is what it is on.
func fill(css map[string]string, under string) string {
	return color(cmp.Or(css["background-color"], css["background"]), under)
}

var lengthRe = regexp.MustCompile(`^([\d.]+)(px|pt|em|rem|%|mm|cm|in)$`)

// points is a CSS length in points, 0 if it is not one. em is the size that em and % are of.
func points(v string, em float64) float64 {
	m := lengthRe.FindStringSubmatch(strings.ToLower(strings.TrimSpace(v)))
	if m == nil {
		return 0
	}
	n, _ := strconv.ParseFloat(m[1], 64)
	return n * map[string]float64{"px": .75, "pt": 1, "em": em, "rem": bodySize, "%": em / 100, "mm": 72 / 25.4, "cm": 72 / 2.54, "in": 72}[m[2]]
}

var colorRe = regexp.MustCompile(`#[0-9a-fA-F]+|rgba?\([^)]*\)|[a-zA-Z]+`)

// color is the first color in a CSS value as AABBCC, or "". What is see-through
// is mixed with under, "" for white.
func color(v, under string) string {
	for _, c := range colorRe.FindAllString(v, -1) {
		rgb, alpha, ok := parseColor(strings.ToLower(c))
		if !ok {
			continue
		}
		if alpha <= 0 {
			return ""
		}
		back, _, _ := parseColor("#" + cmp.Or(under, "FFFFFF"))
		for i := range rgb {
			rgb[i] = rgb[i]*alpha + back[i]*(1-alpha)
		}
		return fmt.Sprintf("%02X%02X%02X", int(math.Round(rgb[0])), int(math.Round(rgb[1])), int(math.Round(rgb[2])))
	}
	return ""
}

func parseColor(c string) (rgb [3]float64, alpha float64, ok bool) {
	if c == "transparent" {
		return rgb, 0, true
	}
	if inner, isRGB := strings.CutPrefix(c, "rgb"); isRGB {
		parts := strings.FieldsFunc(strings.Trim(inner, "a()"), func(r rune) bool { return strings.ContainsRune(" ,/", r) })
		if len(parts) < 3 {
			return rgb, 0, false
		}
		alpha = 1
		for i, p := range parts[:min(len(parts), 4)] {
			num, percent := strings.CutSuffix(p, "%")
			n, err := strconv.ParseFloat(num, 64)
			switch {
			case err != nil:
				return rgb, 0, false
			case i == 3 && percent:
				alpha = min(n/100, 1)
			case i == 3:
				alpha = min(n, 1)
			case percent:
				rgb[i] = min(n, 100) * 2.55
			default:
				rgb[i] = min(n, 255)
			}
		}
		return rgb, alpha, true
	}
	hex, isHex := strings.CutPrefix(c, "#")
	if !isHex {
		if hex = namedColors[c]; hex == "" {
			return rgb, 0, false
		}
	}
	if len(hex) == 3 || len(hex) == 4 {
		var long strings.Builder
		for _, r := range hex {
			long.WriteString(string(r) + string(r))
		}
		hex = long.String()
	}
	if len(hex) == 6 {
		hex += "ff"
	}
	n, err := strconv.ParseUint(hex, 16, 32)
	if err != nil || len(hex) != 8 {
		return rgb, 0, false
	}
	return [3]float64{float64(n >> 24), float64(n >> 16 & 255), float64(n >> 8 & 255)}, float64(n&255) / 255, true
}

// readable reports whether text of a color can be told from what is behind it.
func readable(text, behind string) bool {
	light := func(c string) float64 {
		rgb, _, _ := parseColor("#" + c)
		sum := 0.0
		for i, part := range [3]float64{.2126, .7152, .0722} {
			sum += part * math.Pow(rgb[i]/255, 2.2)
		}
		return sum + .05
	}
	a, b := light(text), light(cmp.Or(behind, "FFFFFF"))
	return max(a, b)/min(a, b) >= 1.6
}

// themeVars are the page's CSS variables. Word pages are white, so the colors
// are those of the light theme, with the accent of the document's own.
func themeVars(meta map[string]string) (map[string]string, error) {
	light, err := core.ThemeColors("light")
	if err != nil {
		return nil, err
	}
	own, err := core.ThemeColors(meta["theme"])
	if err != nil {
		return nil, err
	}
	vars := map[string]string{}
	for k, v := range light {
		vars["--"+k] = v
	}
	vars["--accent"] = cmp.Or(meta["accent"], own["accent"], light["accent"])
	vars["--on-accent"] = cmp.Or(own["on-accent"], light["on-accent"])
	for k, v := range meta {
		if strings.HasPrefix(k, "--") {
			vars[k] = v
		}
	}
	return vars, nil
}

// fontName is the first font of a CSS list that is a font's name, else Calibri.
func fontName(list string) string {
	for f := range strings.SplitSeq(list, ",") {
		f = strings.Trim(strings.TrimSpace(f), `"'`)
		switch strings.ToLower(f) {
		case "", "system-ui", "sans-serif", "ui-sans-serif", "-apple-system", "blinkmacsystemfont", "inherit":
		case "serif", "ui-serif":
			return "Georgia"
		case "monospace", "ui-monospace":
			return "Consolas"
		default:
			return f
		}
	}
	return "Calibri"
}
