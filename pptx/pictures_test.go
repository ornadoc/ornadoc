package pptx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ornadoc/ornadoc"
	"github.com/ornadoc/ornadoc/core"
)

func TestBuildPictures(t *testing.T) {
	t.Setenv("ORNA_CONFIG", "")
	pic := filepath.Join(t.TempDir(), "p.png")
	writePNG(t, pic)
	png, err := os.ReadFile(pic)
	if err != nil {
		t.Fatal(err)
	}
	src := []byte("---\nlayout: slides\n---\n# Hi & :rocket:\n\ntext\n\n---\n\n## Two\n")
	img := ornadoc.SlideImage{PNG: png, Links: []ornadoc.SlideLink{{URL: "https://a.io/?x&y", X: 590, Y: 10, W: 20, H: 5}, {URL: "javascript:alert(1)", W: 9, H: 9}, {URL: "https://off.io", X: 700, W: 9, H: 9}}}
	data, err := BuildPictures(src, core.Options{}, 600, 400, []ornadoc.SlideImage{img, {PNG: png}})
	if err != nil {
		t.Fatal(err)
	}
	p := parts(t, data)
	s := p["ppt/slides/slide1.xml"]
	for _, w := range []string{`descr="Hi &amp; 🚀&#xA;text"`, `<a:off x="0" y="0"/><a:ext cx="5715000" cy="3810000"/>`,
		`<a:off x="5619750" y="95250"/><a:ext cx="95250" cy="47625"/>`, `<a:hlinkClick r:id="rIdL1"/>`} {
		if !strings.Contains(s, w) {
			t.Errorf("slide 1 misses %s in\n%s", w, s)
		}
	}
	if texts(s) != "" || strings.Count(s, "hlinkClick") != 1 || strings.Contains(p["ppt/slides/_rels/slide1.xml.rels"], "javascript") {
		t.Errorf("want one picture and one link:\n%s", s)
	}
	if !strings.Contains(p["ppt/presentation.xml"], `<p:sldSz cx="5715000" cy="3810000"/>`) {
		t.Error("the slide size is not the deck's")
	}
	if _, err := BuildPictures(src, core.Options{}, 600, 400, []ornadoc.SlideImage{img}); err == nil {
		t.Error("a missing slide must be an error")
	}
}

func TestEmoji(t *testing.T) {
	t.Setenv("ORNA_CONFIG", "")
	src := "---\nlayout: slides\n---\n## A :rocket:\n\n:tada: **:+1:** :icon[star] `:rocket:` 10:30: :nope:\n\n::: card title:\":bulb: Idea\"\nx\n:::\n"
	data, err := Build([]byte(src), core.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := texts(parts(t, data)["ppt/slides/slide1.xml"]), "A 🚀🎉 👍 ⭐ :rocket: 10:30: :nope:💡 Ideax"; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}
