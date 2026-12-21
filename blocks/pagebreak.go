package blocks

import "github.com/ornadoc/ornadoc/core"

// ::: pagebreak   (no closing :::)
func init() {
	core.Register("pagebreak", core.Directive{Void: true, CSS: `.orna-break{break-after:page}`,
		Render: func(*core.Context, *core.Block) (string, error) { return `<div class="orna-break"></div>`, nil }})
}
