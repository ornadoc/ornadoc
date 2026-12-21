package blocks

import "github.com/ornadoc/ornadoc/core"

// ::: timeline
// - **2024** - Idea
// - **2026** - Launch
// :::
func init() {
	core.Register("timeline", core.Directive{Render: container("orna-timeline"),
		CSS: `.orna-timeline>ul,.orna-timeline>ol{list-style:none;margin:1.2em 0 1.2em .7em;padding:0 0 0 1.6em;border-left:2px solid var(--border)}
.orna-timeline li{position:relative;margin:0 0 1.1em;break-inside:avoid}
.orna-timeline li::before{content:"";position:absolute;left:-2.12em;top:.45em;width:.9em;height:.9em;border-radius:50%;background:var(--accent);border:3px solid var(--page-bg)}
.orna-timeline li strong:first-child{color:var(--accent)}`})
}
