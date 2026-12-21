package core

import (
	"sync"

	"github.com/alecthomas/chroma/v2/lexers"
	highlighting "github.com/yuin/goldmark-highlighting/v2"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/util"
)

// knownLang caches whether chroma has a lexer for a fence language: for an
// unknown name it searches every lexer's file patterns, ~7 ms a code block.
var knownLang sync.Map

// highlighter is goldmark-highlighting that skips that search: code in an
// unknown language is written as plain code, as the highlighter would.
type highlighter struct{ inner renderer.NodeRendererFunc }

func newHighlighter(opts ...highlighting.Option) renderer.NodeRenderer {
	h := &highlighter{}
	highlighting.NewHTMLRenderer(opts...).RegisterFuncs(captureFunc(func(f renderer.NodeRendererFunc) { h.inner = f }))
	return h
}

type captureFunc func(renderer.NodeRendererFunc)

func (c captureFunc) Register(_ ast.NodeKind, f renderer.NodeRendererFunc) { c(f) }

func (h *highlighter) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(ast.KindFencedCodeBlock, h.render)
}

func (h *highlighter) render(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	n := node.(*ast.FencedCodeBlock)
	lang := n.Language(source)
	if lang == nil || !entering || isKnownLang(string(lang)) {
		return h.inner(w, source, node, entering)
	}
	_, _ = w.WriteString(`<pre><code class="language-`)
	html.DefaultWriter.Write(w, lang)
	_, _ = w.WriteString(`">`)
	lines := n.Lines()
	for i := range lines.Len() {
		line := lines.At(i)
		html.DefaultWriter.RawWrite(w, line.Value(source))
	}
	_, _ = w.WriteString("</code></pre>\n")
	return ast.WalkContinue, nil
}

func isKnownLang(lang string) bool {
	if v, ok := knownLang.Load(lang); ok {
		return v.(bool)
	}
	known := lexers.Get(lang) != nil
	knownLang.Store(lang, known)
	return known
}
