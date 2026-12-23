package blocks

import (
	"github.com/ornadoc/ornadoc/core"
)

// ::: nav background:#312e81 color:white
// - **[Ornadoc](/)**
// - [Docs](/docs/index.orna)
// :::
// A site menu from a list of links: a bar that wraps on small screens, with
// tap-sized links and the current page highlighted. `::: nav sticky` keeps it
// on screen while the reader scrolls.
func init() {
	core.Register("nav", core.Directive{Render: renderNav,
		CSS: `.orna-nav{border-radius:14px;padding:6px 10px;background:var(--surface-2);margin:0 0 1em}
.orna-nav ul{display:flex;flex-wrap:wrap;align-items:center;gap:2px 4px;list-style:none;margin:0;padding:0}.orna-nav li{margin:0}
.orna-nav a{display:block;padding:7px 12px;border-radius:9px;color:inherit;text-decoration:none;font-weight:500}
.orna-nav a:hover{background:color-mix(in srgb,currentColor 12%,transparent)}
.orna-nav a[aria-current]{background:color-mix(in srgb,currentColor 18%,transparent);font-weight:700}
.orna-nav a:focus-visible{outline:2px solid currentColor;outline-offset:1px}
.orna-nav li:first-child a{font-weight:800;margin-right:8px}
@media (max-width:480px){.orna-nav{padding:4px 6px}.orna-nav ul{gap:2px 0}.orna-nav a{padding:7px 8px}.orna-nav li:first-child a{margin-right:0}}
.orna-nav.sticky{position:sticky;top:8px;z-index:20;box-shadow:0 4px 16px rgba(15,23,42,.18)}
html:has(.orna-nav.sticky){scroll-padding-top:80px}
@media print{.orna-nav{display:none}}`,
		// Marks the link to this page, or to the section index it is in, and brings it
		// into view when custom CSS makes the menu a sideways scrolling row.
		JS: `document.querySelectorAll(".orna-nav").forEach(function(nav){var here=location.href.split("#")[0].replace(/\/index\.html$/,"/"),best=null,len=0;
nav.querySelectorAll("a[href]").forEach(function(a){var u=a.href.split("#")[0].replace(/\/index\.html$/,"/");
if(u===here){best=a;len=1e9}else if(/\/$/.test(u)&&here.indexOf(u)===0&&u.length>len&&a!==nav.querySelector("a")){best=a;len=u.length}});
if(best){best.setAttribute("aria-current",len===1e9?"page":"true");
var u=best.closest("ul");if(u)u.scrollLeft+=best.getBoundingClientRect().left-u.getBoundingClientRect().left-u.clientWidth/3}})`})
}

func renderNav(ctx *core.Context, b *core.Block) (string, error) {
	if err := onlyWords(b.Args, "sticky"); err != nil {
		return "", err
	}
	style, err := b.Style()
	if err != nil {
		return "", err
	}
	inner, err := ctx.Inner(b)
	if err != nil {
		return "", err
	}
	class := "orna-nav"
	if b.Arg(0, "") == "sticky" {
		class += " sticky"
	}
	return `<nav class="` + class + `" aria-label="Site"` + style + `>` + inner + `</nav>`, nil
}
