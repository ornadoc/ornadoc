package core

import (
	"fmt"
	"html"
	"maps"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var (
	headingRe = regexp.MustCompile(`(?s)<h([1-6]) id="([^"]*)">(.*?)</h[1-6]>`)
	tagRe     = regexp.MustCompile(`<[^>]+>`)
	// tocRe matches TOC's placeholder, filled with the table of contents after rendering.
	// Documents cannot produce it: their raw HTML is escaped.
	tocRe = regexp.MustCompile(`<nav( id="[\w-]+")?( style="[^"]*")? class="orna-toc" data-depth="([1-6])" data-title="([^"]*)"></nav>`)
	// linkValueRe is a link value rewritten in site mode, up to its closing
	// quote: "/docs/x.md#a" or "x.orna" (no scheme, no in-page "#a" link).
	linkValueRe = regexp.MustCompile(`^(?:/[^/"][^"]*|/|[^":#/][^":]*)"`)
)

// TOC returns the placeholder the toc block emits; postProcess fills it.
func TOC(depth int, title string) string {
	return fmt.Sprintf(`<nav class="orna-toc" data-depth="%d" data-title="%s"></nav>`, depth, html.EscapeString(title))
}

type heading struct {
	level    int
	id, text string
}

// mdTableRe matches tables written by goldmark ("<table>\n"), not the ones
// fences build, which have their own scrolling frame.
var mdTableRe = regexp.MustCompile(`(?s)<table>\n.*?</table>\n`)

// postProcess makes heading ids unique (markdown is rendered per segment, so
// two "Overview" headings would collide), fills tables of contents and, in
// site mode, rewrites links.
func postProcess(out string, c *Context) string {
	// Each pass copies the page, so skip the ones with nothing to do.
	if strings.Contains(out, "<table>\n") {
		out = mdTableRe.ReplaceAllString(out, `<div class="orna-wide">$0</div>`) // wide tables scroll, not the page
	}
	seen := map[string]bool{PageID(c.opts.Page): true} // a heading must not take the page's id
	maps.Copy(seen, c.ids)                             // nor an id: set on a block
	var hs []heading
	out = replaceSubmatches(headingRe, out, func(m []string) string {
		id := m[2]
		for n := 1; seen[id]; n++ {
			id = m[2] + "-" + strconv.Itoa(n)
		}
		seen[id] = true
		level, _ := strconv.Atoi(m[1])
		hs = append(hs, heading{level, id, strings.TrimSpace(html.UnescapeString(tagRe.ReplaceAllString(m[3], "")))})
		return "<h" + m[1] + ` id="` + id + `">` + m[3] + "</h" + m[1] + ">"
	})
	if strings.Contains(out, `class="orna-toc"`) {
		out = replaceSubmatches(tocRe, out, func(m []string) string {
			depth, _ := strconv.Atoi(m[3])
			return strings.Replace(buildTOC(hs, depth, m[4]), "<nav", "<nav"+m[1]+m[2], 1)
		})
	}
	if c.opts.Dir != "" && strings.Contains(out, `src="`) {
		c.noImage = missingFiles(out, c.opts)
	}
	if c.opts.Site {
		out = rewriteLinks(out, c.opts, func(link, page string) {
			switch {
			case page == "" && !slices.Contains(c.missing, link):
				c.missing = append(c.missing, link)
			case page != "" && !slices.Contains(c.linked, page):
				c.linked = append(c.linked, page)
			}
		})
	}
	return out
}

// missingFiles returns the src="..." files of a page that do not exist in
// o.Root. os.Root also refuses the ones outside it, symlinks included.
func missingFiles(out string, o Options) []string {
	root, err := os.OpenRoot(o.Root)
	if err != nil {
		return nil // the document came from elsewhere: nothing to compare with
	}
	defer root.Close()
	dir, err := filepath.Rel(o.Root, o.Dir)
	if err != nil {
		return nil
	}
	var missing []string
	eachLink(out, func(attr, u string) string {
		if attr != "src" {
			return u
		}
		name := html.UnescapeString(u)
		p, _, _ := strings.Cut(name, "?")
		p, _, _ = strings.Cut(p, "#")
		if f, err := url.PathUnescape(p); err == nil {
			p = f
		}
		file := filepath.Join(dir, filepath.FromSlash(p))
		if strings.HasPrefix(p, "/") {
			file = filepath.FromSlash(strings.TrimPrefix(path.Clean(p), "/"))
		}
		if _, err := root.Stat(file); err != nil && !slices.Contains(missing, name) {
			missing = append(missing, name)
		}
		return u
	})
	return missing
}

// replaceSubmatches is ReplaceAllStringFunc that hands fn the submatches of
// each match (m[0] the match), found in one pass instead of matching each hit
// again; s comes back as is, not copied, when nothing matches.
// Only for regexps that cannot match the empty string.
func replaceSubmatches(re *regexp.Regexp, s string, fn func(m []string) string) string {
	locs := re.FindAllStringSubmatchIndex(s, -1)
	if locs == nil {
		return s
	}
	var b strings.Builder
	b.Grow(len(s) + len(s)/16)
	m := make([]string, re.NumSubexp()+1)
	last := 0
	for _, loc := range locs {
		for g := range m {
			m[g] = ""
			if loc[2*g] >= 0 {
				m[g] = s[loc[2*g]:loc[2*g+1]]
			}
		}
		b.WriteString(s[last:loc[0]])
		b.WriteString(fn(m))
		last = loc[1]
	}
	b.WriteString(s[last:])
	return b.String()
}

func buildTOC(hs []heading, depth int, title string) string {
	var b strings.Builder
	b.WriteString(`<nav class="orna-toc">`)
	if title != "" {
		b.WriteString(`<div class="orna-toc-title">` + title + `</div>`) // already escaped
	}
	b.WriteString(`<ul>`)
	for _, h := range hs {
		if h.level < 2 || h.level > depth {
			continue
		}
		fmt.Fprintf(&b, `<li class="orna-toc-%d"><a href="#%s">%s</a></li>`, h.level, h.id, html.EscapeString(h.text))
	}
	b.WriteString(`</ul></nav>`)
	return b.String()
}

// rewriteLinks maps links to .orna/.md pages to their URLs (o.Pages, else
// .html) and makes root links ("/docs/") relative to the page, so the site
// works from any folder or file://. A page written outside its source folder
// (clean URLs, permalink) gets its relative links re-based on the site root.
// linked is called with each link to a page and that page's source path, "" if
// the site does not have it.
func rewriteLinks(out string, o Options, linked func(link, page string)) string {
	root := o.SiteRoot
	if root == "" {
		root = "./" // "/javascript:x" on a top-level page must not become "javascript:x"
	}
	dir := path.Dir(o.Page)
	base := "" // prefix for relative links
	if url, ok := o.Pages[o.Page]; ok && path.Dir(url+"x") != dir {
		base = root
		if dir != "." {
			base += dir + "/"
		}
	}
	return eachLink(out, func(attr, u string) string {
		p, tail := u, "" // tail is the ?query and #anchor
		if i := strings.IndexAny(u, "?#"); i >= 0 {
			p, tail = u[:i], u[i:]
		}
		if p == "" {
			return u
		}
		target := path.Join(dir, p)
		if strings.HasPrefix(p, "/") {
			p, target = root+p[1:], p[1:]
		} else {
			p = base + p
		}
		if attr == "href" {
			if t, err := url.PathUnescape(target); err == nil {
				target = t
			}
			if strings.HasSuffix(p, "/") {
				target = path.Join(target, "index")
			}
			var page string
			var ok bool
			if p, page, ok = pageLink(p, path.Clean(target), root, o.Pages); !ok || page != "" {
				linked(html.UnescapeString(u), page)
			}
		}
		return p + tail
	})
}

// eachLink replaces the value of every href="..." and src="..." that
// linkValueRe accepts with fn(attr, value). It finds them with string scans:
// a regexp without a literal prefix would walk every byte of the page.
func eachLink(s string, fn func(attr, u string) string) string {
	var b strings.Builder
	last := 0 // s[last:] is not written yet
	for i := 0; ; {
		j := strings.Index(s[i:], `="`)
		if j < 0 {
			break
		}
		eq := i + j
		i = eq + 2 // the value starts here
		attr := ""
		switch {
		case strings.HasSuffix(s[:eq], "href"):
			attr = "href"
		case strings.HasSuffix(s[:eq], "src"):
			attr = "src"
		default:
			continue
		}
		m := linkValueRe.FindStringIndex(s[i:])
		if m == nil {
			continue
		}
		end := i + m[1] - 1 // the closing quote
		b.WriteString(s[last:i])
		b.WriteString(fn(attr, s[i:end]))
		last, i = end, end
	}
	if last == 0 {
		return s
	}
	b.WriteString(s[last:])
	return b.String()
}

// pageLink maps the link p, whose source path is target ("docs/index" for a
// folder link), to the page's URL. page is its source path, if it is in pages;
// ok is false for a link to a page that is not.
func pageLink(p, target, root string, pages map[string]string) (link, page string, ok bool) {
	folder := strings.HasSuffix(p, "/")
	for _, ext := range []string{".orna", ".md"} {
		if !folder && !strings.EqualFold(path.Ext(p), ext) {
			continue
		}
		key := target
		if folder {
			key += ext
		}
		url, found := pages[key]
		if found {
			page = key
		}
		// A page at its plain .html URL keeps the link as written (relative).
		if found && url != key[:len(key)-len(ext)]+".html" {
			return root + url, page, true
		}
		if !folder {
			return p[:len(p)-len(ext)] + ".html", page, found || pages == nil
		}
		if found {
			break
		}
	}
	if folder {
		return p + "index.html", page, true
	}
	return p, "", true
}
