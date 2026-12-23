package blocks

import (
	"fmt"
	"html"
	"strings"

	"github.com/ornadoc/ornadoc/core"
)

// ::: button href:https://example.com background-color:#6366f1
// Label text
// :::
//
// Words: new-tab opens the link in a new tab; secondary is the quieter style, from
// the theme's surface colors; small, medium (default) or big set the size.
func init() {
	core.Register("button", core.Directive{Render: renderButton, Options: []string{"href"},
		CSS: `.orna-buttons{display:inline-block;margin:0 10px 1em 0}.orna-button:where(a){display:inline-block;background:var(--accent);color:var(--on-accent);text-decoration:none;font-weight:600;padding:10px 22px;border-radius:10px}
.orna-button-secondary:where(a){background:var(--surface-2);color:var(--text);box-shadow:inset 0 0 0 1px var(--border)}
.orna-button-small{font-size:.875em;padding:6px 14px;border-radius:8px}.orna-button-big{font-size:1.2em;padding:14px 30px;border-radius:12px}`})
}

func renderButton(ctx *core.Context, b *core.Block) (string, error) {
	href := ctx.Vars(b.Attrs["href"])
	if err := core.SafeLink(href, true); err != nil {
		return "", err
	}
	style, err := b.Style()
	if err != nil {
		return "", err
	}
	target, class := "", "orna-button"
	for _, a := range b.Args {
		switch a {
		case "new-tab":
			target = ` target="_blank" rel="noopener"`
		case "secondary", "small", "big":
			class += " orna-button-" + a
		case "medium":
		default:
			return "", fmt.Errorf("unknown option %q (use new-tab, secondary, small, medium or big)", a)
		}
	}
	label := strings.TrimSpace(ctx.Vars(b.Body))
	if label == "" {
		label = "Open"
	}
	return `<p class="orna-buttons"><a class="` + class + `" href="` + html.EscapeString(href) + `"` + target + style + `>` +
		html.EscapeString(label) + `</a></p>`, nil
}
