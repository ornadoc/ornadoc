package pptx

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/ornadoc/ornadoc/core"
)

// Attributes mean the same in PowerPoint as in HTML, in every way to write them.
func TestAttributeForms(t *testing.T) {
	dir := t.TempDir()
	writePNG(t, filepath.Join(dir, "pic.png"))
	src := "---\nlayout: slides\n---\n" +
		"::: card title='Single quoted'\nx\n:::\n\n::: card title = \"Spaced out\"\nx\n:::\n\n" +
		"::: figure src=pic.png caption='A caption'\n\n" +
		"```csv delimiter:\";\"\nleft;right\n1;2\n```\n\n" +
		"````md\n```js\n::: card title:\"Only code\"\n```\n````\n"
	data, err := Build([]byte(src), core.Options{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	p := parts(t, data)
	slide := p["ppt/slides/slide1.xml"]
	for _, w := range []string{">Single quoted<", ">Spaced out<", ">A caption<", ">left<", ">right<", `descr="A caption"`} {
		if !strings.Contains(slide, w) {
			t.Errorf("missing %q", w)
		}
	}
	if _, ok := p["ppt/media/s1image1.png"]; !ok {
		t.Error("the figure's picture is missing")
	}
}
