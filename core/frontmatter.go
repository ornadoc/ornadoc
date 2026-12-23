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

// groups are the group names; seo:, website: and card: are read as seo.x / website.x / card.x,
// and plugins: as plugins.<name>.<key>, each plugin's own settings.
var groups = map[string]bool{"theme": true, "pdf": true, "vars": true, "seo": true, "website": true, "card": true, "plugins": true}

// cardKeys are the card: keys, read by ::: pages for this page's card.
var cardKeys = map[string]string{"image": "picture on top", "icon": "emoji", "description": "text under the title"}

// pdfKeys maps pdf: keys to their flat names.
var pdfKeys = map[string]string{
	"size": "page-size", "margin": "margin",
	"header": "header", "header-left": "header-left", "header-right": "header-right",
	"footer": "footer", "footer-left": "footer-left", "footer-right": "footer-right",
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
		case grouped && groups[group]: // vars., seo., website.
			out[k] = v
		case k == "draft" && v != "true" && v != "false":
			return nil, fmt.Errorf("front matter draft: must be true or false, got %q", v)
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

// ExpandVars replaces each {{name}} in s with its variable; unknown names stay.
func ExpandVars(s string, meta map[string]string) string {
	return bracesRe.ReplaceAllStringFunc(s, func(m string) string {
		if v, ok := Var(meta, bracesRe.FindStringSubmatch(m)[1]); ok {
			return v
		}
		return m
	})
}

// Var returns the variable {{name}}: from vars:, else the title for {{title}}.
func Var(meta map[string]string, name string) (string, bool) {
	if v, ok := meta["vars."+name]; ok {
		return v, true
	}
	if name == "title" {
		v, ok := meta["title"]
		return v, ok
	}
	return "", false
}
