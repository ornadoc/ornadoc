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

// maxDepth limits blocks inside blocks: each level is read again by those around it.
const maxDepth = 100

// render walks the source line by line, sending plain runs to goldmark and
// directive blocks to their handlers. firstLine is used for error messages.
func (c *Context) render(src string, firstLine int) (string, error) {
	if c.depth++; c.depth > maxDepth {
		return "", fmt.Errorf("blocks nested deeper than %d", maxDepth)
	}
	defer func() { c.depth-- }()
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
			end := BlockEnd(lines, i+1)
			if end == len(lines) {
				return "", fmt.Errorf("line %d: block %q: missing closing :::", lineNo, m[1])
			}
			b.Body = strings.Join(lines[i+1:end], "\n")
			i = end
		}
		if err := flush(); err != nil {
			return "", err
		}
		html, err := c.renderBlock(d, b, "::"+m[1])
		if err != nil {
			return "", err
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
	end := FenceEnd(lines, i+1, m[1])
	if end == len(lines) {
		return 0, "", fmt.Errorf("line %d: %s: missing closing %s", lineNo, m[2], m[1])
	}
	args, attrs, err := ParseAttrs(m[3])
	if err != nil {
		return 0, "", fmt.Errorf("line %d: %w", lineNo, err)
	}
	b := &Block{Name: m[2], Args: args, Attrs: attrs, Line: lineNo, opts: d.Options,
		Body: strings.Join(lines[i+1:end], "\n")}
	html, err := c.renderBlock(d, b, "``"+strings.ToLower(m[2]))
	return end, html, err
}

// renderBlock renders a parsed block or fence with its directive; asset is its key for Use.
func (c *Context) renderBlock(d Directive, b *Block, asset string) (string, error) {
	var html string
	id, err := takeID(b)
	var classes []string
	if err == nil {
		classes, err = takeClasses(b)
	}
	if err == nil {
		c.Use(asset)
		html, err = d.Render(c, b)
	}
	if err == nil {
		html, err = c.markBlock(b, id, classes, html)
	}
	if err != nil {
		return "", fmt.Errorf("line %d: %s: %w", b.Line, b.Name, err)
	}
	return html, nil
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

// BlockOpen reads a line that opens a ::: block: its name and the attributes after it.
func BlockOpen(line string) (name, attrs string, ok bool) {
	if lead(line) != ':' {
		return "", "", false
	}
	m := openRe.FindStringSubmatch(line)
	if m == nil {
		return "", "", false
	}
	return m[1], m[2], true
}

// IsBlockClose reports whether a line is the ::: that closes a block.
func IsBlockClose(line string) bool { return lead(line) == ':' && closeRe.MatchString(line) }

// blockDepth is how many ::: blocks are open after a line outside code, given
// how many were before it. A ::: that closes nothing is text.
func blockDepth(line string, depth int) int {
	if name, _, ok := BlockOpen(line); ok && !directives[name].Void {
		return depth + 1
	}
	if IsBlockClose(line) {
		return max(depth-1, 0)
	}
	return depth
}

// BlockEnd returns the index of the ::: line that closes the block opened
// before lines[start], or len(lines) if there is none.
func BlockEnd(lines []string, start int) int {
	depth, inFence := 1, ""
	for j := start; j < len(lines); j++ {
		if inFence = Fence(lines[j], inFence); inFence != "" {
			continue
		}
		if depth = blockDepth(lines[j], depth); depth == 0 {
			return j
		}
	}
	return len(lines)
}

// FenceEnd returns the index of the line that closes the code fence opened with
// marker before lines[start], or len(lines) if there is none.
func FenceEnd(lines []string, start int, marker string) int {
	for j := start; j < len(lines); j++ {
		if Fence(lines[j], marker) == "" {
			return j
		}
	}
	return len(lines)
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
