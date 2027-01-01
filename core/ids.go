package core

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
)

// Every block and fenced block gets a class for its kind on its outer element
// (orna-card, orna-csv, orna-<plugin block>), and the page gets one id on
// <main> from its file path (page-docs-intro). custom.css targets one kind
// on one page with #page-docs-intro .orna-card. An id: the author sets is
// also put on the block, for in-page links or one particular item, and so are
// the names in class:, for several items.

var (
	idRe        = regexp.MustCompile(`^[A-Za-z][\w-]*$`)
	idSlugRe    = regexp.MustCompile(`[^a-z0-9]+`)
	openTagRe   = regexp.MustCompile(`^\s*<([a-zA-Z][a-zA-Z0-9-]*)([^>]*)>`)
	classAttrRe = regexp.MustCompile(`\sclass="([^"]*)"`)
)

// takeID removes id: from the block's attributes (it is not a CSS property).
func takeID(b *Block) (string, error) {
	id, ok := b.Attrs["id"]
	if !ok {
		return "", nil
	}
	delete(b.Attrs, "id")
	if !idRe.MatchString(id) {
		return "", fmt.Errorf("id %q: use letters, digits, - and _, starting with a letter", id)
	}
	return id, nil
}

// takeClasses removes class: from the block's attributes, one or more names
// separated by spaces. A block with a class option of its own keeps it.
func takeClasses(b *Block) ([]string, error) {
	value, ok := b.Attrs["class"]
	if !ok || slices.Contains(b.opts, "class") {
		return nil, nil
	}
	delete(b.Attrs, "class")
	names := strings.Fields(value)
	if len(names) == 0 || slices.ContainsFunc(names, func(n string) bool { return !idRe.MatchString(n) }) {
		return nil, fmt.Errorf("class %q: use letters, digits, - and _, starting with a letter; separate several with spaces", value)
	}
	return names, nil
}

// markBlock puts the block's kind class (orna-<kind>) on its outer element,
// and the id and classes the author set, if any. Most blocks already carry
// their kind's class and have neither, and come back unchanged, without a copy.
func (c *Context) markBlock(b *Block, id string, classes []string, html string) (string, error) {
	if b.Name == "include" {
		return html, nil
	}
	return c.markTag(id, append([]string{"orna-" + strings.ToLower(b.Name)}, classes...), html)
}

// markTag puts an id and classes, if any, on the element that html starts with.
func (c *Context) markTag(id string, add []string, html string) (string, error) {
	// The match ends at the first ">": do not hand the regexp the whole block.
	m := openTagRe.FindStringSubmatchIndex(html[:strings.IndexByte(html, '>')+1])
	if m == nil {
		return html, nil
	}
	attrs := html[m[4]:m[5]] // the opening tag after its name; m[4] == m[3]
	idAttr := ""
	if id != "" && !strings.Contains(attrs, " id=") {
		if c.ids[id] {
			return "", fmt.Errorf("id %q is used twice on this page", id)
		}
		c.ids[id] = true
		idAttr = ` id="` + id + `"`
	}
	cm := classAttrRe.FindStringSubmatchIndex(attrs)
	if cm != nil {
		has := strings.Fields(attrs[cm[2]:cm[3]])
		add = slices.DeleteFunc(add, func(n string) bool { return slices.Contains(has, n) })
	}
	switch {
	case len(add) == 0 && idAttr == "":
		return html, nil
	case len(add) == 0:
		return html[:m[3]] + idAttr + html[m[3]:], nil
	case cm == nil:
		return html[:m[3]] + idAttr + ` class="` + strings.Join(add, " ") + `"` + html[m[3]:], nil
	}
	end := m[4] + cm[3] // end of the class value
	sep := " "
	if cm[2] == cm[3] || html[end-1] == ' ' {
		sep = ""
	}
	return html[:m[3]] + idAttr + html[m[3]:end] + sep + strings.Join(add, " ") + html[end:], nil
}

// PageID is the id of a page's <main>: "page-" and its source path without
// the extension, as a slug ("docs/intro.md" -> "page-docs-intro"). "" for a
// page without a path (stdin) or whose name has no ASCII letters or digits.
// shortcut: non-ASCII letters are dropped from the slug ("über" -> "ber"); keep them if users need it.
func PageID(page string) string {
	stem := strings.TrimSuffix(page, path.Ext(page))
	slug := strings.Trim(idSlugRe.ReplaceAllString(strings.ToLower(stem), "-"), "-")
	if slug == "" {
		return ""
	}
	return "page-" + slug
}
