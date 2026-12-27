package core

import (
	"fmt"
	"html"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/yuin/goldmark"
)

// Block is one parsed ::: directive.
type Block struct {
	Name  string
	Args  []string          // positional words, e.g. "warning" in `::: box warning`
	Attrs map[string]string // key:value pairs, CSS properties and block options
	Body  string            // raw source between the opener and the closer
	Line  int               // 1-based line of the opener in the source
	opts  []string          // the directive's Options, skipped by Style
}

// Arg returns the i-th positional argument or def.
func (b *Block) Arg(i int, def string) string {
	if i < len(b.Args) {
		return b.Args[i]
	}
	return def
}

// Style turns the block's CSS properties into a validated style="" attribute.
func (b *Block) Style() (string, error) { return Style(b.Attrs, b.opts...) }

// Directive defines a block type. Built-in blocks live in the blocks package, one file each.
type Directive struct {
	Render  func(ctx *Context, b *Block) (string, error)
	Void    bool     // takes no body and no closing ::: (e.g. pagebreak)
	Options []string // non-CSS attributes the block reads itself (title, href...)
	CSS     string   // stylesheet rules for this block, added to every page
	JS      string   // script for this block, added once to every page that uses it
	// LoadJS, if set, gives the script instead of JS, read only for pages that
	// use the block: plugins with megabytes of script (mermaid) start fast.
	LoadJS func() string
}

var directives = map[string]Directive{}

// Register adds or replaces a directive. This is the extension point for blocks.
func Register(name string, d Directive) { directives[name] = d }

// IsVoid reports whether a block is one line, with no body and no closing :::.
func IsVoid(name string) bool { return directives[name].Void }

// IsBlock reports whether a ::: block with this name is registered.
func IsBlock(name string) bool { _, ok := directives[name]; return ok }

var fences = map[string]Directive{}

// RegisterFence handles a fenced code block by language, e.g. ```csv.
// The rest of the info string is parsed as attributes: ```csv title:"Sales".
// Void and Options are ignored for fences.
func RegisterFence(lang string, d Directive) { fences[lang] = d }

type asset struct{ key, content string }

// lookupAsset finds the directive behind an asset key.
func lookupAsset(key string) (Directive, bool) {
	var d Directive
	var ok bool
	switch {
	case strings.HasPrefix(key, "::"):
		d, ok = directives[key[2:]]
	case strings.HasPrefix(key, "``"):
		d, ok = fences[key[2:]]
	case strings.HasPrefix(key, ":"):
		d, ok = inlines[key[1:]]
	}
	return d, ok
}

// assets returns the CSS or JS of the blocks, fences and inlines a page used,
// each once, in a stable order. Keys are "::name" for blocks, "“lang" for
// fences and ":name" for inlines.
func assets(used map[string]bool, pick func(Directive) string) []asset {
	all := make(map[string]Directive, len(used))
	for n := range used {
		if d, ok := lookupAsset(n); ok {
			all[n] = d
		}
	}
	names := slices.Sorted(maps.Keys(all))
	var out []asset
	for _, n := range names {
		// A scan, not a map: assets are few, and hashing a multi-MB script costs more.
		if a := pick(all[n]); a != "" && !slices.ContainsFunc(out, func(o asset) bool { return o.content == a }) {
			out = append(out, asset{n, a})
		}
	}
	return out
}

// Context is passed to directives during rendering.
type Context struct {
	md        goldmark.Markdown
	opts      Options
	meta      map[string]string
	used      map[string]bool
	includes  []string        // files being included, to stop cycles
	included  int             // includes rendered so far on this page
	mdLine    int             // source line of the Markdown being converted, for inline errors
	ids       map[string]bool // ids set with id: on this page's blocks
	missing   []string        // links to pages the site does not have
	linked    []string        // pages of the site this page links to
	noImage   []string        // images that cannot be read
	anchored  []PageLink      // links to an #anchor of another page
	notes     []*noteScope    // footnotes in reach of the text being rendered, innermost last
	noteCount int             // footnotes numbered so far on this page
	// noteParts counts the parts of the page that may have footnotes goldmark handles, so their ids differ.
	noteParts int
	depth     int   // renders inside renders: blocks in blocks, includes
	work      *work // template budget of the page, shared by its includes
	deps      Deps  // for Result.Deps
}

// Use marks an asset as used by the page, so its CSS and JS are added.
// Keys: "::name" for blocks, "“lang" for fences, ":name" for inlines.
func (c *Context) Use(key string) { c.used[key] = true }

// Dir is the document's folder ("" for stdin without a base folder).
func (c *Context) Dir() string { return c.opts.Dir }

// Root is the folder "/" paths start from: the site root, else Dir.
func (c *Context) Root() string { return c.opts.Root }

// HideDrafts reports whether draft: true pages are left out (orna build).
func (c *Context) HideDrafts() bool { return c.opts.HideDrafts }

// Meta returns a front matter value ("" if missing).
func (c *Context) Meta(key string) string { return c.meta[key] }

// Vars replaces {{name}} variables in plain text, such as a block's title. Once
// the page's budget is spent it leaves them, and postProcess fails the page.
func (c *Context) Vars(s string) string {
	if !strings.Contains(s, "{{") || c.work.spend() != nil {
		return s
	}
	out := ExpandVars(s, c.meta)
	_ = c.work.spend(out)
	return out
}

