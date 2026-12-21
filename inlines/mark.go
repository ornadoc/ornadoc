package inlines

import "github.com/ornadoc/ornadoc/core"

// :mark[important]  :mark[note]{background-color:#bbf7d0}
func init() {
	core.RegisterInline("mark", core.Directive{Render: element("mark", "orna-mark", nil),
		CSS: `.orna-mark{background:#fde68a;color:#1f2933;padding:0 .2em;border-radius:3px}`})
}
