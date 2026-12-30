package core

import (
	"bytes"
	"fmt"
	"html"
	"regexp"
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// InlineSyntax tries to parse inline text at a trigger character. line is
// the rest of the line starting at the trigger. It returns the HTML and the
// number of bytes consumed; consumed == 0 means "not mine". An error must
// still consume the text it rejects.
type InlineSyntax func(ctx *Context, line []byte) (html string, consumed int, err error)

// Supported trigger characters.
const inlineTriggers = ":{$"

var syntaxes = map[byte][]InlineSyntax{}

// RegisterInlineSyntax adds inline syntax starting with trigger (one of : { $).
// Code spans are never parsed, so `$x$` inside backticks stays literal.
func RegisterInlineSyntax(trigger byte, fn InlineSyntax) {
	if strings.IndexByte(inlineTriggers, trigger) < 0 {
		panic(fmt.Sprintf("orna: unsupported inline trigger %q", trigger))
	}
	syntaxes[trigger] = append(syntaxes[trigger], fn)
}

var inlines = map[string]Directive{}

// RegisterInline adds an inline element: `:name[label]{attrs}`. Render gets a
// Block whose Body is the label (plain text) and whose Args/Attrs come from
// the braces. Void and Options work as for blocks.
func RegisterInline(name string, d Directive) { inlines[name] = d }

// IsInline reports whether an inline element is registered.
func IsInline(name string) bool { _, ok := inlines[name]; return ok }

// :name[label]{words key:value}
var inlineRe = regexp.MustCompile(`^:([a-z][a-z0-9-]*)\[([^\]\n]*)\](?:\{([^}\n]*)\})?`)

func init() {
	RegisterInlineSyntax(':', inlineDirective)
	RegisterInlineSyntax('{', variable)
}

func inlineDirective(c *Context, line []byte) (string, int, error) {
	m := inlineRe.FindSubmatch(line)
	if m == nil {
		return "", 0, nil
	}
	name := string(m[1])
	d, ok := inlines[name]
	if !ok {
		return "", 0, nil // not ours: "Note:[x]" stays text
	}
	args, attrs, err := ParseAttrs(string(m[3]))
	if err != nil {
		return "", len(m[0]), fmt.Errorf(":%s[%s]: %w", name, m[2], err)
	}
	c.Use(":" + name)
	out, err := d.Render(c, &Block{Name: name, Args: args, Attrs: attrs, Body: c.Vars(string(m[2])), opts: d.Options})
	if err != nil {
		return "", len(m[0]), fmt.Errorf(":%s[%s]: %w", name, m[2], err)
	}
	return out, len(m[0]), nil
}

// {{name}} inserts a variable from vars: (or the title). Unknown names stay literal text, so
// template syntax in prose ({{ x }} in a Vue guide) is left alone.
var varRe = regexp.MustCompile(`^\{\{\s*([A-Za-z][\w-]*)\s*\}\}`)

func variable(c *Context, line []byte) (string, int, error) {
	m := varRe.FindSubmatch(line)
	if m == nil {
		return "", 0, nil
	}
	v, ok := Var(c.meta, string(m[1]))
	if !ok {
		return "", 0, nil
	}
	return html.EscapeString(v), len(m[0]), c.work.spend(v)
}

// rawNode carries HTML produced by an InlineSyntax (or its error).
type rawNode struct {
	ast.BaseInline
	html   string
	render func() string // instead of html: called when the node is written
	err    error
}

// lineOf returns the source line of the reader's position.
func lineOf(c *Context, block text.Reader) int {
	_, seg := block.Position()
	return c.mdLine + bytes.Count(block.Source()[:seg.Start], []byte("\n"))
}

var kindRaw = ast.NewNodeKind("OrnaInline")

func (n *rawNode) Kind() ast.NodeKind            { return kindRaw }
func (n *rawNode) Dump(source []byte, level int) { ast.DumpHelper(n, source, level, nil, nil) }
func (rawRenderer) RegisterFuncs(r renderer.NodeRendererFuncRegisterer) {
	r.Register(kindRaw, renderRaw)
}

type rawRenderer struct{}

func renderRaw(w util.BufWriter, _ []byte, n ast.Node, entering bool) (ast.WalkStatus, error) {
	if entering {
		rn := n.(*rawNode)
		if rn.err != nil {
			return ast.WalkStop, rn.err
		}
		if rn.render != nil {
			rn.html = rn.render()
		}
		_, _ = w.WriteString(rn.html)
	}
	return ast.WalkContinue, nil
}

// syntaxParser hooks the registered InlineSyntax funcs into goldmark.
type syntaxParser struct {
	c       *Context
	trigger byte
}

func (p *syntaxParser) Trigger() []byte { return []byte{p.trigger} }

func (p *syntaxParser) Parse(_ ast.Node, block text.Reader, _ parser.Context) ast.Node {
	line, _ := block.PeekLine()
	for _, fn := range syntaxes[p.trigger] {
		out, n, err := fn(p.c, line)
		if n > 0 {
			block.Advance(n)
			if err != nil {
				err = fmt.Errorf("line %d: %w", lineOf(p.c, block), err)
			}
			return &rawNode{html: out, err: err}
		}
	}
	return nil
}
