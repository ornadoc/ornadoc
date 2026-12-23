package blocks

import (
	"fmt"

	"github.com/ornadoc/ornadoc/core"
)

// ::: box warning title:"Heads up"   (alias: alert)
func init() {
	d := core.Directive{Render: renderBox, Options: []string{"title"}, CSS: boxCSS}
	core.Register("box", d)
	core.Register("alert", d)
}

var boxTypes = map[string]bool{"note": true, "info": true, "tip": true, "success": true, "warning": true, "danger": true}

func renderBox(ctx *core.Context, b *core.Block) (string, error) {
	kind := b.Arg(0, "note")
	if !boxTypes[kind] {
		return "", fmt.Errorf("unknown box type %q (note, info, tip, success, warning, danger)", kind)
	}
	if len(b.Args) > 1 {
		return "", onlyWords(b.Args[1:])
	}
	return wrapDiv(ctx, b, "orna-box "+kind)
}

const boxCSS = `.orna-box{border:1px solid;border-left-width:5px;border-radius:10px;padding:14px 18px;margin:1.2em 0;break-inside:avoid}
.orna-box>.orna-title{font-weight:700;margin-bottom:.3em}.orna-box>:last-child{margin-bottom:0}.orna-box p:first-of-type{margin-top:0}
.orna-box.note{background:color-mix(in srgb,#94a3b8 10%,var(--surface));border-color:#94a3b8}.orna-box.info{background:color-mix(in srgb,#3b82f6 10%,var(--surface));border-color:#3b82f6}
.orna-box.tip,.orna-box.success{background:color-mix(in srgb,#22c55e 10%,var(--surface));border-color:#22c55e}.orna-box.warning{background:color-mix(in srgb,#f59e0b 11%,var(--surface));border-color:#f59e0b}
.orna-box.danger{background:color-mix(in srgb,#ef4444 10%,var(--surface));border-color:#ef4444}`
