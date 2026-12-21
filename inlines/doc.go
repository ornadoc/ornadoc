// Package inlines holds the built-in inline elements, one file each:
// :badge[New]{success}, :kbd[Ctrl+C], :mark[text], :span[text]{color:red}.
// Each registers itself with core.RegisterInline in init. Labels are plain text.
package inlines

import (
	"html"

	"github.com/ornadoc/ornadoc/core"
)

// element renders <tag class style>label</tag>; extra classes come from the
// positional words in braces that the element allows (e.g. badge variants).
func element(tag, class string, words map[string]bool) func(*core.Context, *core.Block) (string, error) {
	return func(_ *core.Context, b *core.Block) (string, error) {
		style, err := b.Style()
		if err != nil {
			return "", err
		}
		cls := class
		for _, w := range b.Args {
			if !words[w] {
				return "", errUnknownWord(w, words)
			}
			cls += " " + w
		}
		// shortcut: labels are plain text (no **bold** inside), parse them as inline markdown if users ask.
		return `<` + tag + ` class="` + cls + `"` + style + `>` + html.EscapeString(b.Body) + `</` + tag + `>`, nil
	}
}
