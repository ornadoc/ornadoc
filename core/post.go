package core

import (
	"cmp"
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
	tocRe = regexp.MustCompile(`<nav( id="[\w-]+")?( style="[^"]*")? class="orna-toc( [^"]*)?" data-depth="([1-6])" data-title="([^"]*)"></nav>`)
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

// scrollTables puts the tables written by goldmark ("<table>\n") in a frame
// that scrolls when they are wide, so that the page does not. The ones fences
// build have their own. A regexp takes a sixth of the time of a long page.
func scrollTables(s string) string {
	var b strings.Builder
	for {
		before, rest, ok := strings.Cut(s, "<table>\n")
		rows, after, closed := strings.Cut(rest, "</table>\n")
		if !ok || !closed {
			b.WriteString(s)
			return b.String()
		}
		for _, part := range []string{before, `<div class="orna-wide"><table>` + "\n", rows, "</table>\n</div>"} {
			b.WriteString(part)
		}
		s = after
	}
}

// postProcess makes heading ids unique (markdown is rendered per segment, so
// two "Overview" headings would collide), fills tables of contents and, in
// site mode, rewrites links. It fails a page that spent more than its budget.
func postProcess(out string, c *Context) (string, error) {
	// Each pass copies the page, so skip the ones with nothing to do.
	if strings.Contains(out, "<table>\n") {
		out = scrollTables(out)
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
	if strings.Contains(out, `class="orna-toc`) {
		out = replaceSubmatches(tocRe, out, func(m []string) string {
			if c.work.spend() != nil {
				return ""
			}
			depth, _ := strconv.Atoi(m[4])
			toc := buildTOC(hs, depth, m[5])
			_ = c.work.spend(toc)
			toc = strings.Replace(toc, `class="orna-toc`, `class="orna-toc`+m[3], 1)
			return strings.Replace(toc, "<nav", "<nav"+m[1]+m[2], 1)
		})
	}
	if c.opts.Dir != "" && strings.Contains(out, `src="`) {
		c.noImage = missingFiles(out, c.opts, &c.deps)
	}
	if c.opts.Site {
		out = rewriteImages(out, c.opts, &c.deps)
		out = rewriteLinks(out, c.opts, &c.deps, func(link, page string) {
			switch {
			case page == "" && !slices.Contains(c.missing, link):
				c.missing = append(c.missing, link)
			case page != "" && !slices.Contains(c.linked, page):
				c.linked = append(c.linked, page)
			}
			if page != "" && strings.Contains(link, "#") {
				c.anchored = append(c.anchored, PageLink{link, page})
			}
		})
		out = hashLinks(out, c.opts, &c.deps)
	}
	return out, c.work.spend()
}

// missingFiles returns the src="..." files of a page that do not exist in
// o.Root. os.Root also refuses the ones outside it, symlinks included.
func missingFiles(out string, o Options, deps *Deps) []string {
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
		_, err := root.Stat(file)
		deps.image(file, err == nil)
		if err != nil && !slices.Contains(missing, name) {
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
func rewriteLinks(out string, o Options, deps *Deps, linked func(link, page string)) string {
	return eachLink(out, func(attr, v string) string {
		u := html.UnescapeString(v) // "a&amp;b.md" is the page a&b.md, and &#39; has no #anchor
		p, tail := u, ""            // tail is the ?query and #anchor
		if i := strings.IndexAny(u, "?#"); i >= 0 {
			p, tail = u[:i], u[i:]
		}
		if p == "" {
			return v
		}
		target := p
		if t, err := url.PathUnescape(p); err == nil {
			target = t
		}
		if strings.HasPrefix(target, "/") {
			target = target[1:]
		} else {
			target = path.Join(path.Dir(o.Page), target)
		}
		p = rebase(p, o)
		if attr == "href" {
			if strings.HasSuffix(p, "/") {
				target = path.Join(target, "index")
			}
			var page string
			var ok bool
			if p, page, ok = pageLink(p, path.Clean(target), siteRoot(o), o.Pages, deps); !ok || page != "" {
				linked(u, page)
			}
		}
		if p+tail == u {
			return v
		}
		return html.EscapeString(p + tail)
	})
}

// siteRoot is the prefix of root links. Never "": "/javascript:x" on a
// top-level page must not become "javascript:x".
func siteRoot(o Options) string { return cmp.Or(o.SiteRoot, "./") }

// rebase makes a "/x" or relative address written in page o.Page work from
// the address the page is published at.
func rebase(p string, o Options) string {
	if strings.HasPrefix(p, "/") {
		return siteRoot(o) + p[1:]
	}
	dir := path.Dir(o.Page)
	if url, ok := o.Pages[o.Page]; !ok || path.Dir(url+"x") == dir {
		return p
	}
	if dir != "." {
		p = escapePath(dir) + "/" + p
	}
	return siteRoot(o) + p
}

// rebaseImage is rebase for a background image; web addresses stay.
func rebaseImage(u string, o Options) string {
	if !linkValueRe.MatchString(u + `"`) {
		return u
	}
	return rebase(u, o)
}

// escapePath escapes a file path for use in a URL: "C#.html" -> "C%23.html".
func escapePath(p string) string { return (&url.URL{Path: p}).EscapedPath() }

var (
	// styleAttrRe matches tags only: quotes in text are escaped.
	styleAttrRe = regexp.MustCompile(`style="[^"]*"`)
	styleURLRe  = regexp.MustCompile(`url\(&#34;(.*?)&#34;\)`)
)

// rewriteImages is rewriteLinks and hashLinks for the background-image of blocks.
func rewriteImages(out string, o Options, deps *Deps) string {
	if !strings.Contains(out, "background-image:url(") {
		return out
	}
	return styleAttrRe.ReplaceAllStringFunc(out, func(style string) string {
		return replaceSubmatches(styleURLRe, style, func(m []string) string {
			u := hashURL(rebaseImage(html.UnescapeString(m[1]), o), o, deps)
			return "url(&#34;" + html.EscapeString(u) + "&#34;)"
		})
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
func pageLink(p, target, root string, pages map[string]string, deps *Deps) (link, page string, ok bool) {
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
		deps.page(key, pages)
		if found {
			page = key
		}
		// A page at its plain .html URL keeps the link as written (relative).
		if found && url != key[:len(key)-len(ext)]+".html" {
			return root + escapePath(url), page, true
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
