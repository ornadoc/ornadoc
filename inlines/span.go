package inlines

import "github.com/ornadoc/ornadoc/core"

// :span[any text]{color:#dc2626 font-weight:700}   styles a few words
func init() {
	core.RegisterInline("span", core.Directive{Render: element("span", "orna-span", nil)})
}
