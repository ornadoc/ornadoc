package blocks

import (
	"fmt"

	"github.com/ornadoc/ornadoc/core"
)

// ::: include file:_nav.orna      (relative to this document)
// ::: include file:/_nav.orna     (relative to the site root)
func init() {
	core.Register("include", core.Directive{Void: true, Options: []string{"file"},
		Render: func(ctx *core.Context, b *core.Block) (string, error) {
			f := b.Attrs["file"]
			if f == "" {
				f = b.Arg(0, "")
			}
			if f == "" {
				return "", fmt.Errorf("missing file, e.g. ::: include file:_header.orna")
			}
			return ctx.Include(f)
		}})
}
