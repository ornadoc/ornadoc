package docx

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// node is an element of the page, or text when tag is "".
type node struct {
	tag, text string
	attrs     map[string]string
	kids      []*node
	src       string // its HTML
}

func (n *node) has(class string) bool {
	return slices.Contains(strings.Fields(n.attrs["class"]), class)
}

// all is n and what is in it, in document order.
func (n *node) all(yield func(*node) bool) { n.walk(yield) }

func (n *node) walk(yield func(*node) bool) bool {
	if !yield(n) {
		return false
	}
	for _, k := range n.kids {
		if !k.walk(yield) {
			return false
		}
	}
	return true
}

// find is the first tag element in n, or nil.
func (n *node) find(tag string) *node {
	for k := range n.all {
		if k.tag == tag {
			return k
		}
	}
	return nil
}

func (n *node) content() string {
	var b strings.Builder
	for k := range n.all {
		b.WriteString(k.text)
	}
	return b.String()
}

var (
	scriptRe = regexp.MustCompile(`(?s)<script\b.*?</script>|<style\b.*?</style>`)
	voidTags = append([]string{"source", "track", "wbr", "embed"}, xml.HTMLAutoClose...)
)

// splitPage cuts a rendered page into what is before its <main>, the content of it, and what is after.
func splitPage(page string) (head, content, tail string, err error) {
	start, end := strings.Index(page, "<body><main"), strings.LastIndex(page, "</main>")
	if start < 0 || end < start {
		return "", "", "", errors.New("not a page made by Ornadoc")
	}
	start += len("<body>")
	open := start + strings.IndexByte(page[start:], '>') + 1
	return page[:start], page[open:end], page[end+len("</main>"):], nil
}

// noScripts is a part of a page without its scripts. A regexp takes long for megabytes of them.
func noScripts(s string) string {
	var b strings.Builder
	for {
		before, rest, ok := strings.Cut(s, "<script")
		_, after, closed := strings.Cut(rest, "</script>")
		if !ok || !closed {
			b.WriteString(s)
			return b.String()
		}
		b.WriteString(before)
		s = after
	}
}

// parse reads the content of a page. The engine wrote it, with all HTML of
// the document escaped, so it is regular enough for the XML decoder.
func parse(content string) (*node, error) {
	content = scriptRe.ReplaceAllString(content, "")
	content = strings.Map(func(r rune) rune { // XML refuses control characters
		if unicode.IsControl(r) && r != '\n' && r != '\t' && r != '\r' || r == 0xFFFE || r == 0xFFFF {
			return unicode.ReplacementChar
		}
		return r
	}, content)
	d := xml.NewDecoder(strings.NewReader(content))
	d.Strict, d.AutoClose, d.Entity = false, voidTags, xml.HTMLEntity
	root := &node{tag: "main"}
	open := []*node{root}
	starts := []int64{0}
	for {
		from := d.InputOffset()
		t, err := d.Token()
		if err == io.EOF {
			return root, nil
		}
		if err != nil {
			return nil, fmt.Errorf("reading the page: %w", err)
		}
		top := open[len(open)-1]
		switch t := t.(type) {
		case xml.CharData:
			top.kids = append(top.kids, &node{text: string(t)})
		case xml.StartElement:
			n := &node{tag: t.Name.Local, attrs: map[string]string{}, src: content[from:d.InputOffset()]}
			for _, a := range t.Attr {
				n.attrs[a.Name.Local] = a.Value
			}
			top.kids = append(top.kids, n)
			open, starts = append(open, n), append(starts, from)
		case xml.EndElement:
			if !slices.Contains(voidTags, top.tag) {
				top.src = content[starts[len(starts)-1]:d.InputOffset()]
			}
			open, starts = open[:len(open)-1], starts[:len(starts)-1]
		}
	}
}
