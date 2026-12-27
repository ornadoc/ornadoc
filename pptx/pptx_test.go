package pptx

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/ornadoc/ornadoc/core"
)

// parts unzips a .pptx and checks that every XML part is well formed.
func parts(t *testing.T, data []byte) map[string]string {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(r)
		r.Close()
		if err != nil {
			t.Fatal(err)
		}
		out[f.Name] = string(b)
		if strings.HasSuffix(f.Name, ".xml") || strings.HasSuffix(f.Name, ".rels") {
			d := xml.NewDecoder(bytes.NewReader(b))
			for {
				if _, err := d.Token(); err == io.EOF {
					break
				} else if err != nil {
					t.Fatalf("%s: invalid XML: %v", f.Name, err)
				}
			}
		}
	}
	return out
}

func writePNG(t *testing.T, path string) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 40, 20))
	img.Set(1, 1, color.RGBA{255, 0, 0, 255})
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestBuildDeck(t *testing.T) {
	t.Setenv("ORNA_CONFIG", "")
	dir := t.TempDir()
	writePNG(t, filepath.Join(dir, "pic.png"))
	writePNG(t, filepath.Join(filepath.Dir(dir), "outside.png"))
	src := "---\ntitle: A <b> & \"deck\"\nlayout: slides\ntheme:\n  name: dark\nvars:\n  who: Ana\n---\n" +
		"# Title :badge[new]\n\nHi {{who}} \x01 <tag> & **bold** [site](https://example.com) [bad](javascript:alert(1))\n\n---\n\n" +
		"## List\n\n- one\n  - nested\n1. first\n\n::: card title:\"Card <1>\"\ninside\n:::\n\n---\n\n" +
		"## Data\n\n::: chart bar\nlabels: Q1, Q2\nSales: 1, 2\n:::\n\n```csv\na,b\n1,2\n```\n\n| x | y |\n|---|---|\n| 1 | 2 |\n\n---\n\n" +
		"## Pictures\n\n![ok](pic.png)\n\n![outside](../outside.png)\n\n```js\nlet a = 1 < 2\n```\n"
	data, err := Build([]byte(src), core.Options{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	p := parts(t, data)
	for i := 1; i <= 4; i++ {
		if _, ok := p["ppt/slides/slide"+string(rune('0'+i))+".xml"]; !ok {
			t.Fatalf("missing slide %d", i)
		}
	}
	if _, ok := p["ppt/slides/slide5.xml"]; ok {
		t.Error("too many slides")
	}
	s1, s2, s3, s4 := texts(p["ppt/slides/slide1.xml"])+p["ppt/slides/slide1.xml"], p["ppt/slides/slide2.xml"], p["ppt/slides/slide3.xml"], p["ppt/slides/slide4.xml"]
	for _, w := range []string{`<p:ph type="title"/>`, "Title new", "Hi Ana", "&lt;tag&gt; &amp; ", `b="1"`, `<a:hlinkClick r:id="rIdL1"/>`} {
		if !strings.Contains(s1, w) {
			t.Errorf("slide 1: missing %q", w)
		}
	}
	rels := p["ppt/slides/_rels/slide1.xml.rels"]
	if !strings.Contains(rels, `Target="https://example.com" TargetMode="External"`) || strings.Contains(rels, "javascript") {
		t.Errorf("slide 1 links: %s", rels)
	}
	for _, w := range []string{`<a:buChar char="•"/>`, `marL="742950"`, `<a:buAutoNum type="arabicPeriod"/>`, "Card &lt;1&gt;", "inside"} {
		if !strings.Contains(s2, w) {
			t.Errorf("slide 2: missing %q", w)
		}
	}
	if n := strings.Count(s3, "<a:tbl>"); n != 3 {
		t.Errorf("slide 3: want 3 tables (chart, csv, markdown), got %d", n)
	}
	for _, w := range []string{">Q1<", ">Sales<", "let a = 1 &lt; 2"} {
		if !strings.Contains(s3+s4, w) {
			t.Errorf("missing %q", w)
		}
	}
	if strings.Count(s4, "<p:pic>") != 1 || len(filesUnder(p, "ppt/media/")) != 1 {
		t.Error("want exactly the picture inside the folder")
	}
	if !strings.Contains(p["ppt/theme/theme1.xml"], `<a:lt1><a:srgbClr val="0B1120"/>`) {
		t.Error("dark theme background not used")
	}
	if !strings.Contains(p["docProps/core.xml"], "A &lt;b&gt; &amp; &#34;deck&#34;") {
		t.Error("title not escaped")
	}
}

func filesUnder(p map[string]string, prefix string) []string {
	var out []string
	for k := range p {
		if strings.HasPrefix(k, prefix) {
			out = append(out, k)
		}
	}
	return out
}

func TestBuildNeedsSlides(t *testing.T) {
	if _, err := Build([]byte("# Not a deck\n"), core.Options{}); err == nil || !strings.Contains(err.Error(), "layout: slides") {
		t.Errorf("want layout error, got %v", err)
	}
	if _, err := Build([]byte("---\nlayout: slides\n---\n{{ if .x }}\n"), core.Options{}); err == nil {
		t.Error("want template error")
	}
}

func TestHiddenFilesNotEmbedded(t *testing.T) {
	t.Setenv("ORNA_CONFIG", "")
	dir := t.TempDir()
	writePNG(t, filepath.Join(dir, ".secret.png"))
	data, err := Build([]byte("---\nlayout: slides\ntheme:\n  background-image: .secret.png\n---\n![x](.secret.png)\n"), core.Options{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	if m := filesUnder(parts(t, data), "ppt/media/"); len(m) != 0 {
		t.Errorf("hidden file embedded: %v", m)
	}
}

var textRe = regexp.MustCompile(`<a:t>([^<]*)</a:t>`)

// texts joins a slide's text runs, so checks don't depend on how runs split.
func texts(slide string) string {
	var b strings.Builder
	for _, m := range textRe.FindAllStringSubmatch(slide, -1) {
		b.WriteString(m[1])
	}
	return b.String()
}

func TestFigureIsOneLine(t *testing.T) {
	t.Setenv("ORNA_CONFIG", "")
	dir := t.TempDir()
	writePNG(t, filepath.Join(dir, "chart.png"))
	src := "---\nlayout: slides\n---\n## Fig\n\n::: figure src:chart.png caption:\"Sales <2026>\"\n\nAfter the figure\n"
	data, err := Build([]byte(src), core.Options{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	p := parts(t, data)
	s := p["ppt/slides/slide1.xml"]
	if !strings.Contains(s, "<p:pic>") || !strings.Contains(s, `descr="Sales &lt;2026&gt;"`) {
		t.Error("figure not exported as a picture with its caption")
	}
	if !strings.Contains(texts(s), "After the figure") {
		t.Error("text after a figure was lost")
	}
	if !strings.Contains(p["ppt/tableStyles.xml"], `def="{`) {
		t.Error("tableStyles.xml needs its def attribute")
	}
}

// CSS reads URL(...) and url(...) alike, and so does the HTML version.
func TestBackgroundImageUpperCaseURL(t *testing.T) {
	dir := t.TempDir()
	writePNG(t, filepath.Join(dir, "bg.png"))
	data, err := Build([]byte("---\nlayout: slides\ntheme:\n  background-image: URL(bg.png)\n---\n# One\n"), core.Options{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	if parts(t, data)["ppt/media/background.png"] == "" {
		t.Error("the background is missing")
	}
}
