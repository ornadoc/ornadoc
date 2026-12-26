package core

import (
	"bytes"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
)

// Markdown is rendered in parts, split at blocks and data fences, so footnotes
// are handled here, not by goldmark: text anywhere in a page, slide or block
// can refer to a note defined at its top level, and the notes are listed once,
// at its end. Numbers run through the whole page.
// shortcut: a definition inside a quote or a nested list is left to goldmark, which lists it on the spot, numbered from 1;
// take those out of the text too if people write them.

var (
	noteDefRe = regexp.MustCompile(`^ {0,3}\[\^([^\[\]\n]+)\]:`)
	// blockStartRe matches lines that end a paragraph without a blank line before them.
	blockStartRe = regexp.MustCompile("^\\s*(:{3}|`{3}|~{3}|#{1,6}\\s|[-*+]\\s|>|\\d+[.)]\\s|\\[\\^)")
)

// note is a footnote.
type note struct {
	body string
	line int // source line it starts on
	num  int // its number on the page, 0 until the text refers to it
	refs int // how often the text refers to it
	html string
}

// noteScope holds the footnotes of the source being rendered: a page, a slide,
// an included file or the inside of a block.
type noteScope struct {
	defs map[string]*note // by label
	used []*note          // by number
}

// takeNotes returns the footnotes defined in lines, and the lines with blank
// ones in their place: not those in code or in ::: blocks, which are rendered
// on their own.
func takeNotes(lines []string, firstLine int) (*noteScope, []string) {
	scope, rest := &noteScope{defs: map[string]*note{}}, slices.Clone(lines)
	depth, inFence := 0, ""
	for i := 0; i < len(lines); i++ {
		if inFence = Fence(lines[i], inFence); inFence != "" {
			continue
		}
		if m := openRe.FindStringSubmatch(lines[i]); m != nil && !directives[m[1]].Void {
			depth++
		} else if closeRe.MatchString(lines[i]) {
			depth--
		}
		m := noteDefRe.FindStringSubmatch(lines[i])
		if m == nil || depth > 0 {
			continue
		}
		end := noteEnd(lines, i)
		if _, ok := scope.defs[m[1]]; !ok {
			scope.defs[m[1]] = &note{body: noteBody(lines[i:end], len(m[0])), line: firstLine + i}
		}
		clear(rest[i:end])
		i = end - 1
	}
	return scope, rest
}

// noteBody is the text of a footnote without its label and indentation.
func noteBody(lines []string, label int) string {
	body := []string{strings.TrimSpace(lines[0][label:])}
	for _, l := range lines[1:] {
		if t, ok := strings.CutPrefix(l, "\t"); ok {
			l = t
		} else {
			l = strings.TrimPrefix(l, "    ")
		}
		body = append(body, l)
	}
	return strings.Join(body, "\n")
}

// noteEnd returns the index after the footnote that starts at lines[start]:
// it goes on with indented lines, and with the rest of its paragraph.
func noteEnd(lines []string, start int) int {
	end := start + 1
	for j := end; j < len(lines); j++ {
		l := lines[j]
		if strings.TrimSpace(l) == "" {
			continue
		}
		indented := strings.HasPrefix(l, "    ") || strings.HasPrefix(l, "\t")
		if lead(l) == ':' && (openRe.MatchString(l) || closeRe.MatchString(l)) ||
			!indented && (j > end || blockStartRe.MatchString(l)) {
			break
		}
		end = j + 1
	}
	return end
}

// noteParser turns [^label] into a link to its footnote.
type noteParser struct{ c *Context }

func (noteParser) Trigger() []byte { return []byte{'!', '['} } // ! or "Wow![^1]" would start an image

func (p noteParser) Parse(_ ast.Node, block text.Reader, _ parser.Context) ast.Node {
	line, _ := block.PeekLine()
	bang := ""
	if line[0] == '!' {
		bang = "!"
	}
	label, ok := bytes.CutPrefix(line[len(bang):], []byte("[^"))
	if !ok {
		return nil
	}
	// Not a regexp: it would look at the rest of the line at every "[^".
	end := bytes.IndexAny(label, "[]\n")
	if end < 1 || label[end] != ']' {
		return nil
	}
	n, scope := p.c.findNote(string(label[:end]))
	if n == nil {
		return nil // no such note: stays text
	}
	block.Advance(len(bang) + len("[^") + end + len("]"))
	// Counted when it is written: an image's description leaves it out.
	return &rawNode{render: func() string { return bang + p.c.noteRef(n, scope) }}
}

// findNote returns the footnote with a label and the scope that defines it, nil
// if there is none. A block's own notes come before the ones around it.
func (c *Context) findNote(label string) (*note, *noteScope) {
	for _, scope := range slices.Backward(c.notes) {
		if n, ok := scope.defs[label]; ok {
			return n, scope
		}
	}
	return nil, nil
}

// noteRef returns a link to n, and lists n at the end of its scope.
func (c *Context) noteRef(n *note, scope *noteScope) string {
	if n.num == 0 {
		c.noteCount++
		n.num = c.noteCount
		scope.used = append(scope.used, n)
	}
	n.refs++
	return fmt.Sprintf(`<sup id="%s"><a href="#fn:%d" class="footnote-ref" role="doc-noteref">%d</a></sup>`, noteRefID(n.num, n.refs), n.num, n.num)
}

// saveNotes returns a func that forgets the references made since, for
// rendered text that is not shown after all.
func (c *Context) saveNotes() (restore func()) {
	count, refs := c.noteCount, map[*note]int{}
	for _, scope := range c.notes {
		for _, n := range scope.used {
			refs[n] = n.refs
		}
	}
	return func() {
		c.noteCount = count
		for _, scope := range c.notes {
			scope.used = slices.DeleteFunc(scope.used, func(n *note) bool {
				old, ok := refs[n]
				n.refs = old
				if !ok {
					n.num = 0
				}
				return !ok
			})
		}
	}
}

// noteRefID is the id of the nth reference to a footnote.
func noteRefID(num, nth int) string {
	if nth == 1 {
		return fmt.Sprintf("fnref:%d", num)
	}
	return fmt.Sprintf("fnref%d:%d", nth-1, num)
}

// noteList renders the footnotes of the innermost scope that the text refers to.
func (c *Context) noteList() (string, error) {
	scope := c.notes[len(c.notes)-1]
	for i := 0; i < len(scope.used); i++ { // used grows: a note can refer to another note
		n := scope.used[i]
		var err error
		if n.html, err = c.render(n.body, n.line); err != nil {
			return "", err
		}
	}
	if len(scope.used) == 0 {
		return "", nil
	}
	var b strings.Builder
	b.WriteString("<div class=\"footnotes\" role=\"doc-endnotes\">\n<hr>\n<ol>\n")
	next := 1 // the number the browser would give
	for _, n := range scope.used {
		value := ""
		if n.num != next {
			value = fmt.Sprintf(` value="%d"`, n.num)
		}
		next = n.num + 1
		var back strings.Builder
		for nth := 1; nth <= n.refs; nth++ {
			fmt.Fprintf(&back, `&#160;<a href="#%s" class="footnote-backref" role="doc-backlink">&#x21a9;&#xfe0e;</a>`, noteRefID(n.num, nth))
		}
		text, end := n.html, ""
		if t, ok := strings.CutSuffix(text, "</p>\n"); ok {
			text, end = t, "</p>\n"
		}
		fmt.Fprintf(&b, "<li id=\"fn:%d\"%s>\n%s%s%s</li>\n", n.num, value, text, back.String(), end)
	}
	b.WriteString("</ol>\n</div>\n")
	return b.String(), nil
}
