package blocks

import (
	"html"

	"github.com/ornadoc/ornadoc/core"
)

// ::: tabs
// ::: tab title:"Go"
// ...
// :::
// ::: tab title:"PHP"
// ...
// :::
// :::
// Without JS and in PDFs every tab shows, each under its title.
func init() {
	core.Register("tabs", core.Directive{Render: container("orna-tabs"),
		CSS: `.orna-tabs{margin:1.2em 0}.orna-tab-title{font-weight:700;margin:.8em 0 .3em}
.orna-tabbar{display:flex;gap:4px;border-bottom:2px solid var(--border);margin-bottom:.8em;flex-wrap:wrap}
.orna-tabbar button{font:inherit;font-weight:600;padding:8px 14px;border:0;background:none;color:var(--muted);cursor:pointer;border-bottom:2px solid transparent;margin-bottom:-2px}
.orna-tabbar button[aria-selected=true]{color:var(--accent);border-color:var(--accent)}
.orna-js .orna-tab-title{display:none}
@media print{.orna-tabbar{display:none}.orna-tab[hidden]{display:block}.orna-js .orna-tab-title{display:block}}`,
		JS: `document.querySelectorAll(".orna-tabs").forEach(function(box,n){var tabs=[].slice.call(box.children).filter(function(t){return t.classList.contains("orna-tab")});
if(!tabs.length)return;box.classList.add("orna-js");var bar=document.createElement("div");bar.className="orna-tabbar";bar.setAttribute("role","tablist");
function pick(i){tabs.forEach(function(x,j){var b=bar.children[j];x.hidden=j!==i;b.setAttribute("aria-selected",j===i);b.tabIndex=j===i?0:-1})}
function reveal(hash){var el=null;try{el=document.getElementById(decodeURIComponent(hash.slice(1)))}catch(e){}
if(el)tabs.forEach(function(t,i){if(t.hidden&&t.contains(el)){pick(i);el.scrollIntoView()}})}
tabs.forEach(function(t,i){var b=document.createElement("button");b.type="button";b.setAttribute("role","tab");b.id="orna-t"+n+"-"+i;t.id=t.id||"orna-p"+n+"-"+i;
t.setAttribute("role","tabpanel");t.setAttribute("aria-labelledby",b.id);b.setAttribute("aria-controls",t.id);b.textContent=t.getAttribute("data-title");
b.onclick=function(){pick(i)};bar.appendChild(b)});
bar.addEventListener("keydown",function(e){var i=[].indexOf.call(bar.children,document.activeElement),last=tabs.length-1,
to={ArrowRight:i<last?i+1:0,ArrowLeft:i>0?i-1:last,Home:0,End:last}[e.key];if(to===undefined)return;e.preventDefault();pick(to);bar.children[to].focus()});
box.insertBefore(bar,box.firstChild);pick(0);reveal(location.hash);
addEventListener("hashchange",function(){reveal(location.hash)});
document.addEventListener("click",function(e){var a=e.target.closest&&e.target.closest('a[href^="#"]');if(a)reveal(a.getAttribute("href"))})});`})
	core.Register("tab", core.Directive{Options: []string{"title"}, Render: func(ctx *core.Context, b *core.Block) (string, error) {
		if err := onlyWords(b.Args); err != nil {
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
		t := html.EscapeString(ctx.Vars(b.Attrs["title"]))
		return `<section class="orna-tab" data-title="` + t + `"` + style + `><div class="orna-tab-title">` + t + `</div>` + inner + `</section>`, nil
	}})
}
