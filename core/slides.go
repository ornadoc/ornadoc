package core

import (
	"strings"
)

// SlidePart is one slide's source and the line it starts on.
type SlidePart struct {
	Src  string
	Line int
}

// SlideParts splits a deck at top-level "---" lines that follow a blank line,
// and at top-level "::: pagebreak" lines (outside fences and ::: blocks).
func SlideParts(body string, firstLine int) []SlidePart {
	lines := strings.Split(body, "\n")
	var parts []SlidePart
	start, depth, inFence := 0, 0, ""
	for i, l := range lines {
		inFence = Fence(l, inFence)
		if inFence != "" {
			continue
		}
		if name, _, _ := BlockOpen(l); name == "pagebreak" && depth == 0 {
			parts = append(parts, SlidePart{strings.Join(lines[start:i], "\n"), firstLine + start})
			start = i + 1
			continue
		}
		depth = blockDepth(l, depth)
		if depth == 0 && strings.TrimSpace(l) == "---" && i > 0 && strings.TrimSpace(lines[i-1]) == "" {
			parts = append(parts, SlidePart{strings.Join(lines[start:i], "\n"), firstLine + start})
			start = i + 1
		}
	}
	return append(parts, SlidePart{strings.Join(lines[start:], "\n"), firstLine + start})
}

// renderSlides renders each part of a deck as a slide.
func (c *Context) renderSlides(body string, firstLine int) (string, error) {
	var out strings.Builder
	for _, p := range SlideParts(body, firstLine) {
		html, err := c.render(p.Src, p.Line)
		if err != nil {
			return "", err
		}
		out.WriteString(`<section class="orna-slide">` + html + "</section>\n")
	}
	return out.String(), nil
}

// Slides are laid out at their PDF page size (slideSizeCSS) and, on screen, scaled
// as a whole to fit the window (--orna-fit), so a phone shows what the PDF does.
// A chart directly on a slide fills the room that the rest leaves, and shrinks to fit.
// One slide per PDF page; on screen one at a time with keys / click / #n navigation.
const slidesCSS = `.orna-deck{max-width:none;padding:0}
.orna-slide{container-type:inline-size;margin:0 auto;-webkit-text-size-adjust:100%;text-size-adjust:100%;overflow:hidden;display:flex;flex-direction:column;justify-content:center;background:var(--page-image) var(--page-pos)/var(--page-size) var(--page-repeat),var(--page-bg);position:relative}
.orna-slide .orna-chart svg,.orna-slide img{max-height:34cqw;width:auto;max-width:100%;display:block;margin:0 auto}.orna-slide .orna-chart{margin:.5em 0}
.orna-slide>.orna-chart{height:46cqw;min-height:0;display:flex;flex-direction:column}.orna-slide>.orna-chart svg{flex:1 1 0;min-height:0;max-height:none;width:100%}
.orna-slide h1{font-size:2.4em}.orna-slide h2{font-size:1.7em;margin-top:0}.orna-slide>:last-child{margin-bottom:0}
@media screen{html,body{height:100%;height:100dvh;overflow:hidden}.orna-deck{position:relative;height:100%;overflow:hidden}
.orna-slide{position:absolute;left:50%;top:50%;transform:translate(-50%,-50%) scale(var(--orna-fit,1));visibility:hidden}.orna-slide.orna-on{visibility:visible}
.orna-deck-n{position:fixed;right:14px;bottom:10px;font:12px system-ui;color:var(--muted)}}
@media print{.orna-slide{break-after:page}.orna-slide:last-of-type{break-after:auto}body>:not(.orna-deck){display:none}}`

const slidesJS = `(function(){var s=[].slice.call(document.querySelectorAll(".orna-slide"));if(!s.length)return;
var n=document.createElement("div");n.className="orna-deck-n";document.body.appendChild(n);
var d=s[0].parentElement;function fit(){d.style.setProperty("--orna-fit",Math.min(d.clientWidth/s[0].offsetWidth,d.clientHeight/s[0].offsetHeight))}
addEventListener("resize",fit);fit();
var i=Math.max(0,Math.min(s.length-1,(parseInt(location.hash.slice(1),10)||1)-1));
function show(k){i=Math.max(0,Math.min(s.length-1,k));s.forEach(function(x,j){x.classList.toggle("orna-on",j===i)});
n.textContent=(i+1)+" / "+s.length;history.replaceState(null,"","#"+(i+1))}
document.addEventListener("keydown",function(e){var on=function(q){return e.target.closest&&e.target.closest(q)};
if(e.defaultPrevented||on("input,textarea,select")||(e.key==="Enter"||e.key===" ")&&on("a,button,summary"))return;
if(["ArrowRight","PageDown"," ","Enter"].indexOf(e.key)>=0){show(i+1);e.preventDefault()}
else if(["ArrowLeft","PageUp","Backspace"].indexOf(e.key)>=0){show(i-1);e.preventDefault()}
else if(e.key==="Home")show(0);else if(e.key==="End")show(s.length-1)});
document.addEventListener("click",function(e){if(!e.target.closest("a,button,input,textarea,select,summary"))show(e.clientX<innerWidth/3?i-1:i+1)});
show(i)})();`
