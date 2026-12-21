package inlines

import (
	"fmt"
	"html"

	"github.com/ornadoc/ornadoc/core"
)

// :icon[rocket]  same as the emoji shortcode :rocket:, sized like text.
// shortcut: icons are emoji (goldmark-emoji names), add an SVG icon set if users need monochrome icons.
func init() {
	core.RegisterInline("icon", core.Directive{
		CSS: `.orna-icon{font-style:normal}`,
		Render: func(ctx *core.Context, b *core.Block) (string, error) {
			style, err := b.Style()
			if err != nil {
				return "", err
			}
			out, err := ctx.Markdown(":" + b.Body + ":")
			if err != nil {
				return "", err
			}
			out = trimP(out)
			if out == ":"+html.EscapeString(b.Body)+":" {
				return "", fmt.Errorf("unknown icon %q (use an emoji name, e.g. rocket, star, warning)", b.Body)
			}
			return `<i class="orna-icon"` + style + `>` + out + `</i>`, nil
		}})
}

func trimP(s string) string {
	const open, closeTag = "<p>", "</p>\n"
	if len(s) >= len(open)+len(closeTag) && s[:len(open)] == open && s[len(s)-len(closeTag):] == closeTag {
		return s[len(open) : len(s)-len(closeTag)]
	}
	return s
}
