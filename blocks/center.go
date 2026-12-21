package blocks

import "github.com/ornadoc/ornadoc/core"

// ::: center
func init() {
	core.Register("center", core.Directive{Render: container("orna-center"), Options: []string{"title"}, CSS: `.orna-center{text-align:center}`})
}
