package blocks

import (
	"fmt"
	"strconv"

	"github.com/ornadoc/ornadoc/core"
)

// ::: grid 3   (alias: columns) - each child block becomes a column
func init() {
	d := core.Directive{Render: renderGrid,
		CSS: `.orna-grid{display:grid;gap:18px;margin:1.2em 0;grid-template-columns:repeat(var(--cols,auto-fit),minmax(var(--col-min,200px),1fr))}
.orna-grid>*{min-width:0;margin-top:0;margin-bottom:0}
@media (max-width:640px){.orna-grid:where(:not(.orna-slide *)){grid-template-columns:1fr}}`}
	core.Register("grid", d)
	core.Register("columns", d)
}

func renderGrid(ctx *core.Context, b *core.Block) (string, error) {
	style, err := b.Style()
	if err != nil {
		return "", err
	}
	if len(b.Args) > 1 {
		return "", onlyWords(b.Args[1:])
	}
	if n := b.Arg(0, ""); n != "" {
		cols, err := strconv.Atoi(n)
		if err != nil || cols < 1 || cols > 12 {
			return "", fmt.Errorf("grid columns must be 1-12, got %q", n)
		}
		vars := fmt.Sprintf("--cols:%d;--col-min:0", cols)
		if style == "" {
			style = ` style="` + vars + `"`
		} else {
			style = style[:len(style)-1] + ";" + vars + `"`
		}
	}
	inner, err := ctx.Inner(b)
	if err != nil {
		return "", err
	}
	return `<div class="orna-grid"` + style + `>` + inner + `</div>`, nil
}
