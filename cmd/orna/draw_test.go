package main

import (
	"archive/zip"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ornadoc/ornadoc"
)

func onePNG(o ornadoc.Options) pngFunc {
	return func(page []byte) ([]byte, error) { return ornadoc.HTMLToPNG(page, o.Dir, o.Dir) }
}

// What cannot be drawn is reported once, not once per block.
func TestDrawerWarnsOnce(t *testing.T) {
	t.Setenv("ORNA_CONFIG", "")
	t.Setenv("ORNA_CHROME", "/nonexistent/chrome")
	log := newReport(io.Discard)
	opts := ornadoc.Options{Dir: t.TempDir()}
	draw := drawer(opts, onePNG(opts), log)
	for range 2 {
		for _, block := range []string{"mermaid", "chart"} {
			if _, err := draw(block, []byte("---\nlayout: slides\n---\n::: chart bar\nA: 1\n:::\n")); err == nil {
				t.Errorf("%s: want an error", block)
			}
		}
	}
	if s := strings.Join(log.Warnings, "\n"); len(log.Warnings) != 2 || !strings.Contains(s, "orna plugin add") || !strings.Contains(s, "/nonexistent/chrome") {
		t.Errorf("want one warning each for the plugin and Chrome:\n%s", s)
	}
}

// A block that cannot be drawn does not stop the ones after it.
func TestDrawerGoesOnAfterABadBlock(t *testing.T) {
	if testing.Short() {
		t.Skip("-short")
	}
	t.Setenv("ORNA_CONFIG", "")
	log := newReport(io.Discard)
	opts := ornadoc.Options{Dir: t.TempDir()}
	draw := drawer(opts, onePNG(opts), log)
	front := "---\nlayout: slides\n---\n"
	if _, err := draw("chart", []byte(front+"::: chart bar\nQ1: 1\n:::\n")); err != nil {
		t.Skip("no working Chrome:", err)
	}
	for _, bad := range []string{"::: chart pie\nA: 0\n:::\n", "::: chart nope\nA: 1\n:::\n"} {
		if _, err := draw("chart", []byte(front+bad)); err == nil {
			t.Errorf("want an error for %q", bad)
		}
	}
	if _, err := draw("chart", []byte(front+"::: chart bar\nQ1: 1\n:::\n")); err != nil {
		t.Errorf("a good chart after a bad one: %v", err)
	}
}

// A .pptx shows slides as pictures of the HTML; with -editable, or when Chrome
// does not work, as text.
func TestExactAndEditablePPTX(t *testing.T) {
	t.Setenv("ORNA_CONFIG", "")
	dir := t.TempDir()
	deck := write(t, dir, "deck.orna", "---\nlayout: slides\n---\n# One :rocket:\n")
	out := filepath.Join(dir, "deck.pptx")
	slide := func(editable bool) string {
		if err := build(deck, buildOptions{out: out, editable: editable}, newReport(io.Discard)); err != nil {
			t.Fatal(err)
		}
		z, err := zip.OpenReader(out)
		if err != nil {
			t.Fatal(err)
		}
		defer z.Close()
		f, err := z.Open("ppt/slides/slide1.xml")
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(f)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	const text = "<a:t>One 🚀</a:t>"
	if s := slide(true); !strings.Contains(s, text) {
		t.Errorf("-editable: want text\n%s", s)
	}
	if !testing.Short() {
		if _, err := ornadoc.HTMLToPNG([]byte(`<main class="orna-deck">x</main>`), dir, dir); err == nil {
			if s := slide(false); strings.Contains(s, text) || !strings.Contains(s, `name="Slide" descr="One 🚀"`) {
				t.Errorf("want a picture\n%s", s)
			}
		}
	}
	t.Setenv("ORNA_CHROME", "/nonexistent/chrome")
	if s := slide(false); !strings.Contains(s, text) {
		t.Errorf("without Chrome: want text\n%s", s)
	}
}

// A .docx has text to edit, and charts as pictures or, when Chrome does not work, as text with one warning.
func TestBuildDOCX(t *testing.T) {
	t.Setenv("ORNA_CONFIG", "")
	dir := t.TempDir()
	doc := write(t, dir, "doc.orna", "# Hello\n\n::: chart bar title:Sales\nQ1: 1\n:::\n\n::: chart bar title:Costs\nQ1: 1\n:::\n")
	out := filepath.Join(dir, "doc.docx")
	export := func() (xml string, pictures int, warnings []string) {
		log := newReport(io.Discard)
		if err := build(doc, buildOptions{out: out}, log); err != nil {
			t.Fatal(err)
		}
		z, err := zip.OpenReader(out)
		if err != nil {
			t.Fatal(err)
		}
		defer z.Close()
		for _, f := range z.File {
			if strings.HasPrefix(f.Name, "word/media/") {
				pictures++
			}
		}
		f, err := z.Open("word/document.xml")
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(f)
		if err != nil {
			t.Fatal(err)
		}
		return string(b), pictures, log.Warnings
	}
	if !testing.Short() {
		if _, err := ornadoc.HTMLToPNG([]byte(`<main class="orna-deck">x</main>`), dir, dir); err == nil {
			if s, pictures, warnings := export(); pictures != 2 || len(warnings) != 0 || !strings.Contains(s, ">Hello</w:t>") || !strings.Contains(s, `descr="Sales"`) {
				t.Errorf("want two pictures, got %d, warnings %q\n%s", pictures, warnings, s)
			}
		}
	}
	t.Setenv("ORNA_CHROME", "/nonexistent/chrome")
	if s, pictures, warnings := export(); pictures != 0 || len(warnings) != 1 || !strings.Contains(s, "[Sales] Q1: 1") {
		t.Errorf("without Chrome: %d pictures, warnings %q\n%s", pictures, warnings, s)
	}
}
