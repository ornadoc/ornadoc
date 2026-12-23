package ornadoc

import (
	"strings"
	"testing"
)

func TestAnimation(t *testing.T) {
	plain, err := Render([]byte("::: card\nHi\n:::\n\n::: chart line\nlabels: a, b\nS: 1, 2\n:::\n"))
	if err != nil {
		t.Fatal(err)
	}
	if s := string(plain); strings.Contains(s, "@keyframes orna-") || strings.Contains(s, `class="orna-b"`) {
		t.Error("pages without animate: carry animation CSS or chart markers")
	}

	src := "::: card animate:slide-up animate-duration:2s animate-delay:.3s animate-repeat:true\nHi\n:::\n\n" +
		"::: chart line animate:draw animate-repeat:3\nlabels: a, b, c\nS: 1, 2, 3\n:::\n\n" +
		"::: chart bar animate:fade\nA: 1\nB: 2\n:::\n\n::: chart pie animate:zoom\nA: 1\nB: 2\n:::\n\n" +
		"::: chart scatter animate:draw\nS: 1 2, 3 4\n:::\n\nA :span[word]{animate:fade} here.\n"
	out, err := Render([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	for _, w := range []string{
		"animation:orna-slide-up var(--orna-dur,.8s) ease-out var(--orna-delay,0s) var(--orna-repeat,1) both;--orna-delay:.3s;--orna-dur:2s;--orna-repeat:infinite",
		"animation:orna-draw var(--orna-dur,.8s) linear", "--orna-repeat:3", `style="--n:3"`, "@keyframes orna-bounce{", "@keyframes orna-shake{", "@keyframes orna-wipe-right{from{clip-path:inset(-2em 100% -2em -2em)", "@keyframes orna-spin{", `style="--n:2"`,
		`class="orna-line" pathLength="1"`, `r="4" fill="#4f46e5" class="orna-b" style="--i:2"`, // line points
		`fill="#4f46e5" class="orna-b" style="--i:1"><title>2</title></rect>`,     // bars
		`stroke-width="2" class="orna-b" style="--i:1"><title>B 2</title></path>`, // pie slices
		`fill-opacity=".8" class="orna-b" style="--i:1"><title>`,                  // scatter
		`<span class="orna-span" style="animation:orna-fade`,
		"@keyframes orna-zoom", "@property --orna-t", "@media print,(prefers-reduced-motion:reduce){*{animation:none!important}}",
		"@media screen{html,body{overflow-x:clip}", // effects wider than a phone do not make the page scroll sideways
	} {
		if !strings.Contains(s, w) {
			t.Errorf("missing %q", w)
		}
	}
	if strings.Count(s, "@keyframes orna-fade") != 1 {
		t.Error("animation CSS should be added once")
	}

	for src, want := range map[string]string{
		"::: card animate:wiggle\nx\n:::\n": `unknown effect "wiggle"`,
		"::: card animate:pop\nx\n:::\n::: card animate:flip\nx\n:::\n::: card animate:rotate\nx\n:::\n::: card animate:blur\nx\n:::\n::: card animate:pulse\nx\n:::\n": "",
		"::: card animate:wipe-up\nx\n:::\n::: card animate:swing\nx\n:::\n::: card animate:tada\nx\n:::\n::: card animate:spin animate-repeat:infinite\nx\n:::\n":      "",
		"::: card animate:fade animate-duration:2\nx\n:::\n":     "expected a time like 2s",
		"::: card animate:fade animate-delay:1s;x\nx\n:::\n":     "expected a time like 2s",
		"::: card animate:fade animate-repeat:forever\nx\n:::\n": "animate-repeat is infinite",
		"::: card animate:fade animate-repeat:0\nx\n:::\n":       "animate-repeat is infinite",
		"::: card animate:none animate-repeat:no\nx\n:::\n":      "",
	} {
		_, err := RenderBody(src)
		if want == "" && err != nil || want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
			t.Errorf("%q: got %v, want %q", src, err, want)
		}
	}
}
