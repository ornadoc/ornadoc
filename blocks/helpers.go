package blocks

import (
	"github.com/ornadoc/ornadoc/core"
)

// Shared helpers for the block files in this package.

// container returns a Render func that wraps the body in a styled div.
func container(class string) func(*core.Context, *core.Block) (string, error) {
	return func(ctx *core.Context, b *core.Block) (string, error) { return wrapDiv(ctx, b, class) }
}

// wrapDiv renders <div class style><title?>body</div>.
func wrapDiv(ctx *core.Context, b *core.Block, class string) (string, error) {
	style, err := b.Style()
	if err != nil {
		return "", err
	}
	inner, err := ctx.Inner(b)
	if err != nil {
		return "", err
	}
	title := ""
	if t := b.Attrs["title"]; t != "" {
		if t, err = ctx.Inline(t); err != nil {
			return "", err
		}
		title = `<div class="orna-title">` + t + `</div>`
	}
	return `<div class="` + class + `"` + style + `>` + title + inner + `</div>`, nil
}
