package pptx

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ornadoc/ornadoc/core"
)

func TestDrawnBlocks(t *testing.T) {
	t.Setenv("ORNA_CONFIG", "")
	pic := filepath.Join(t.TempDir(), "p.png")
	writePNG(t, pic) // 40x20
	png, err := os.ReadFile(pic)
	if err != nil {
		t.Fatal(err)
	}
	src := "---\r\nlayout: slides\r\ntheme:\r\n  name: dark\r\n---\r\n## A\r\n\r\n::: center\r\n::: chart bar title:\"Sales\"\r\nQ1: 1\r\n:::\r\n:::\r\n\r\n```mermaid\r\nA-->B\r\n```\r\n"
	var got []string
	data, err := BuildWith([]byte(src), core.Options{}, func(block string, deck []byte) ([]byte, error) {
		got = append(got, block+"|"+string(deck))
		return png, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	front := "---\nlayout: slides\ntheme:\n  name: dark\n---\n"
	want := []string{"chart|" + front + "::: chart bar title:\"Sales\"\nQ1: 1\n:::\n", "mermaid|" + front + "```mermaid\nA-->B\n```\n"}
	if strings.Join(got, "#") != strings.Join(want, "#") {
		t.Errorf("drawn decks:\n%q\nwant\n%q", got, want)
	}
	s := parts(t, data)["ppt/slides/slide1.xml"]
	if strings.Count(s, "<p:pic>") != 2 || strings.Contains(s, "<a:tbl>") || strings.Contains(texts(s), "A--") {
		t.Error("want two pictures and no table or source")
	}
	if strings.Contains(texts(s), "Sales") || !strings.Contains(s, `descr="Sales"`) || !strings.Contains(s, `descr="Diagram"`) {
		t.Error("the title belongs in the picture and its description, not in a text box")
	}
	if !strings.Contains(s, `<a:ext cx="190480" cy="95240"/>`) {
		t.Error("a small drawing must keep its size")
	}

	data, err = BuildWith([]byte(src), core.Options{}, func(string, []byte) ([]byte, error) { return nil, errors.New("no Chrome") })
	if err != nil {
		t.Fatal(err)
	}
	s = parts(t, data)["ppt/slides/slide1.xml"]
	if strings.Contains(s, "<p:pic>") || !strings.Contains(s, "<a:tbl>") || !strings.Contains(texts(s), "SalesQ11A--&gt;B") {
		t.Errorf("want the table and source when drawing fails: %s", texts(s))
	}
}
