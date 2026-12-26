package core

import (
	"bufio"
	"fmt"
	"io"
	"regexp"
	"strings"
	"sync"
)

var (
	openRe  = regexp.MustCompile(`^\s*:{3,}\s*([A-Za-z][\w-]*)(.*)$`)
	closeRe = regexp.MustCompile(`^\s*:{3,}\s*$`)
	fenceRe = regexp.MustCompile("^\\s*(`{3,}|~{3,})")
	// langRe reads a fence opener's language and attributes: ```csv title:"Sales"
	langRe = regexp.MustCompile("^\\s*(`{3,}|~{3,})\\s*([\\w-]+)(.*)$")
)

// mdWriters reuses goldmark's write buffer; without one it allocates 4 KB per call.
// A pool, not a field: blocks render markdown inside markdown.
var mdWriters = sync.Pool{New: func() any { return bufio.NewWriter(nil) }}

// convert renders Markdown to out through a pooled write buffer.
func (c *Context) convert(src string, out io.Writer) error {
	bw := mdWriters.Get().(*bufio.Writer)
	bw.Reset(out)
	err := c.md.Convert([]byte(src), bw) // goldmark flushes bw
	bw.Reset(nil)
	mdWriters.Put(bw)
	return err
}

// render walks the source line by line, sending plain runs to goldmark and
// directive blocks to their handlers. firstLine is used for error messages.
func (c *Context) render(src string, firstLine int) (string, error) {
	lines := strings.Split(src, "\n")
	var out, md strings.Builder
	mdStart := firstLine
	inFence := ""
	hasNotes := strings.Contains(src, "[^")
	if hasNotes {
		var scope *noteScope
		scope, lines = takeNotes(lines, firstLine)
		c.notes = append(c.notes, scope)
		defer func() { c.notes = c.notes[:len(c.notes)-1] }()
	}
	// shortcut: markdown rendered per segment so link refs don't cross ::: blocks, upgrade to a goldmark block extension if users hit it
	flush := func() error {
		if md.Len() == 0 {
			return nil
		}
		text := md.String()
		if strings.Contains(text, "[^") {
			c.noteParts++
		}
		c.mdLine = mdStart
		if err := c.convert(text, &out); err != nil {
			return err
		}
		md.Reset()
		return nil
	}
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		lc := lead(line)
		if m := fenceOpen(line, lc, inFence); m != nil {
			if d, ok := fences[strings.ToLower(m[2])]; ok {
				if err := flush(); err != nil {
					return "", err
				}
				end, html, err := c.renderFence(d, lines, i, firstLine+i, m)
				if err != nil {
					return "", err
				}
				out.WriteString(html)
				out.WriteByte('\n')
				i = end
				continue
			}
		}
		inFence = Fence(line, inFence)
		var m []string
		if inFence == "" && lc == ':' {
			m = openRe.FindStringSubmatch(line)
		}
		if m == nil {
			if md.Len() == 0 {
				mdStart = firstLine + i
			}
			md.WriteString(line)
			md.WriteByte('\n')
			continue
		}
		lineNo := firstLine + i
		d, ok := directives[m[1]]
		if !ok {
			return "", fmt.Errorf("line %d: unknown block %q", lineNo, m[1])
		}
		args, attrs, err := ParseAttrs(m[2])
		if err != nil {
			return "", fmt.Errorf("line %d: %w", lineNo, err)
		}
		b := &Block{Name: m[1], Args: args, Attrs: attrs, Line: lineNo, opts: d.Options}
		if !d.Void {
			end, err := findClose(lines, i+1)
			if err != nil {
				return "", fmt.Errorf("line %d: block %q: %w", lineNo, m[1], err)
			}
			b.Body = strings.Join(lines[i+1:end], "\n")
			i = end
		}
		if err := flush(); err != nil {
			return "", err
		}
		id, err := takeID(b)
		if err != nil {
			return "", fmt.Errorf("line %d: %s: %w", lineNo, m[1], err)
		}
		c.Use("::" + m[1])
		html, err := d.Render(c, b)
		if err != nil {
			return "", fmt.Errorf("line %d: %s: %w", lineNo, m[1], err)
		}
		if html, err = c.markBlock(b, id, html); err != nil {
			return "", fmt.Errorf("line %d: %s: %w", lineNo, m[1], err)
		}
		out.WriteString(html)
		out.WriteByte('\n')
	}
	if err := flush(); err != nil {
		return "", err
	}
	if hasNotes {
		list, err := c.noteList()
		if err != nil {
			return "", err
		}
		out.WriteString(list)
	}
	return out.String(), nil
}

