package inlines

import "github.com/ornadoc/ornadoc/core"

// :kbd[Ctrl+C]
func init() {
	core.RegisterInline("kbd", core.Directive{Render: element("kbd", "orna-kbd", nil),
		CSS: `.orna-kbd{font:.85em ui-monospace,Menlo,monospace;padding:.1em .45em;border:1px solid var(--border);border-bottom-width:3px;border-radius:6px;background:var(--surface)}`})
}
