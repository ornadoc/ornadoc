package core

import (
	"fmt"
	"html"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// Property converts one attribute value into CSS declarations ("prop:value").
// Built-in properties live in the props package, one file per group.
type Property func(value string) (string, error)

var properties = map[string]Property{}

// RegisterProperty adds or replaces a CSS-like attribute. This is the
// extension point for styling: `::: card my-prop:value`.
func RegisterProperty(name string, p Property) { properties[name] = p }

// Plain returns a Property that passes a validated value through as name:value.
func Plain(name string) Property {
	return func(v string) (string, error) {
		v, err := CSSValue(v)
		return name + ":" + v, err
	}
}

// RegisterPlain registers several pass-through properties at once.
func RegisterPlain(names ...string) {
	for _, n := range names {
		RegisterProperty(n, Plain(n))
	}
}

// ImageURL accepts `hero.jpg`, `url(hero.jpg)` or `url("hero.jpg")`.
func ImageURL(v string) (string, error) { return CSSURL(ImagePath(v)) }

// ImagePath is the address in a value ImageURL accepts.
func ImagePath(v string) string {
	v = strings.TrimSpace(v)
	if strings.HasPrefix(strings.ToLower(v), "url(") && strings.HasSuffix(v, ")") {
		v = strings.Trim(v[4:len(v)-1], `"' `)
	}
	return v
}

// Style builds a validated style="" attribute from attrs, skipping the block's
// own options. Unknown properties are an error so typos don't fail silently.
func Style(attrs map[string]string, options ...string) (string, error) {
	skip := map[string]bool{}
	for _, o := range options {
		skip[o] = true
	}
	keys := make([]string, 0, len(attrs))
	for k := range attrs {
		if !skip[k] {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		prop, ok := properties[k]
		if !ok {
			return "", fmt.Errorf("unknown property %q", k)
		}
		decl, err := prop(attrs[k])
		if err != nil {
			return "", fmt.Errorf("%s: %w", k, err)
		}
		parts = append(parts, decl)
	}
	if len(parts) == 0 {
		return "", nil
	}
	return ` style="` + html.EscapeString(strings.Join(parts, ";")) + `"`, nil
}

// cssSafe allows colors, gradients, lengths and font lists, but nothing that
// can break out of a style attribute or declaration (; { } < > " \ :).
var cssSafe = regexp.MustCompile(`^[#A-Za-z0-9 ,.%()'\-+/]*$`)

// CSSValue validates a user-supplied CSS value (color, gradient, length, font).
func CSSValue(v string) (string, error) {
	v = strings.TrimSpace(v)
	lower := strings.ToLower(v)
	if !cssSafe.MatchString(v) || strings.Contains(lower, "url(") || strings.Contains(lower, "expression") || !balanced(v) {
		return "", fmt.Errorf("unsafe CSS value %q", v)
	}
	return v, nil
}

// balanced reports whether every ( and ' in v is closed: an open one would
// swallow the rules that follow it in the stylesheet.
func balanced(v string) bool {
	depth, quoted := 0, false
	for _, r := range v {
		switch {
		case r == '\'':
			quoted = !quoted
		case quoted:
		case r == '(':
			depth++
		case r == ')':
			if depth--; depth < 0 {
				return false
			}
		}
	}
	return depth == 0 && !quoted
}

// CSSURL turns an image path or http(s) URL into a safe url("...") value.
func CSSURL(v string) (string, error) {
	v = strings.TrimSpace(v)
	lower := strings.ToLower(v)
	// A line end would end the string in CSS, and let what follows add rules.
	if strings.ContainsAny(v, "\"'()\\<>") || strings.ContainsFunc(v, unicode.IsControl) || (strings.Contains(lower, ":") &&
		!strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://")) {
		return "", fmt.Errorf("unsafe image URL %q", v)
	}
	return `url("` + v + `")`, nil
}

// SafeLink checks a link or image path from a document: relative paths,
// /root paths and http(s) are allowed (mailto and tel too, when mail is true).
// javascript:, data: and other schemes are rejected.
func SafeLink(u string, mail bool) error {
	switch scheme(u) {
	case "", "http", "https":
		return nil
	case "mailto", "tel":
		if mail {
			return nil
		}
	}
	return fmt.Errorf("unsafe link %q", u)
}
