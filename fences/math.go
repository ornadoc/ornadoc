package fences

import (
	_ "embed"
	"html"
	"regexp"
	"sync"

	"github.com/ornadoc/ornadoc/core"
)

// mathJax is MathJax 3.2.2 tex-svg (Apache-2.0, https://www.mathjax.org),
// embedded so formulas work offline and in PDFs (SVG output, no font files).
// Added only to pages that use math.
//
//go:embed assets/mathjax-tex-svg.js
var mathJax string

// Safe, offline config: no extension loading (\require, autoload: they fetch
// from a CDN), no menu, \href shows its text only, and only .orna-math is typeset.
const mathConfig = `window.MathJax={tex:{inlineMath:[["\\(","\\)"]],displayMath:[["\\[","\\]"]],
packages:{"[-]":["require","autoload"]},macros:{href:["{#2}",2]}},svg:{fontCache:"global"},
options:{ignoreHtmlClass:"orna-page",processHtmlClass:"orna-math",enableMenu:false},loader:{load:[]}};`

// ```math
// \int_0^1 x^2\,dx = \frac{1}{3}
// ```
// Inline: $E = mc^2$ (like Pandoc: "$5 and $10" stays text), display: $$x^2$$
func init() {
	core.RegisterFence("math", core.Directive{Render: renderMath,
		// overflow-y: MathJax's hidden screen-reader copy is taller than the block and would add a scrollbar.
		CSS: `.orna-math-block{margin:1.2em 0;text-align:center;overflow-x:auto;overflow-y:hidden;break-inside:avoid}`,
		// Lazy: joining the 2 MB script at startup cost every orna run ~1.6 ms.
		LoadJS: sync.OnceValue(func() string { return mathConfig + mathJax })})
	core.RegisterInlineSyntax('$', inlineMath)
}

func renderMath(ctx *core.Context, b *core.Block) (string, error) {
	ctx.Use("``math")
	return `<div class="orna-math orna-math-block">\[` + html.EscapeString(b.Body) + `\]</div>`, nil
}

var (
	displayMathRe = regexp.MustCompile(`^\$\$([^$\n]+)\$\$`)
	// Pandoc rule: no space after the opening $, none before the closing $,
	// and no digit right after it.
	inlineMathRe = regexp.MustCompile(`^\$([^\s$](?:[^$\n]*[^\s$\\])?)\$`)
)

func inlineMath(ctx *core.Context, line []byte) (string, int, error) {
	if m := displayMathRe.FindSubmatch(line); m != nil {
		ctx.Use("``math")
		return `<span class="orna-math">\[` + html.EscapeString(string(m[1])) + `\]</span>`, len(m[0]), nil
	}
	m := inlineMathRe.FindSubmatch(line)
	if m == nil || len(line) > len(m[0]) && line[len(m[0])] >= '0' && line[len(m[0])] <= '9' {
		return "", 0, nil
	}
	ctx.Use("``math")
	return `<span class="orna-math">\(` + html.EscapeString(string(m[1])) + `\)</span>`, len(m[0]), nil
}
