package blocks

import (
	"fmt"
	"slices"
	"strings"

	"github.com/ornadoc/ornadoc/core"
)

// Shared helpers for the block files in this package.

// container returns a Render func that wraps the body in a styled div.
func container(class string) func(*core.Context, *core.Block) (string, error) {
	return func(ctx *core.Context, b *core.Block) (string, error) {
		if err := onlyWords(b.Args); err != nil {
			return "", err
		}
		return wrapDiv(ctx, b, class)
	}
}

// onlyWords refuses words a block does not know, so typos don't fail silently.
func onlyWords(args []string, words ...string) error {
	for _, a := range args {
		if slices.Contains(words, a) {
			continue
		}
		if len(words) == 0 {
			return fmt.Errorf("unknown option %q", a)
		}
		return fmt.Errorf("unknown option %q (use %s)", a, strings.Join(words, ", "))
	}
	return nil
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
