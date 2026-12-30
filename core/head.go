package core

import (
	"maps"
	"regexp"
	"slices"
	"strings"
)

// HeadHook returns HTML for the <head> of every website page, given the
// site's config file ("" for none) and its top folder. Hooks run for website
// pages only (orna build <folder> and its preview), not single documents or PDFs.
type HeadHook func(config, root string) (string, error)

var headHooks = map[string]HeadHook{}

// RegisterHeadHook adds or replaces the hook of this name, the extension point
// for page-wide tags such as analytics. Hooks run in the order of their names.
func RegisterHeadHook(name string, h HeadHook) { headHooks[name] = h }

// hookHead returns the hooks' HTML for this page, with its links rewritten
// like the page's own: "/about.orna" becomes the page's relative link to about.
func hookHead(o Options, deps *Deps) (string, error) {
	if !o.Site || len(headHooks) == 0 {
		return "", nil
	}
	config := ConfigPath(o.Config, o.Dir)
	names := slices.Sorted(maps.Keys(headHooks))
	var b strings.Builder
	for _, n := range names {
		s, err := headHooks[n](config, o.Root)
		if err != nil {
			return "", err
		}
		b.WriteString(s)
	}
	var out strings.Builder
	head, last := b.String(), 0
	rewrite := func(s string) {
		out.WriteString(hashLinks(rewriteLinks(s, o, &Deps{}, func(string, string) {}), o, deps))
	}
	for _, m := range scriptRe.FindAllStringSubmatchIndex(head, -1) {
		rewrite(head[last:m[2]])
		out.WriteString(head[m[2]:m[3]])
		last = m[3]
	}
	rewrite(head[last:])
	return out.String(), nil
}

// scriptRe finds the code of <script> tags, in which an href="..." is not a link.
var scriptRe = regexp.MustCompile(`(?is)<script\b[^>]*>(.*?)</script`)
