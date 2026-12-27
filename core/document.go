// Package core is the Ornadoc engine: the parser, the block, inline, fence,
// property and theme registries, value validation and the page shell.
// Built-ins live in the blocks, inlines, fences, props and themes packages
// and register themselves here.
package core

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	chromahtml "github.com/alecthomas/chroma/v2/formatters/html"
	"github.com/yuin/goldmark"
	emoji "github.com/yuin/goldmark-emoji"
	highlighting "github.com/yuin/goldmark-highlighting/v2"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/util"
)

// Options control one render.
type Options struct {
	// Dir is the document's folder: relative file references resolve from it.
	// Empty disables file references (stdin).
	Dir string
	// Root confines file reads; "/x" references resolve from it. Defaults to Dir.
	Root string
	// Config is a shared front matter file. Empty: $ORNA_CONFIG, else the
	// nearest .ornarc in Dir or above (none for stdin without Dir).
	Config string
	// SiteRoot is the relative URL from this page to the site root ("../").
	// Setting Site enables site mode: links to .orna/.md become .html, "/x"
	// links become relative, and scripts go to separate files (Result.Scripts).
	SiteRoot string
	Site     bool
	// Page is this page's source path: from the site root in site mode
	// ("docs/intro.md"), else the file name. It gives the page id on <main>
	// (page-docs-intro); empty (stdin) means no page id.
	// Pages maps every page's source path to its URL from the site root
	// ("docs/intro/", "about.html"; "" is the home page); nil keeps x.md -> x.html.
	Page  string
	Pages map[string]string
	// ExternalScripts puts block scripts in Result.Scripts, loaded from
	// SiteRoot+"_orna/", without the rest of site mode (live preview).
	ExternalScripts bool
	// HideDrafts renders for the built site: ::: pages leaves out draft: true pages.
	HideDrafts bool
}

// Result is a rendered page.
type Result struct {
	HTML    []byte
	Meta    map[string]string // front matter
	Missing []string          // site mode: links to .orna/.md pages that do not exist
	Linked  []string          // site mode: source paths of the site's pages this page links to
	// MissingFiles are the images (src) that do not exist or are outside Root;
	// empty without Options.Dir.
	MissingFiles []string
	// MissingAnchors are the links to a place on this page ("#setup") that is
	// not there. Anchored are those to a place on another page of the site
	// (site mode); HasAnchor of that page's Result tells if it is there.
	MissingAnchors []string
	Anchored       []PageLink
	Anchors        map[string]bool   // ids on this page
	Deps           Deps              // what else the page depends on
	Scripts        map[string]string // site mode or ExternalScripts: "_orna/name.js" -> content
}

func (c *Context) newMarkdown() goldmark.Markdown {
	// Raw HTML stays escaped (goldmark default), so documents cannot inject scripts.
	return goldmark.New(
		goldmark.WithExtensions(extension.GFM, extension.NewFootnote(extension.WithFootnoteIDPrefixFunction(c.notePrefix)), extension.Typographer, emoji.Emoji),
		goldmark.WithParserOptions(parser.WithAutoHeadingID(),
			parser.WithASTTransformers(util.Prioritized(linkTransformer{c}, 100)),
			parser.WithInlineParsers(util.Prioritized(noteParser{c}, 50),
				util.Prioritized(&syntaxParser{c: c, trigger: ':'}, 50),
				util.Prioritized(&syntaxParser{c: c, trigger: '{'}, 50),
				util.Prioritized(&syntaxParser{c: c, trigger: '$'}, 50))),
		goldmark.WithRendererOptions(renderer.WithNodeRenderers(util.Prioritized(rawRenderer{}, 50),
			// Syntax highlighting for ```js, ```go, ```php... (inline styles, so PDFs keep colors).
			util.Prioritized(newHighlighter(highlighting.WithStyle("github-dark"),
				highlighting.WithFormatOptions(chromahtml.WithClasses(false), chromahtml.TabWidth(4))), 200))),
	)
}

