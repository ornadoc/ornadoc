package blocks

import (
	"html"

	"github.com/ornadoc/ornadoc/core"
)

// ::: details title:"Show the answer" open
// Hidden until clicked. Printed PDFs open every section.
// :::
func init() {
	core.Register("details", core.Directive{Render: renderDetails, Options: []string{"title"},
		CSS: `.orna-details{margin:1em 0;border:1px solid var(--border);border-radius:10px;background:var(--surface);break-inside:avoid}
.orna-details>summary{cursor:pointer;padding:10px 14px;font-weight:700}.orna-details>.orna-details-body{padding:0 16px 4px}`,
		JS: `addEventListener("beforeprint",function(){document.querySelectorAll("details").forEach(function(d){d.open=true})});`})
}

func renderDetails(ctx *core.Context, b *core.Block) (string, error) {
	style, err := b.Style()
	if err != nil {
		return "", err
	}
	inner, err := ctx.Inner(b)
	if err != nil {
		return "", err
	}
	title := b.Attrs["title"]
	if title == "" {
		title = "Details"
	}
	open := ""
	if b.Arg(0, "") == "open" {
		open = " open"
	}
	return `<details class="orna-details"` + style + open + `><summary>` + html.EscapeString(title) + `</summary><div class="orna-details-body">` +
		inner + `</div></details>`, nil
}
