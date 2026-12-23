package ornadoc

import (
	"html"
	"strings"
	"testing"
)

// TestExtensionAPI registers one of each extension through the public API and renders them.
func TestExtensionAPI(t *testing.T) {
	Register("zzmeta", Directive{Render: func(c *Context, b *Block) (string, error) {
		return "<p>META=" + html.EscapeString(c.Meta("title")) + "|" + c.Meta("nope") + "</p>", nil
	}})
	RegisterFence("zzecho", Directive{Render: func(_ *Context, b *Block) (string, error) {
		return "<pre>ECHO:" + html.EscapeString(strings.TrimSpace(b.Body)) + "</pre>", nil
	}})
	RegisterInline("zzshout", Directive{Render: func(_ *Context, b *Block) (string, error) {
		return "<b>" + html.EscapeString(strings.ToUpper(b.Body)) + "</b>", nil
	}})

	out, err := Render([]byte("---\ntitle: My <Doc>\n---\n::: zzmeta\n:::\n\n```zzecho\n<hi>\n```\n\nSay :zzshout[hello] now\n"))
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{"META=My &lt;Doc&gt;|</p>", ">ECHO:&lt;hi&gt;</pre>", "<b>HELLO</b>"} {
		if !strings.Contains(string(out), w) {
			t.Errorf("missing %q", w)
		}
	}
}

func TestCSSValue(t *testing.T) {
	tests := []struct {
		in      string
		wantErr bool
	}{
		{"#fff", false},
		{"12px", false},
		{"linear-gradient(135deg, #667eea, #764ba2)", false},
		{"red;}</style><script>", true},
		{"url(x)", true},
		{"expression(alert(1))", true},
	}
	for _, tt := range tests {
		if _, err := CSSValue(tt.in); (err != nil) != tt.wantErr {
			t.Errorf("CSSValue(%q) err = %v, wantErr %v", tt.in, err, tt.wantErr)
		}
	}
}
