package blocks

import (
	"fmt"
	"html"
	"strings"

	"github.com/ornadoc/ornadoc/core"
)

// ::: figure src:chart.png caption:"Revenue by quarter" alt:"Bar chart" width:60% align:right
func init() {
	core.Register("figure", core.Directive{Void: true, Render: renderFigure, Options: []string{"src", "caption", "alt", "align"},
		CSS: `.orna-figure{margin:1.5em auto;text-align:center;break-inside:avoid}.orna-figure img{display:block;margin:0 auto;border-radius:8px}
.orna-figure figcaption{margin-top:.5em;font-size:.9em;color:var(--muted)}
.orna-figure.left{float:left;margin:.3em 1.5em 1em 0}.orna-figure.right{float:right;margin:.3em 0 1em 1.5em}
.orna-figure.left,.orna-figure.right{max-width:50%}`})
}

func renderFigure(ctx *core.Context, b *core.Block) (string, error) {
	src := b.Attrs["src"]
	if src == "" {
		return "", fmt.Errorf("missing src, e.g. ::: figure src:photo.jpg")
	}
	if err := core.SafeLink(src, false); err != nil {
		return "", err
	}
	align := b.Attrs["align"]
	switch align {
	case "", "center", "left", "right":
	default:
		return "", fmt.Errorf("align must be left, center or right, got %q", align)
	}
	style, err := b.Style()
	if err != nil {
		return "", err
	}
	alt, caption := ctx.Vars(b.Attrs["alt"]), ctx.Vars(b.Attrs["caption"])
	if alt == "" {
		alt = caption
	}
	var out strings.Builder
	out.WriteString(`<figure class="orna-figure ` + align + `"` + style + `><img src="` + html.EscapeString(src) + `" alt="` + html.EscapeString(alt) + `" loading="lazy">`)
	if caption != "" {
		out.WriteString(`<figcaption>` + html.EscapeString(caption) + `</figcaption>`)
	}
	out.WriteString(`</figure>`)
	return out.String(), nil
}
