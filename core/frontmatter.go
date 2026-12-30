package core

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
)

// Front matter groups: settings live under theme: and pdf:, your own
// variables under vars:, so a variable can have any name (even theme).
//
//	title: Q4 report
//	layout: slides
//	theme:
//	  name: ocean
//	  accent: "#0f766e"
//	pdf:
//	  size: A4
//	  footer-right: Page {page} of {pages}
//	vars:
//	  company: Acme
//
// normalize maps the groups to the flat names the renderer reads ("theme",
// "accent", "page-size"...) and keeps variables as "vars.name".

// rootKeys are the keys allowed outside a group.
var rootKeys = map[string]bool{"title": true, "layout": true, "permalink": true, "draft": true}

// groups are the group names; seo:, website:, card:, lint: and build: are read as seo.x / website.x / card.x / lint.x / build.x,
// and plugins: as plugins.<name>.<key>, each plugin's own settings.
var groups = map[string]bool{"theme": true, "pdf": true, "vars": true, "seo": true, "website": true, "card": true, "plugins": true, "lint": true, "build": true, "data": true, "calc": true}

// cardKeys are the card: keys, read by ::: pages for this page's card.
var cardKeys = map[string]string{"image": "picture on top", "icon": "emoji", "description": "text under the title"}

// pdfKeys maps pdf: keys to their flat names.
var pdfKeys = map[string]string{
	"size": "page-size", "margin": "margin",
	"header": "header", "header-left": "header-left", "header-right": "header-right",
	"footer": "footer", "footer-left": "footer-left", "footer-right": "footer-right",
}

// seoKeys are the seo: keys, about one page.
var seoKeys = map[string]string{
	"description": "summary in search results", "keywords": "keywords", "author": "who wrote it", "image": "link preview picture",
	"url": "the page's address", "lang": "language code", "robots": "such as noindex",
}

// websiteKeys are the website: keys, defaults for every page. url is for plugins such as sitemap.
var websiteKeys = map[string]string{
	"name": "the site's name", "favicon": "tab icon", "description": "seo: default", "keywords": "seo: default",
	"author": "seo: default", "image": "seo: default", "lang": "seo: default", "robots": "seo: default",
	"url": "the site's address", "noindex": "pages to keep out of search results", "clean-urls": "/about/ for /about.html",
}

// lintKeys are the lint: keys: whether what orna check finds is a warning or an error.
var lintKeys = map[string]string{"broken-links": "links to pages that are missing or drafts", "broken-anchors": "links to a missing heading or id"}

// buildKeys are the build: keys, read from the site's config: how orna builds and previews a website.
var buildKeys = map[string]string{
	"incremental-build": "render only the pages that changed",
	"asset-hash":        "?v= in the addresses of images, fonts, styles and scripts",
}

