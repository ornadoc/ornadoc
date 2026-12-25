package core

import (
	"regexp"
	"slices"
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// linkTransformer fills in {{name}} variables in the addresses of Markdown
// links and images, and empties addresses with a scheme documents may not use.
type linkTransformer struct{ c *Context }

func (t linkTransformer) Transform(doc *ast.Document, reader text.Reader, _ parser.Context) {
	var bad []*ast.AutoLink
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch n := n.(type) {
		case *ast.Link:
			n.Destination = t.address(n.Destination)
		case *ast.Image:
			n.Destination = t.address(n.Destination, "data")
		case *ast.AutoLink:
			if n.AutoLinkType == ast.AutoLinkURL && !allowedScheme(string(n.URL(reader.Source()))) {
				bad = append(bad, n)
			}
		}
		return ast.WalkContinue, nil
	})
	for _, n := range bad { // after the walk, which must not see its nodes replaced
		n.Parent().ReplaceChild(n.Parent(), n, ast.NewString(n.Label(reader.Source())))
	}
}

func (t linkTransformer) address(dest []byte, extra ...string) []byte {
	u := t.c.Vars(string(dest))
	if !allowedScheme(u, extra...) {
		return nil
	}
	return []byte(u)
}

var schemeRe = regexp.MustCompile(`^([A-Za-z][A-Za-z0-9+.-]*):`)

// allowedScheme reports whether u is relative or has a scheme that is safe to
// open: http, https, mailto, tel or one of extra. The renderer still decides
// which data: addresses are images.
func allowedScheme(u string, extra ...string) bool {
	s := scheme(u)
	return s == "" || slices.Contains(append([]string{"http", "https", "mailto", "tel"}, extra...), s)
}

// scheme is the lowercase scheme a browser sees in u, "" for a relative address.
func scheme(u string) string {
	u = string(util.ResolveEntityNames(util.ResolveNumericReferences([]byte(u))))
	u = strings.Map(func(r rune) rune { // browsers skip these in front of and inside a scheme
		if r <= ' ' {
			return -1
		}
		return r
	}, u)
	if m := schemeRe.FindStringSubmatch(u); m != nil {
		return strings.ToLower(m[1])
	}
	return ""
}
