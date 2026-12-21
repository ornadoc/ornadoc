package blocks

import "github.com/ornadoc/ornadoc/core"

// ::: theme-toggle
// A light/dark mode button; it works with every theme, and the reader's choice
// is remembered across pages. Inside a ::: nav it sits at the right end of the bar.
func init() {
	core.Register("theme-toggle", core.Directive{Void: true, Render: renderThemeToggle,
		CSS: `.orna-theme-toggle{display:inline-flex;align-items:center;justify-content:center;flex:none;width:40px;height:40px;padding:0;border:0;border-radius:9px;
background:transparent;color:inherit;cursor:pointer}
.orna-theme-toggle:hover{background:color-mix(in srgb,currentColor 12%,transparent)}.orna-theme-toggle:focus-visible{outline:2px solid currentColor;outline-offset:1px}
.orna-theme-toggle svg{width:20px;height:20px;fill:none;stroke:currentColor;stroke-width:2;stroke-linecap:round;stroke-linejoin:round}
.orna-theme-toggle .orna-sun,[data-theme=dark] .orna-theme-toggle .orna-moon{display:none}[data-theme=dark] .orna-theme-toggle .orna-sun{display:block}
.orna-nav:has(>.orna-theme-toggle){display:flex;align-items:center;gap:8px}.orna-nav>.orna-theme-toggle{margin-left:auto}
@media print{.orna-theme-toggle{display:none}}`,
		JS: `document.querySelectorAll(".orna-theme-toggle").forEach(function(b){var d=document.documentElement;
function sync(){b.setAttribute("aria-pressed",d.getAttribute("data-theme")==="dark")}sync();
b.addEventListener("click",function(){window.ornaSetTheme(d.getAttribute("data-theme")==="dark"?"light":"dark");sync()});
new MutationObserver(sync).observe(d,{attributes:true,attributeFilter:["data-theme"]})})`})
}

func renderThemeToggle(_ *core.Context, b *core.Block) (string, error) {
	style, err := b.Style()
	if err != nil {
		return "", err
	}
	return `<button type="button" class="orna-theme-toggle" aria-label="Dark mode" aria-pressed="false"` + style + `>` +
		`<svg class="orna-moon" viewBox="0 0 24 24" aria-hidden="true"><path d="M20 14.5A8 8 0 0 1 9.5 4 8 8 0 1 0 20 14.5Z"/></svg>` +
		`<svg class="orna-sun" viewBox="0 0 24 24" aria-hidden="true"><circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4"/></svg></button>`, nil
}
