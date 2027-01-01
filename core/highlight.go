package core

import (
	"bufio"
	"bytes"
	"cmp"
	"fmt"
	"regexp"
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
// unknown language is written as plain code, as the highlighter would. It also
// puts the id: and class: after the language on the code's outer element.
type highlighter struct {
	c     *Context
	inner renderer.NodeRendererFunc
}

func newHighlighter(c *Context, opts ...highlighting.Option) renderer.NodeRenderer {
	h := &highlighter{c: c}
	highlighting.NewHTMLRenderer(opts...).RegisterFuncs(captureFunc(func(f renderer.NodeRendererFunc) { h.inner = f }))
	return h
}

type captureFunc func(renderer.NodeRendererFunc)

func (c captureFunc) Register(_ ast.NodeKind, f renderer.NodeRendererFunc) { c(f) }

func (h *highlighter) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(ast.KindFencedCodeBlock, h.render)
}

// codeNamesRe finds the options of a code fence, and nameFirstRe one without a
// language. Only with ":", as Markdown files may have id="..." for other tools.
var (
	codeNamesRe = regexp.MustCompile(`(?:^|\s)(?:id|class):`)
	nameFirstRe = regexp.MustCompile(`^(?:id|class):`)
)

func (h *highlighter) render(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	n := node.(*ast.FencedCodeBlock)
	if !entering || n.Info == nil || !codeNamesRe.Match(n.Info.Segment.Value(source)) {
		return h.code(w, source, n, entering)
	}
	info := n.Info.Segment
	if nameFirstRe.Match(info.Value(source)) {
		n.Info = nil // not a language
	}
	fail := func(err error) (ast.WalkStatus, error) {
		line := h.c.mdLine + bytes.Count(source[:info.Start], []byte("\n"))
		return ast.WalkStop, fmt.Errorf("line %d: %s: %w", line, cmp.Or(string(n.Language(source)), "code"), err)
	}
	_, attrs, err := ParseAttrs(string(info.Value(source)))
	if err != nil {
		return fail(err)
	}
	b := &Block{Attrs: attrs}
	id, err := takeID(b)
	if err != nil {
		return fail(err)
	}
	classes, err := takeClasses(b)
	if err != nil {
		return fail(err)
	}
	var buf bytes.Buffer
	bw := bufio.NewWriter(&buf)
	status, err := h.code(bw, source, n, entering)
	if err != nil {
		return status, err
	}
	_ = bw.Flush() // to memory: cannot fail
	out, err := h.c.markTag(id, classes, buf.String())
	if err != nil {
		return fail(err)
	}
	_, _ = w.WriteString(out)
	return status, nil
}

func (h *highlighter) code(w util.BufWriter, source []byte, n *ast.FencedCodeBlock, entering bool) (ast.WalkStatus, error) {
	lang := n.Language(source)
	if lang == nil || !entering || isKnownLang(string(lang)) {
		return h.inner(w, source, n, entering)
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
