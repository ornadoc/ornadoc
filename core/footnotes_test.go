package core

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"
)

func init() {
	Register("notetitle", Directive{Options: []string{"title"}, Render: func(c *Context, b *Block) (string, error) { return c.Inline(b.Attrs["title"]) }})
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
	if strings.Count(out, "Inner") != 1 || strings.Count(out, "Outer") != 1 {
		t.Errorf("each text needs its own note:\n%s", out)
	}
}

// Blocks between the paragraphs must not split the notes: one list, at the end,
// numbered through, and a source cited twice keeps its number.
func TestFootnotesMakeOneList(t *testing.T) {
	out, err := RenderBody("A[^a]\n\n::: notebox\nB[^b]\n:::\n\nC[^c] D[^a] Wow![^b]\n\n[^a]: Source A\n[^b]: Source B\n[^c]: Source C, see[^d]\n[^d]: Source D\n\n[^unused]: Nobody\n")
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(out, `class="footnotes"`); n != 1 {
		t.Errorf("%d lists of notes, want 1", n)
	}
	last := strings.Index(out, `class="footnotes"`)
	for _, w := range []string{
		`A<sup id="fnref:1"><a href="#fn:1"`, `B<sup id="fnref:2"><a href="#fn:2"`, `C<sup id="fnref:3"><a href="#fn:3"`,
		`D<sup id="fnref1:1"><a href="#fn:1"`, `Wow!<sup id="fnref1:2"><a href="#fn:2"`,
	} {
		if i := strings.Index(out, w); i < 0 || i > last {
			t.Errorf("missing %s before the list", w)
		}
	}
	list := out[last:]
	for _, w := range []string{"<li id=\"fn:1\">\n<p>Source A&#160;<a href=\"#fnref:1\"", `href="#fnref1:1"`, "<li id=\"fn:2\">\n<p>Source B", "<li id=\"fn:4\">\n<p>Source D"} {
		if !strings.Contains(list, w) {
			t.Errorf("missing %s", w)
		}
	}
	if strings.Contains(out, "[^") || strings.Contains(out, "Nobody") {
		t.Error("a note or reference was left as text")
	}
	if t.Failed() {
		t.Log(out)
	}
}

// Notes defined in a block are listed there, with numbers of their own.
func TestFootnotesInABlock(t *testing.T) {
	out, err := RenderBody("A[^1]\n\n::: notebox\nB[^1]\n\n[^1]: Inner\n:::\n\nC[^2]\n\n[^1]: Outer\n[^2]: Other\n")
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{"<li id=\"fn:2\" value=\"2\">\n<p>Inner", "<li id=\"fn:1\">\n<p>Outer", "<li id=\"fn:3\" value=\"3\">\n<p>Other"} {
		if !strings.Contains(out, w) {
			t.Errorf("missing %s in\n%s", w, out)
		}
	}
}

// Notes hold more than a line of text, and mistakes in them name their line.
func TestFootnoteContent(t *testing.T) {
	out, err := RenderBody("A[^1]\n\n[^1]: First\n\n    - one\n    - two\n\n    ```notedata\n    x\n    ```\n\nAfter\n")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "<li>one</li>") || !strings.Contains(out, "<hr class") || strings.Index(out, "After") > strings.Index(out, "First") {
		t.Errorf("note content lost:\n%s", out)
	}
	// Definitions inside a quote stay with goldmark, which numbers them by themselves.
	out, err = RenderBody("A[^1]\n\n> Q[^q]\n>\n> [^q]: Quoted\n\n[^1]: Text\n")
	if err != nil || strings.Contains(out, "[^") || !strings.Contains(out, "Quoted") {
		t.Errorf("note in a quote lost: %v\n%s", err, out)
	}
}

// A reference that is not shown must not leave a note, or a link back to nothing.
func TestFootnoteReferencesNotShown(t *testing.T) {
	for name, tt := range map[string]struct {
		src   string
		notes int // notes listed
	}{
		"title shown as text": {"::: notetitle title:\"- A[^1]\"\n:::\n\n[^1]: Note\n", 0},
		"title":               {"::: notetitle title:\"A[^1]\"\n:::\n\n[^1]: Note\n", 1},
		"title and text":      {"A[^1]\n\n::: notetitle title:\"- B[^1] C[^2]\"\n:::\n\nD[^3]\n\n[^1]: Note\n[^2]: Two\n[^3]: Three\n", 2},
		"image description":   {"![alt[^1]](x.png)\n\n[^1]: Note\n", 0},
	} {
		r, err := RenderWith([]byte(tt.src), Options{})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if n := strings.Count(string(r.HTML), `<li id="fn:`); n != tt.notes || r.MissingAnchors != nil {
			t.Errorf("%s: %d notes, want %d; dead links %q\n%s", name, n, tt.notes, r.MissingAnchors, r.HTML)
		}
	}
}

// Documents may come from strangers: no input may take more than linear time.
func TestFootnotesAndAnchorsStayFast(t *testing.T) {
	var links strings.Builder
	for i := range 100_000 {
		fmt.Fprintf(&links, "[a](#x%d) ", i)
	}
	for name, src := range map[string]string{
		"unclosed references": strings.Repeat("[^", 40_000),
		"broken anchors":      links.String(),
	} {
		start := time.Now()
		if _, err := RenderWith([]byte(src), Options{}); err != nil {
			t.Fatal(err)
		}
		if d := time.Since(start); d > 5*time.Second { // well under a second when linear
			t.Errorf("%s took %v", name, d)
		}
	}
}

// A ::: that closes nothing is text: blocks after it still keep their own footnotes.
func TestFootnotesAfterStrayClose(t *testing.T) {
	out, err := RenderBody(":::\n\n::: notebox\nin[^1]\n\n[^1]: inside\n:::\n\nout[^1]\n\n[^1]: outside\n")
	if err != nil || !strings.Contains(out, "inside") || !strings.Contains(out, "outside") {
		t.Errorf("err %v:\n%s", err, out)
	}
}
