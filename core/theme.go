package core

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Theme is a named set of CSS variables: page-bg, text, muted, accent,
// surface, surface-2, border, code-bg. Built-in themes live in the themes package.
type Theme struct {
	Vars map[string]string
	Dark bool // tells scripts (mermaid plugin) to use their dark look
	// Opposite holds the theme's other mode (dark colors for a light theme), shown
	// by ::: theme-toggle. Empty: the built-in "dark" or "light" theme's colors.
	Opposite map[string]string
}

var themes = map[string]Theme{}

// RegisterTheme adds or replaces a theme, selected with `theme: name`.
func RegisterTheme(name string, t Theme) { themes[name] = t }

// IsTheme reports whether a theme with this name is registered ("auto" counts).
func IsTheme(name string) bool { _, ok := themes[name]; return ok || name == "auto" }

// themeCSS returns the :root rules for a theme: its own mode, and its other mode
// under data-theme on <html> (set by ::: theme-toggle). "auto" is light, dark
// under the reader's system setting.
func themeCSS(name string) (css string, vars map[string]string, err error) {
	if name == "" {
		name = "light"
	}
	auto := name == "auto"
	if auto {
		name = "light"
	}
	t, ok := themes[name]
	if !ok {
		if name == "light" {
			return "", nil, nil // no themes registered: base CSS defaults
		}
		names := slices.Sorted(maps.Keys(themes))
		return "", nil, fmt.Errorf("unknown theme %q (themes: auto, %s)", name, strings.Join(names, ", "))
	}
	css = ":root" + varsRule(t.Vars, t.Dark)
	other, otherMode := t.Opposite, "dark"
	if t.Dark {
		otherMode = "light"
	}
	if len(other) == 0 {
		other = themes[otherMode].Vars
	}
	if len(other) > 0 {
		rule := varsRule(other, !t.Dark)
		css += ":root[data-theme=" + otherMode + "]" + rule
		if auto {
			css += "@media (prefers-color-scheme:dark){:root:not([data-theme=light])" + rule + "}"
		}
	}
	return css, t.Vars, nil
}

// varsRule is the {...} body that sets color-scheme and the theme variables.
func varsRule(vars map[string]string, dark bool) string {
	keys := slices.Sorted(maps.Keys(vars))
	scheme := "light"
	if dark {
		scheme = "dark"
	}
	var b strings.Builder
	b.WriteString("{color-scheme:" + scheme + ";")
	for _, k := range keys {
		b.WriteString("--" + k + ":" + vars[k] + ";")
	}
	b.WriteString("}")
	return b.String()
}

// ThemeColors returns a theme's color variables (page-bg, text, accent...),
// for outputs that are not CSS. "" and "auto" give the light theme.
func ThemeColors(name string) (map[string]string, error) {
	_, vars, err := themeCSS(name)
	return vars, err
}

// themeJS goes in <head> of `theme: auto` pages and pages with ::: theme-toggle,
// so the page paints in the right mode: it sets data-theme on <html> from the
// reader's saved choice, else mode ("light", "dark", or "" for the system
// setting, which it then follows).
func themeJS(mode string) string {
	return `<script>(function(){var d=document.documentElement,m=matchMedia("(prefers-color-scheme:dark)"),k="orna-theme",own="` + mode + `";
function set(){var t;try{t=localStorage.getItem(k)}catch(e){}d.setAttribute("data-theme",t==="dark"||t==="light"?t:own||(m.matches?"dark":"light"))}
set();if(!own)m.addEventListener("change",set);window.ornaSetTheme=function(t){try{localStorage.setItem(k,t)}catch(e){}set()}})()</script>
`
}
