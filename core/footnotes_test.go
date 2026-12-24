package core

import (
	"regexp"
	"strings"
	"testing"
)

func init() {
	pass := func(c *Context, b *Block) (string, error) { return c.Inner(b) }
	Register("notebox", Directive{Render: pass})
	RegisterFence("notedata", Directive{Render: func(*Context, *Block) (string, error) { return "<hr>", nil }})
}

// A block or data fence between a footnote and its text must not lose either.
func TestFootnoteAcrossBlocks(t *testing.T) {
	const block = "\n\n::: notebox\nx\n:::\n\n"
	for name, src := range map[string]string{
		"block":        "A[^1]" + block + "[^1]: Note text\n",
		"data fence":   "A[^1]\n\n```notedata\nx\n```\n\n[^1]: Note text\n",
		"in a block":   ":::: notebox\nA[^1]" + block + "[^1]: Note text\n::::\n",
		"continued":    "A[^1]" + block + "[^1]: First\nNote\n\n    text\n\nAfter\n",
		"via a note":   "A[^a]" + block + "[^a]: See[^b]\n\n[^b]: Note text\n",
		"defined here": "A[^1]\n\n[^1]: Note text" + block,
	} {
		out, err := RenderBody(src)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if strings.Contains(out, "[^") || !strings.Contains(out, "text") || !strings.Contains(out, `href="#fn:1"`) {
			t.Errorf("%s: footnote lost:\n%s", name, out)
		}
		if n := strings.Count(out, "text"); n != 1 && name != "via a note" {
			t.Errorf("%s: note shown %d times:\n%s", name, n, out)
		}
	}
}

func TestFootnotesLeaveOtherTextAlone(t *testing.T) {
	const block = "\n\n::: notebox\nx\n:::\n\n"
	for name, src := range map[string]string{
		"undefined": "A[^1]" + block,
		"in code":   "`A[^1]`" + block + "```\n[^1]: Code\n```\n",
	} {
		out, err := RenderBody(src)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, "A[^1]") || strings.Contains(out, "footnotes") {
			t.Errorf("%s: %s", name, out)
		}
	}
}

func TestFootnoteIDsAreUnique(t *testing.T) {
	out, err := RenderBody("A[^1]\n\n::: notebox\nB[^1]\n\n[^1]: Inner\n:::\n\nC[^1]\n\n[^1]: Outer\n")
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, m := range regexp.MustCompile(` id="([^"]+)"`).FindAllStringSubmatch(out, -1) {
		if seen[m[1]] {
			t.Errorf("id %s used twice:\n%s", m[1], out)
		}
		seen[m[1]] = true
	}
	if strings.Count(out, "Inner") != 1 || strings.Count(out, "Outer") != 2 {
		t.Errorf("each text needs its own note:\n%s", out)
	}
}