// notePrefix keeps the ids of the footnotes goldmark handles unique: it
// numbers them from 1 in every part of the page (see noteScope for the others).
func (c *Context) notePrefix(ast.Node) []byte {
	return []byte("n" + strconv.Itoa(c.noteParts) + "-")
}

func newContext(o Options, meta map[string]string) *Context {
	if o.Root == "" {
		o.Root = o.Dir
	}
	c := &Context{opts: o, meta: meta, used: map[string]bool{}, ids: map[string]bool{}, work: &work{}}
	c.md = c.newMarkdown()
	return c
}

// IsDocument reports whether a file name is an Ornadoc document's: .orna or .md.
func IsDocument(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	return ext == ".orna" || ext == ".md"
}

// RenderBody renders Ornadoc source (without front matter) to an HTML fragment.
func RenderBody(src string) (string, error) {
	c := newContext(Options{}, map[string]string{})
	out, err := c.render(src, 1)
	if err != nil {
		return "", err
	}
	return postProcess(out, c)
}

// Render turns a full Ornadoc document (optional front matter + body) into a
// standalone HTML page. Plain Markdown is valid Ornadoc. File references such as
// src:data.xlsx are disabled; use RenderFile for those.
func Render(src []byte) ([]byte, error) {
	r, err := RenderWith(src, Options{})
	if err != nil {
		return nil, err
	}
	return r.HTML, nil
}

// RenderFile renders the document at path; it may reference files in its folder.
func RenderFile(path string) ([]byte, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	r, err := RenderWith(src, Options{Dir: filepath.Dir(path), Page: filepath.Base(path)})
	if err != nil {
		return nil, err
	}
	return r.HTML, nil
}

// Prepare reads a document's front matter (merged with its .ornarc) and runs
// its templates: the body is ready to render. line is the body's first line.
func Prepare(src []byte, o Options) (meta map[string]string, body string, line int, err error) {
	return prepare(src, o, &work{})
}

// prepare is Prepare spending from w, the page's template budget.
func prepare(src []byte, o Options, w *work) (meta map[string]string, body string, line int, err error) {
	meta, body, line = SplitFrontMatter(string(src))
	if meta, err = withConfig(meta, o); err != nil {
		return nil, "", 0, err
	}
	if meta, err = normalize(meta); err != nil {
		return nil, "", 0, err
	}
	if meta, err = calculate(meta, o, w); err != nil {
		return nil, "", 0, err
	}
	if t, ok := meta["title"]; ok {
		vars := maps.Clone(meta)
		delete(vars, "title") // {{title}} in the title itself stays text
		meta["title"] = ExpandVars(t, vars)
	}
	if body, err = applyTemplate(body, meta, line, w); err != nil {
		return nil, "", 0, err
	}
	return meta, body, line, nil
}

// ReadDocFile reads a file the document refers to, with the same limits as
// its blocks: inside the document's folder (or Root), no hidden files.
func ReadDocFile(o Options, name string) ([]byte, error) {
	if o.Root == "" {
		o.Root = o.Dir
	}
	return (&Context{opts: o}).ReadFile(name) // no Markdown needed to read a file
}

