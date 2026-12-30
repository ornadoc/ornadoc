package blocks

import (
	"html"

	"github.com/ornadoc/ornadoc/core"
)

// ::: search placeholder:"Search the docs"
// A search box over every page of a site built with `orna build <folder>`.
// The index changes with any page, so pages cannot carry its hash: with build: asset-hash on, the script asks for a new copy every minute instead.
func init() {
	core.Register("search", core.Directive{Void: true, Options: []string{"placeholder"}, Render: renderSearch,
		CSS: `.orna-search{position:relative;margin:1.2em 0}.orna-search input{width:100%;padding:9px 12px;border:1px solid var(--border);border-radius:10px;
font:inherit;background:var(--surface);color:var(--text)}
.orna-search-results{position:absolute;z-index:10;left:0;right:0;margin:6px 0 0;padding:6px;list-style:none;background:var(--surface);
border:1px solid var(--border);border-radius:12px;box-shadow:0 12px 32px rgba(0,0,0,.18);max-height:420px;overflow:auto}
.orna-search-results:empty{display:none}.orna-search-results a{display:block;padding:8px 10px;border-radius:8px;text-decoration:none;color:var(--text)}
.orna-search-results a:hover,.orna-search-results a:focus{background:var(--surface-2)}.orna-search-results small{display:block;color:var(--muted)}
@media print{.orna-search{display:none}}`,
		JS: `document.querySelectorAll(".orna-search").forEach(function(box){var input=box.querySelector("input"),list=box.querySelector("ul");
var meta=document.querySelector('meta[name="orna-root"]'),root=meta?meta.content:"",loading=false,hashed=/\?v=/.test(document.currentScript.src);
function load(cb){if(window.ORNA_SEARCH)return cb();if(loading)return;loading=true;var s=document.createElement("script");
s.src=root+"_orna/search-index.js"+(hashed?"?v="+Math.floor(Date.now()/6e4):"");s.onload=function(){window.ORNA_SEARCH=window.ORNA_SEARCH||[];run()};s.onerror=function(){loading=false;list.innerHTML="<li><small>Search works in sites built with orna build &lt;folder&gt;.</small></li>"};document.head.appendChild(s)}
function snippet(t,q){var i=t.toLowerCase().indexOf(q);if(i<0)return t.slice(0,110);return(i>40?"...":"")+t.slice(Math.max(0,i-40),i+80)+"..."}
function run(){var q=input.value.trim().toLowerCase();list.innerHTML="";if(q.length<2)return;load(function(){
var terms=q.split(/\s+/),hits=(window.ORNA_SEARCH||[]).filter(function(p){var h=(p.title+" "+p.text).toLowerCase();return terms.every(function(t){return h.indexOf(t)>=0})}).slice(0,8);
if(!hits.length){list.innerHTML="<li><small>No results</small></li>";return}
hits.forEach(function(p){var li=document.createElement("li"),a=document.createElement("a"),b=document.createElement("b"),s=document.createElement("small");
a.href=root+p.url;b.textContent=p.title;s.textContent=snippet(p.text,terms[0]);a.appendChild(b);a.appendChild(s);li.appendChild(a);list.appendChild(li)})})}
input.addEventListener("input",run);input.addEventListener("focus",function(){if(!list.children.length)run()});
document.addEventListener("click",function(e){if(!box.contains(e.target))list.innerHTML=""});input.addEventListener("keydown",function(e){if(e.key==="Escape"){input.value="";list.innerHTML=""}})});`})
}

func renderSearch(_ *core.Context, b *core.Block) (string, error) {
	style, err := b.Style()
	if err != nil {
		return "", err
	}
	ph := b.Attrs["placeholder"]
	if ph == "" {
		ph = "Search..."
	}
	return `<div class="orna-search"` + style + `><input type="search" placeholder="` + html.EscapeString(ph) +
		`" aria-label="Search the site" autocomplete="off"><ul class="orna-search-results"></ul></div>`, nil
}
