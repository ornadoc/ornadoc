package blocks

import "github.com/ornadoc/ornadoc/core"

// ::: container   (or ::: container max-width:960px)
// A centered column whose max width steps up with the screen, like Bootstrap's
// .container; a max-width: on the block replaces the steps.
func init() {
	core.Register("container", core.Directive{Render: container("orna-container"), Options: []string{"title"},
		CSS: `.orna-container{width:100%;margin-inline:auto}
@media (min-width:576px){.orna-container{max-width:540px}}@media (min-width:768px){.orna-container{max-width:720px}}
@media (min-width:992px){.orna-container{max-width:960px}}@media (min-width:1200px){.orna-container{max-width:1140px}}
@media (min-width:1400px){.orna-container{max-width:1320px}}`})
}
