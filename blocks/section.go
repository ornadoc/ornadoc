package blocks

import "github.com/ornadoc/ornadoc/core"

// ::: section background-color:#0f172a color:white   (full-width band)
func init() {
	core.Register("section", core.Directive{Render: container("orna-section"), Options: []string{"title"},
		CSS: `.orna-section{margin:1.5em -32px;padding:36px 32px}.orna-section>:first-child{margin-top:0}.orna-section>:last-child{margin-bottom:0}.orna-section[style*="color:"] a:not(.orna-button){color:inherit}
@media print{.orna-section{margin:1.5em 0}}`})
}