// RenderWith renders a full document with explicit options.
func RenderWith(src []byte, o Options) (*Result, error) {
	o.Config = ConfigPath(o.Config, o.Dir) // found once: config, custom.css and head hooks all need it
	w := &work{}
	meta, body, bodyLine, err := prepare(src, o, w)
	if err != nil {
		return nil, err
	}
	pageMeta := meta
	if img := ImagePath(meta["background-image"]); o.Site && img != "" {
		pageMeta = maps.Clone(meta)
		pageMeta["background-image"] = rebaseImage(img, o)
	}
	page, err := newPage(pageMeta, o.Page)
	if err != nil {
		return nil, err
	}
	if page.custom, err = loadCustomCSS(o); err != nil {
		return nil, err
	}
	if page.hook, err = hookHead(o); err != nil {
		return nil, err
	}
	c := newContext(o, meta)
	c.work = w // includes spend from the page's template budget
	c.deps = w.deps
	var html string
	if meta["layout"] == "slides" {
		html, err = c.renderSlides(body, bodyLine)
	} else {
		html, err = c.render(body, bodyLine)
	}
	if err != nil {
		return nil, err
	}
	if html, err = postProcess(html, c); err != nil {
		return nil, err
	}
	res := &Result{Meta: meta, Missing: c.missing, Linked: c.linked, MissingFiles: c.noImage, Anchored: c.anchored, Anchors: pageAnchors(html, o.Page), Deps: c.deps}
	res.MissingAnchors = missingAnchors(html, res)
	res.HTML = page.wrap(html, c, res)
	return res, nil
}

// bom is the invisible mark some Windows editors put at the start of a file.
const bom = "\ufeff"

// SplitFrontMatter reads a leading `---` block of `key: value` lines. It
// returns the values, the body and the body's first line number. Keys are
// lowercased, except CSS variables (--name), which are case-sensitive.
// A key with no value starts a group: the indented lines under it become
// group.key (`seo:` then `  description: x` is seo.description). Windows line
// ends become \n, in the body too. A # with a space on both sides starts a
// comment, so colors (#fff) and "Issue #42" stay values.
func SplitFrontMatter(src string) (map[string]string, string, int) {
	meta := map[string]string{}
	src = strings.TrimPrefix(strings.ReplaceAll(src, "\r\n", "\n"), bom)
	if !strings.HasPrefix(src, "---\n") {
		return meta, src, 1
	}
	lines := strings.Split(src, "\n")
	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "---" {
			group, sub, subIndent := "", "", 0
			for _, l := range lines[1:i] {
				if strings.HasPrefix(strings.TrimSpace(l), "#") {
					continue // comment
				}
				if k, v, ok := strings.Cut(l, ":"); ok {
					k = strings.TrimSpace(k)
					if !strings.HasPrefix(k, "--") {
						k = strings.ToLower(k)
					}
					v = trimComment(strings.TrimSpace(v))
					k = strings.TrimSpace(strings.TrimPrefix(k, "- ")) // "- name:" list items read like "name:"
					indent := len(l) - len(strings.TrimLeft(l, " \t"))
					switch {
					case indent > subIndent && sub != "": // a key of a group in a group: plugins.<name>.<key>
						k = group + "." + sub + "." + k
					case indent > 0 && group != "":
						sub = ""
						if v == "" {
							sub, subIndent = k, indent
						}
						k = group + "." + k
					case indent == 0 && v == "":
						group, sub = k, ""
					default:
						group, sub = "", ""
					}
					meta[k] = unquote(v)
				}
			}
			return meta, strings.Join(lines[i+1:], "\n"), i + 2
		}
	}
	return meta, src, 1 // no closing ---: treat as plain body
}

// commentRe matches a comment after a value, or in place of one.
var commentRe = regexp.MustCompile(`(^|\s+)#(\s.*)?$`)

// trimComment removes a comment after a value, but not a # inside its quotes.
func trimComment(v string) string {
	if v != "" && (v[0] == '"' || v[0] == '\'') {
		for i := 1; i < len(v); i++ {
			if v[i] != v[0] {
				continue
			}
			rest := v[i+1:]
			if loc := commentRe.FindStringIndex(rest); rest == "" || loc != nil && loc[0] == 0 {
				return v[:i+1]
			}
		}
	}
	return commentRe.ReplaceAllString(v, "")
}

// unquote removes one pair of matching surrounding quotes: "a" or 'a'.
func unquote(v string) string {
	if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[len(v)-1] == v[0] {
		return v[1 : len(v)-1]
	}
	return v
}
