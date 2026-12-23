package inlines

import (
	"fmt"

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
			out, ok, err := ctx.Emoji(b.Body)
			if err != nil {
				return "", err
			}
			if !ok {
				return "", fmt.Errorf("unknown icon %q (use an emoji name, e.g. rocket, star, warning)", b.Body)
			}
			return `<i class="orna-icon"` + style + `>` + out + `</i>`, nil
		}})
}
