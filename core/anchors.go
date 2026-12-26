package core

import (
	"html"
	"net/url"
	"strconv"
	"strings"
)

// PageLink is a link as written ("b.orna#setup") and the source path of the page it opens.
type PageLink struct{ Link, Page string }

// pageAnchors returns the ids in a rendered page body, and the page's own.
func pageAnchors(body, page string) map[string]bool {
	ids := map[string]bool{PageID(page): true}
	for id := range attrValues(body, ` id="`) {
		ids[id] = true
	}
	return ids
}

// missingAnchors returns the links in body to a place on the page that is not there.
func missingAnchors(body string, r *Result) []string {
	var missing []string
	seen := map[string]bool{}
	for id := range attrValues(body, `href="#`) {
		if seen[id] {
			continue
		}
		seen[id] = true
		if link := "#" + id; !r.HasAnchor(link) {
			missing = append(missing, link)
		}
	}
	return missing
}

// attrValues yields what follows each prefix, up to the closing quote. Only
// tags match: quotes in text are escaped.
func attrValues(s, prefix string) func(yield func(string) bool) {
	return func(yield func(string) bool) {
		for {
			_, rest, ok := strings.Cut(s, prefix)
			if !ok {
				return
			}
			v, rest, _ := strings.Cut(rest, `"`)
			if !yield(html.UnescapeString(v)) {
				return
			}
			s = rest
		}
	}
}

// HasAnchor reports whether the #anchor of link is a place on this page: an
// id, the top of the page or, in a deck, a slide number.
func (r *Result) HasAnchor(link string) bool {
	_, id, _ := strings.Cut(link, "#")
	id, _, _ = strings.Cut(id, ":~:") // a text to highlight, found by the browser
	if id == "" || strings.EqualFold(id, "top") || r.anchors[id] {
		return true
	}
	if n, err := strconv.Atoi(id); err == nil && n > 0 && r.Meta["layout"] == "slides" {
		return true // a number after the last slide opens the last one
	}
	decoded, err := url.PathUnescape(id)
	return err == nil && r.anchors[decoded]
}
