package pptx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ornadoc/ornadoc/core"
)

// TestDeckFallbacks covers content PowerPoint cannot show natively: diagrams and
// math become code text, csv tables read src: files, broken csv stays as code.
func TestDeckFallbacks(t *testing.T) {
	t.Setenv("ORNA_CONFIG", "")
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "data.csv"), []byte("City,Pop\nOslo,700\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	src := "---\nlayout: slides\n---\n" +
		"# Code\n\n```mermaid\ngraph TD\nA-->B\n```\n\n```math\nE = mc^2\n```\n\n---\n\n" +
		"## Tables\n\n```csv src:data.csv\n```\n\n```csv src:missing.csv\n```\n\n```csv\na,\"b\nbroken\n```\n\n---\n\n" +
		"## Nested\n\n::: box\n```\n::: not-a-block\n```\n::: card\ninner\n:::\nafter\n:::\n"
	data, err := Build([]byte(src), core.Options{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	p := parts(t, data)
	all := p["ppt/slides/slide1.xml"] + p["ppt/slides/slide2.xml"] + p["ppt/slides/slide3.xml"]
	for _, w := range []string{"A--&gt;B", "E = mc^2", "Oslo", "700", "[table: ", "broken", "::: not-a-block", "inner", "after"} {
		if !strings.Contains(all, w) {
			t.Errorf("deck is missing %q", w)
		}
	}
}

// A code fence opened on a slide's last line used to crash the export.
func TestDeckUnclosedFence(t *testing.T) {
	t.Setenv("ORNA_CONFIG", "")
	for _, end := range []string{"```", "```\nlast line"} {
		data, err := Build([]byte("---\nlayout: slides\n---\n# A\n\n"+end), core.Options{})
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(end, "last") && !strings.Contains(parts(t, data)["ppt/slides/slide1.xml"], "last line") {
			t.Error("the last line of an unclosed fence is lost")
		}
	}
}
