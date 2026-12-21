package blocks

import "github.com/ornadoc/ornadoc/core"

// ::: cover background:"linear-gradient(135deg,#4f46e5,#9333ea)" color:white
// # Annual Report 2026
// :::
// A full first page; in PDFs it has no margins, header or footer.
func init() {
	core.Register("cover", core.Directive{Render: container("orna-cover"), Options: []string{"title"},
		CSS: `.orna-cover{min-height:92vh;display:flex;flex-direction:column;justify-content:center;padding:8vh 8%;margin:-48px -32px 2em;break-after:page}
.orna-cover>:first-child{margin-top:0}
@media print{.orna-cover{min-height:100vh;margin:0}}
@page:first{margin:0;@top-left{content:none}@top-center{content:none}@top-right{content:none}
@bottom-left{content:none}@bottom-center{content:none}@bottom-right{content:none}}`})
}