// Markdown renders plain Markdown (no ::: blocks) to HTML; raw HTML is escaped.
func (c *Context) Markdown(src string) (string, error) {
	var buf strings.Builder
	err := c.convert(src, &buf)
	return buf.String(), err
}

// Inline renders one line of Markdown and inline elements (a title) without
// its <p>. Text that Markdown would make a block (a heading, a list) stays
// escaped text.
func (c *Context) Inline(src string) (string, error) {
	forgetNotes := func() {}
	if strings.Contains(src, "[^") {
		forgetNotes = c.saveNotes()
	}
	// "<" as an entity: raw HTML in a title shows as text, as it did before.
	out, err := c.Markdown(strings.ReplaceAll(src, "<", "&lt;"))
	if err != nil {
		return "", err
	}
	if s, ok := strings.CutPrefix(out, "<p>"); ok && strings.Count(s, "</p>") == 1 {
		if s, ok = strings.CutSuffix(s, "</p>\n"); ok {
			return s, nil
		}
	}
	forgetNotes()
	return html.EscapeString(src), nil
}

// HeadingText is the text of a Markdown heading, given without its "# ", as
// readers see it: no markup, no links.
func (c *Context) HeadingText(src string) string {
	used, notes := c.used, c.notes
	c.used, c.notes = maps.Clone(used), nil // only the text is shown: the page needs no script, CSS or footnote for it
	defer func() { c.used, c.notes = used, notes }()
	out, err := c.Markdown("# " + src)
	if err != nil {
		return src // a mistake in another page is reported there
	}
	return strings.TrimSpace(html.UnescapeString(tagRe.ReplaceAllString(out, "")))
}

// Emoji renders an emoji by its shortcode name (rocket); ok is false if there
// is none with that name.
func (c *Context) Emoji(name string) (out string, ok bool, err error) {
	code := ":" + name + ":"
	out, err = c.Inline(code)
	return out, err == nil && out != html.EscapeString(code), err
}

// ReadFile reads a file referenced by the document (src:data.xlsx,
// include:part.orna). Relative names resolve from the document's folder, names
// starting with / from the root (the site root, or the document's folder).
// Reads never leave the root, symlinks included, and never touch hidden
// files or folders (.env, .git), which hold secrets.
func (c *Context) ReadFile(name string) ([]byte, error) {
	if c.opts.Dir == "" {
		return nil, fmt.Errorf("cannot read %q: file references need a document file (not stdin)", name)
	}
	root, err := filepath.EvalSymlinks(c.opts.Root)
	if err != nil {
		return nil, err
	}
	full := filepath.Join(c.opts.Dir, filepath.FromSlash(name))
	if strings.HasPrefix(name, "/") {
		full = filepath.Join(c.opts.Root, filepath.FromSlash(name))
	}
	real, err := filepath.EvalSymlinks(full)
	if err != nil {
		return nil, fmt.Errorf("%q: file not found", name)
	}
	rel, err := filepath.Rel(root, real)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return nil, fmt.Errorf("%q is outside the document folder", name)
	}
	if hidden(filepath.Clean(filepath.FromSlash(name))) || hidden(rel) {
		return nil, fmt.Errorf("%q is a hidden file; documents cannot read hidden files or folders", name)
	}
	data, err := os.ReadFile(real)
	if err == nil {
		c.deps.file(name, data)
	}
	return data, err
}

// hidden reports whether any part of path starts with a dot (".." excepted).
func hidden(path string) bool {
	for part := range strings.SplitSeq(filepath.ToSlash(path), "/") {
		if strings.HasPrefix(part, ".") && part != "." && part != ".." {
			return true
		}
	}
	return false
}

const (
	maxIncludeDepth = 16
	maxIncludes     = 1000 // per page: a few files including each other many times multiply
)

// Include renders another Ornadoc file in place (its front matter is ignored).
// shortcut: paths inside an included file resolve from the including page, not the included file; track a dir stack if users need nested relative includes.
func (c *Context) Include(name string) (string, error) {
	key := filepath.Clean(name)
	if slices.Contains(c.includes, key) {
		return "", fmt.Errorf("include cycle: %s -> %s", strings.Join(c.includes, " -> "), name)
	}
	if len(c.includes) >= maxIncludeDepth {
		return "", fmt.Errorf("includes nested deeper than %d", maxIncludeDepth)
	}
	if c.included++; c.included > maxIncludes {
		return "", fmt.Errorf("too many includes (more than %d on one page)", maxIncludes)
	}
	data, err := c.ReadFile(name)
	if err != nil {
		return "", err
	}
	_, body, line := SplitFrontMatter(string(data))
	if body, err = applyTemplate(body, c.meta, line, c.work); err != nil {
		return "", fmt.Errorf("in %s: %w", name, err)
	}
	c.includes = append(c.includes, key)
	defer func() { c.includes = c.includes[:len(c.includes)-1] }()
	out, err := c.render(body, line)
	if err != nil {
		return "", fmt.Errorf("in %s: %w", name, err)
	}
	return out, nil
}

// Inner renders a block's body as Ornadoc (Markdown + directives).
func (c *Context) Inner(b *Block) (string, error) { return c.render(b.Body, b.Line+1) }

// Render renders Ornadoc source in this context; line is the source's first line.
func (c *Context) Render(src string, line int) (string, error) { return c.render(src, line) }

// IsFence reports whether a fenced block with this language is registered.
func IsFence(lang string) bool { _, ok := fences[lang]; return ok }
