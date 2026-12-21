package core

import (
	"strings"
	"testing"
	"time"
)

// Unknown fence languages render as plain code, as the highlighter does, but
// without chroma's slow filename search on every block.
func TestHighlightUnknownLanguage(t *testing.T) {
	for _, tc := range []struct{ src, want string }{
		{"```nolang\na <b>\n```\n", "<pre><code class=\"language-nolang\">a &lt;b&gt;\n</code></pre>\n"},
		{"```\nplain\n```\n", "<pre><code>plain\n</code></pre>\n"},
		{"```go\nfunc f() {}\n```\n", `<span style="color:#ff7b72">func</span>`},
	} {
		got, err := RenderBody(tc.src)
		if err != nil || !strings.Contains(got, tc.want) {
			t.Errorf("%q:\n got %q\nwant %q (%v)", tc.src, got, tc.want, err)
		}
	}
	src := strings.Repeat("```nolang\nx\n```\n\n", 50)
	start := time.Now()
	if _, err := RenderBody(src); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d > 100*time.Millisecond { // was ~7 ms a block
		t.Errorf("50 unknown-language blocks took %s", d)
	}
}