func normalize(meta map[string]string) (map[string]string, error) {
	out := make(map[string]string, len(meta))
	keys := slices.Sorted(maps.Keys(meta)) // the same error first on every run
	for _, k := range keys {
		v := meta[k]
		group, key, grouped := strings.Cut(k, ".")
		switch {
		case grouped && group == "theme":
			name, err := themeKey(key)
			if err != nil {
				return nil, err
			}
			out[name] = v
		case grouped && group == "pdf":
			name, ok := pdfKeys[key]
			if !ok {
				return nil, fmt.Errorf("front matter pdf: unknown key %s (%s)", key, keyList(pdfKeys))
			}
			out[name] = v
		case grouped && group == "card":
			if _, ok := cardKeys[key]; !ok {
				return nil, fmt.Errorf("front matter card: unknown key %s (%s)", key, keyList(cardKeys))
			}
			out[k] = v
		case grouped && group == "seo" && seoKeys[key] == "":
			return nil, fmt.Errorf("front matter seo: unknown key %s (%s)", key, keyList(seoKeys))
		case grouped && group == "website" && websiteKeys[key] == "":
			return nil, fmt.Errorf("front matter website: unknown key %s (%s)", key, keyList(websiteKeys))
		case grouped && group == "lint" && lintKeys[key] == "":
			return nil, fmt.Errorf("front matter lint: unknown key %s (%s)", key, keyList(lintKeys))
		case grouped && group == "lint" && v != "" && v != "warn" && v != "error":
			return nil, fmt.Errorf("front matter lint %s: must be warn or error, got %q", key, v)
		case grouped && group == "build" && buildKeys[key] == "":
			return nil, fmt.Errorf("front matter build: unknown key %s (%s)", key, keyList(buildKeys))
		case k == "build.asset-hash":
			if _, err := parseAssetHash(v); err != nil {
				return nil, err
			}
			out[k] = v
		case grouped && group == "build" && v != "" && v != "true" && v != "false":
			return nil, fmt.Errorf("front matter build %s: must be true or false, got %q", key, v)
		case grouped && (group == "data" || group == "calc"):
			if err := checkCalcKey(group, key); err != nil {
				return nil, err
			}
			out[k] = v
		case grouped && groups[group]: // vars., seo., website., plugins., lint., build.
			out[k] = v
		case k == "draft" && v != "true" && v != "false":
			return nil, fmt.Errorf("front matter draft: must be true or false, got %q", v)
		case k == "layout" && v != "" && v != "slides":
			return nil, fmt.Errorf("front matter layout: must be slides, got %q", v)
		case rootKeys[k]:
			out[k] = v
		case groups[k] && v == "": // a group's own line
		default:
			return nil, movedErr(k, v)
		}
	}
	return out, nil
}

// themeKey maps a theme: key to its flat name: name, the page's CSS settings, or --variables.
func themeKey(key string) (string, error) {
	switch {
	case key == "name":
		return "theme", nil
	case pageVars[key] != "" || strings.HasPrefix(key, "--"):
		return key, nil
	}
	return "", fmt.Errorf("front matter theme: unknown key %s (name, %s, or a --variable)", key, keyList(pageVars))
}

// movedErr says where a root key belongs now.
func movedErr(k, v string) error {
	switch {
	case k == "theme":
		return fmt.Errorf("front matter theme: is a group now, write it as\ntheme:\n  name: %s", v)
	case pageVars[k] != "" || strings.HasPrefix(k, "--"):
		return fmt.Errorf("front matter %s: move it under theme:", k)
	case k == "page-size":
		return fmt.Errorf("front matter page-size: move it under pdf: as size:")
	case pdfKeys[k] != "":
		return fmt.Errorf("front matter %s: move it under pdf:", k)
	}
	return fmt.Errorf("front matter %s: put your own variables under vars:", k)
}

func keyList(m map[string]string) string {
	keys := slices.Sorted(maps.Keys(m))
	return strings.Join(keys, ", ")
}

// bracesRe matches a {{name}} variable.
var bracesRe = regexp.MustCompile(`\{\{\s*([A-Za-z][\w-]*)\s*\}\}`)

// ExpandVars replaces each {{name}} in s with its variable; unknown names stay,
// and so do those that would add more than maxTemplateOutput.
func ExpandVars(s string, meta map[string]string) string {
	size := 0
	return bracesRe.ReplaceAllStringFunc(s, func(m string) string {
		if v, ok := Var(meta, bracesRe.FindStringSubmatch(m)[1]); ok && size+len(v) <= maxTemplateOutput {
			size += len(v)
			return v
		}
		return m
	})
}

// Var returns the variable {{name}}: from vars:, else the title for {{title}}.
func Var(meta map[string]string, name string) (string, bool) {
	if v, ok := meta["vars."+strings.ToLower(name)]; ok { // SplitFrontMatter lowercases keys
		return v, true
	}
	if name == "title" {
		v, ok := meta["title"]
		return v, ok
	}
	return "", false
}
