package core

import (
	"maps"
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
func hookHead(o Options) (string, error) {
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
	return rewriteLinks(b.String(), o, func(string, string) {}), nil
}