// renderFence renders a registered fenced block that opens at lines[i] and
// returns the index of its closing fence.
func (c *Context) renderFence(d Directive, lines []string, i, lineNo int, m []string) (int, string, error) {
	end := -1
	for j := i + 1; j < len(lines); j++ {
		if Fence(lines[j], m[1]) == "" {
			end = j
			break
		}
	}
	if end < 0 {
		return 0, "", fmt.Errorf("line %d: %s: missing closing %s", lineNo, m[2], m[1])
	}
	args, attrs, err := ParseAttrs(m[3])
	if err != nil {
		return 0, "", fmt.Errorf("line %d: %w", lineNo, err)
	}
	b := &Block{Name: m[2], Args: args, Attrs: attrs, Line: lineNo, opts: d.Options,
		Body: strings.Join(lines[i+1:end], "\n")}
	id, err := takeID(b)
	if err != nil {
		return 0, "", fmt.Errorf("line %d: %s: %w", lineNo, m[2], err)
	}
	c.Use("``" + strings.ToLower(m[2]))
	html, err := d.Render(c, b)
	if err != nil {
		return 0, "", fmt.Errorf("line %d: %s: %w", lineNo, m[2], err)
	}
	if html, err = c.markBlock(b, id, html); err != nil {
		return 0, "", fmt.Errorf("line %d: %s: %w", lineNo, m[2], err)
	}
	return end, html, nil
}

// Fence tracks code fences: it returns the open fence marker after line, or "".
// A fence closes only on the same char with at least the opener's length and
// nothing after it.
func Fence(line, open string) string {
	if c := lead(line); c != '`' && c != '~' {
		return open
	}
	m := fenceRe.FindStringSubmatch(line)
	switch {
	case m == nil:
		return open
	case open == "":
		if inlineTicks(line, m[1]) {
			return ""
		}
		return m[1]
	case m[1][0] == open[0] && len(m[1]) >= len(open) && strings.TrimSpace(line) == m[1]:
		return ""
	}
	return open
}

// fenceOpen matches langRe on a line outside a fence; lc is lead(line).
func fenceOpen(line string, lc byte, inFence string) []string {
	if inFence != "" || (lc != '`' && lc != '~') {
		return nil
	}
	m := langRe.FindStringSubmatch(line)
	if m != nil && inlineTicks(line, m[1]) {
		return nil
	}
	return m
}

// inlineTicks reports whether a line that starts like a ``` fence has more
// backticks after the marker: that is inline code, as in CommonMark.
func inlineTicks(line, marker string) bool {
	_, info, _ := strings.Cut(line, marker)
	return marker[0] == '`' && strings.Contains(info, "`")
}

// FirstHeading is the text of the first "# " heading outside code, or "".
func FirstHeading(body string) string {
	open := ""
	for l := range strings.SplitSeq(body, "\n") {
		if open = Fence(l, open); open == "" && strings.HasPrefix(l, "# ") {
			return strings.TrimSpace(l[2:])
		}
	}
	return ""
}

// lead returns the first byte after leading \s (as RE2 defines it), or 0. Lines
// can match the fence and ::: regexps only if it is ` ~ or :, so most skip them.
func lead(line string) byte {
	if t := strings.TrimLeft(line, " \t\n\f\r"); t != "" {
		return t[0]
	}
	return 0
}

// findClose returns the index of the ::: line closing the block opened before start.
func findClose(lines []string, start int) (int, error) {
	depth, inFence := 1, ""
	for j := start; j < len(lines); j++ {
		wasIn := inFence != ""
		if inFence = Fence(lines[j], inFence); wasIn || inFence != "" {
			continue
		}
		if lead(lines[j]) != ':' {
			continue
		}
		if m := openRe.FindStringSubmatch(lines[j]); m != nil && !directives[m[1]].Void {
			depth++
		} else if closeRe.MatchString(lines[j]) {
			depth--
			if depth == 0 {
				return j, nil
			}
		}
	}
	return 0, fmt.Errorf("missing closing :::")
}

var attrRe = regexp.MustCompile(`\s*(?:([\w-]+)\s*[=:]\s*(?:"([^"]*)"|'([^']*)'|(\S+?));?(?:\s|$)|"([^"]*)"|(\S+))`)

// ParseAttrs splits `warning title:"Hi there" background-color:#fff` into args
// and attrs. Values may use : or =, with optional spaces and a trailing ;.
func ParseAttrs(s string) ([]string, map[string]string, error) {
	args, attrs := []string{}, map[string]string{}
	s = strings.TrimSpace(s)
	for len(s) > 0 {
		m := attrRe.FindStringSubmatchIndex(s)
		if m == nil || m[0] != 0 {
			return nil, nil, fmt.Errorf("cannot parse attributes near %q", s)
		}
		g := func(n int) (string, bool) {
			if m[2*n] < 0 {
				return "", false
			}
			return s[m[2*n]:m[2*n+1]], true
		}
		if key, ok := g(1); ok {
			for n := 2; n <= 4; n++ {
				if v, ok := g(n); ok {
					attrs[key] = v
				}
			}
		} else if v, ok := g(5); ok {
			args = append(args, v)
		} else if v, ok := g(6); ok {
			args = append(args, v)
		}
		s = strings.TrimSpace(s[m[1]:])
	}
	return args, attrs, nil
}
