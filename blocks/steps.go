package blocks

import "github.com/ornadoc/ornadoc/core"

// ::: steps
// 1. **Install** - go install ...
// 2. **Write** - create doc.orna
// :::
func init() {
	core.Register("steps", core.Directive{Render: container("orna-steps"),
		CSS: `.orna-steps>ol,.orna-steps>ul{list-style:none;counter-reset:orna-step;padding:0;margin:1.2em 0}
.orna-steps li{counter-increment:orna-step;position:relative;padding:0 0 1.1em 3.2em;break-inside:avoid}
.orna-steps li::before{content:counter(orna-step);position:absolute;left:0;top:-.1em;width:2.1em;height:2.1em;border-radius:50%;
background:var(--accent);color:var(--on-accent);font-weight:800;display:flex;align-items:center;justify-content:center}
.orna-steps li:not(:last-child)::after{content:"";position:absolute;left:1.02em;top:2.2em;bottom:.1em;width:2px;background:var(--border)}`})
}
