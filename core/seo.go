package core

import (
	"cmp"
	"fmt"
	"html"
	"path"
	"regexp"
	"strings"
)

// langTagRe is a BCP 47 language tag such as en, de or pt-BR.
var langTagRe = regexp.MustCompile(`^[A-Za-z]{2,3}(-[A-Za-z0-9]{2,8})*$`)

// seoHead turns the front matter seo: group (seo.description, ...) into
// <meta> and <link> tags for search engines and link previews. Missing seo
// keys fall back to the website: group, usually set once in .ornarc; url
// does not, since every page has its own. It returns the tags, the page
// language and the favicon path (made relative to the site root in wrap).
// pagePath (Options.Page) is matched against website.noindex.
func seoHead(meta map[string]string, pagePath string) (head, lang, favicon string, err error) {
	get := func(k string) string {
		if k == "url" {
			return meta["seo.url"]
		}
		return cmp.Or(meta["seo."+k], meta["website."+k])
	}
	lang = cmp.Or(get("lang"), "en")
	if !langTagRe.MatchString(lang) {
		return "", "", "", fmt.Errorf("front matter seo.lang: %q (use a language code like en, de or pt-BR)", lang)
	}
	noindex, err := matchNoindex(meta["website.noindex"], pagePath)
	if err != nil {
		return "", "", "", err
	}
	robots := get("robots")
	if noindex && meta["seo.robots"] == "" { // the page's own seo: robots wins
		robots = "noindex"
	}
	favicon = meta["website.favicon"]
	for k, v := range map[string]string{"seo.image": get("image"), "seo.url": get("url"), "website.favicon": favicon} {
		if v != "" {
			if err := SafeLink(v, false); err != nil {
				return "", "", "", fmt.Errorf("front matter %s: %w", k, err)
			}
		}
	}
	var b strings.Builder
	tag := func(attr, name, v string) {
		if v != "" {
			fmt.Fprintf(&b, "<meta %s=\"%s\" content=\"%s\">\n", attr, name, html.EscapeString(v))
		}
	}
	for _, k := range []string{"description", "keywords", "author"} {
		tag("name", k, get(k))
	}
	tag("name", "robots", robots)
	if u := get("url"); u != "" {
		fmt.Fprintf(&b, "<link rel=\"canonical\" href=\"%s\">\n", html.EscapeString(u))
	}
	tag("property", "og:type", "website")
	tag("property", "og:site_name", meta["website.name"])
	tag("property", "og:title", meta["title"])
	tag("property", "og:description", get("description"))
	tag("property", "og:image", get("image"))
	tag("property", "og:url", get("url"))
	if get("image") != "" {
		tag("name", "twitter:card", "summary_large_image")
	}
	return b.String(), lang, favicon, nil
}

// matchNoindex reports whether page (a path from the site root, like
// examples/demo.orna) is in website.noindex: a comma-separated list of
// folders ending in / (examples/), pages, or patterns (drafts/*.orna).
func matchNoindex(list, page string) (bool, error) {
	found := false
	for p := range strings.SplitSeq(list, ",") {
		p = strings.TrimPrefix(strings.TrimSpace(p), "/")
		if p == "" {
			continue
		}
		ok, err := path.Match(p, page)
		if err != nil {
			return false, fmt.Errorf("website.noindex: bad pattern %q", p)
		}
		if ok || strings.HasSuffix(p, "/") && strings.HasPrefix(page, p) {
			found = true
		}
	}
	return found, nil
}

// faviconLink is the <link rel="icon"> tag; in a site, /root paths are made
// relative to the page, like links in the body.
func faviconLink(favicon string, site bool, root string) string {
	if favicon == "" {
		return ""
	}
	if site && strings.HasPrefix(favicon, "/") {
		favicon = cmp.Or(root, "./") + strings.TrimPrefix(favicon, "/")
	}
	return `<link rel="icon" href="` + html.EscapeString(favicon) + `">` + "\n"
}
