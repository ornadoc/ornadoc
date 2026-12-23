package blocks

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/ornadoc/ornadoc/core"
)

// ::: toc depth:3 title:"Contents"   lists the document's ## and ### headings
func init() {
	core.Register("toc", core.Directive{Void: true, Options: []string{"depth", "title"},
		CSS: `.orna-toc{margin:1.5em 0;padding:16px 20px;border:1px solid var(--border);border-radius:12px;background:var(--surface);break-inside:avoid}
.orna-toc-title{font-weight:800;margin-bottom:.4em}.orna-toc ul{list-style:none;margin:0;padding:0}.orna-toc li{margin:0}
.orna-toc a{display:inline-block;padding:3px 0;text-decoration:none;color:var(--text)}.orna-toc a:hover{color:var(--accent)}.orna-toc-3{padding-left:1.2em;font-size:.95em}
.orna-toc-4{padding-left:2.4em;font-size:.9em}.orna-toc-5,.orna-toc-6{padding-left:3.6em;font-size:.9em}`,
		Render: func(ctx *core.Context, b *core.Block) (string, error) {
			if err := onlyWords(b.Args); err != nil {
				return "", err
			}
			style, err := b.Style()
			if err != nil {
				return "", err
			}
			depth := 3
			if d := b.Attrs["depth"]; d != "" {
				n, err := strconv.Atoi(d)
				if err != nil || n < 2 || n > 6 {
					return "", fmt.Errorf("depth must be 2-6, got %q", d)
				}
				depth = n
			}
			title := b.Attrs["title"]
			if _, ok := b.Attrs["title"]; !ok {
				title = "Contents"
			}
			return strings.Replace(core.TOC(depth, ctx.Vars(title)), "<nav", "<nav"+style, 1), nil
		}})
}
