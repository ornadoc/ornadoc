package inlines

import "github.com/ornadoc/ornadoc/core"

// :badge[New]  :badge[Beta]{warning}  :badge[v2]{background-color:#111 color:white}
func init() {
	variants := map[string]bool{"info": true, "success": true, "warning": true, "danger": true, "neutral": true}
	core.RegisterInline("badge", core.Directive{Render: element("span", "orna-badge", variants),
		CSS: `.orna-badge{display:inline-block;padding:.1em .6em;border-radius:99px;font-size:.78em;font-weight:700;line-height:1.5;vertical-align:.08em;
background:var(--accent);color:var(--on-accent)}.orna-badge.info{background:#2563eb;color:#fff}.orna-badge.success{background:#15803d;color:#fff}
.orna-badge.warning{background:#b45309;color:#fff}.orna-badge.danger{background:#dc2626;color:#fff}.orna-badge.neutral{background:var(--surface-2);color:var(--text)}`})
}
