package main

import (
	"archive/zip"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ornadoc/ornadoc"
)

// What cannot be drawn is reported once, not once per block.
func TestDrawerWarnsOnce(t *testing.T) {
	t.Setenv("ORNA_CONFIG", "")
	t.Setenv("ORNA_CHROME", "/nonexistent/chrome")
	log := newReport(io.Discard)
	draw := drawer(ornadoc.Options{Dir: t.TempDir()}, log)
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
	draw := drawer(ornadoc.Options{Dir: t.TempDir()}, log)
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
