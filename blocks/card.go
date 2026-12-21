package blocks

import "github.com/ornadoc/ornadoc/core"

// ::: card title:"Revenue" background-color:#eef2ff
func init() {
	core.Register("card", core.Directive{Render: container("orna-card"), Options: []string{"title"},
		CSS: `.orna-card{background:var(--surface);border:1px solid var(--border);border-radius:14px;padding:20px;box-shadow:0 1px 3px rgba(0,0,0,.08);break-inside:avoid}
.orna-card>.orna-title{font-weight:700;font-size:1.1em;margin-bottom:.4em}.orna-card>:first-child{margin-top:0}.orna-card>:last-child{margin-bottom:0}`})
}
