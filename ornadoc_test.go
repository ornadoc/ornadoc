package ornadoc

import (
	"strings"
	"testing"
)

func TestRender(t *testing.T) {
	tests := []struct {
		name    string
		src     string
		want    []string // substrings that must appear
		notWant []string
		wantErr string
	}{
		{name: "plain markdown", src: "# Hi\n\n**bold** | a\n", want: []string{`<h1 id="hi">Hi</h1>`, "<strong>bold</strong>"}},
		{name: "gfm table", src: "| a | b |\n|---|---|\n| 1 | 2 |\n", want: []string{"<table>", "<td>1</td>"}},
		{name: "box with title", src: "::: box warning title=\"Heads up\"\nBe **careful**\n:::\n",
			want: []string{`class="orna-box warning"`, `<div class="orna-title">Heads up</div>`, "<strong>careful</strong>"}},
		{name: "nested grid of cards", src: "::: grid 2\n::: card title=A\none\n:::\n::: card title:B background-color:#eef\ntwo\n:::\n:::\n",
			want: []string{`class="orna-grid" style="--cols:2;--col-min:0"`, `<div class="orna-card"><div class="orna-title">A</div>`, `style="background-color:#eef"`}},
		{name: "title renders inline", src: "::: card title:\"**Q1** <b> :kbd[K]\"\nx\n:::\n::: card title:\"# not a heading\"\nx\n:::\n",
			want: []string{`<div class="orna-title"><strong>Q1</strong> &lt;b&gt; <kbd class="orna-kbd">K</kbd></div>`, `<div class="orna-title"># not a heading</div>`}},
		{name: "section background", src: "::: section background:\"linear-gradient(135deg, #667eea, #764ba2)\" color: white;\nHi\n:::\n",
			want: []string{`background:linear-gradient(135deg, #667eea, #764ba2);color:white`}},
		{name: "directive inside code fence is literal", src: "```\n::: box\n```\n", want: []string{"::: box"}, notWant: []string{"orna-box"}},
		{name: "nested fences stay literal", src: "````\n```\n::: box\n```\n::: box\n````\n", notWant: []string{"orna-box"}},
		{name: "pagebreak is void", src: "a\n::: pagebreak\nb\n", want: []string{`class="orna-break orna-pagebreak"`, "<p>b</p>"}},
		{name: "raw html escaped", src: "<script>alert(1)</script>\n", notWant: []string{"<script>alert"}},
		{name: "title attr escaped", src: "::: card title=\"<b>x</b>\"\nhi\n:::\n", want: []string{"&lt;b&gt;x&lt;/b&gt;"}},
		{name: "bar chart", src: "::: chart bar title=Sales\nlabels: Q1, Q2\nA: 1, 2\nB: 3, 4\n:::\n",
			want: []string{"<svg", "<title>Sales</title>", ">Q1</text>", "<rect"}},
		{name: "pie chart", src: "::: chart pie\nApples: 30\nPears: 10\n:::\n", want: []string{"<path", "Apples (75%)"}},
		{name: "line chart", src: "::: chart line\nlabels: a, b\nS: 1, 2\n:::\n", want: []string{"<polyline"}},
		{name: "button", src: "::: button href:https://x.io background-color:#6366f1\nGet <started>\n:::\n",
			want: []string{`<a class="orna-button" href="https://x.io" style="background-color:#6366f1">Get &lt;started&gt;</a>`}},
		{name: "button in a new tab", src: "::: button new-tab href:/a.pdf\nPDF\n:::\n",
			want: []string{`<a class="orna-button" href="/a.pdf" target="_blank" rel="noopener">PDF</a>`}},
		{name: "button sizes", src: "::: button small href:/a\na\n:::\n::: button big new-tab href:/b\nb\n:::\n::: button medium href:/c\nc\n:::\n",
			want: []string{`<a class="orna-button orna-button-small" href="/a">a</a>`,
				`<a class="orna-button orna-button-big" href="/b" target="_blank" rel="noopener">b</a>`, `<a class="orna-button" href="/c">c</a>`}},
		{name: "button unknown word", src: "::: button newtab href:/a.pdf\nPDF\n:::\n", wantErr: `unknown option "newtab"`},
		{name: "button js link", src: "::: button href=javascript:alert(1)\nx\n:::\n", wantErr: "unsafe link"},
		{name: "alert alias", src: "::: alert danger\nx\n:::\n", want: []string{`orna-box danger`}},
		{name: "unknown block", src: "x\n::: nope\n:::\n", wantErr: "line 2: unknown block \"nope\""},
		{name: "unclosed block", src: "::: box\nhi\n", wantErr: "missing closing :::"},
		{name: "css injection", src: "::: card background:\"red;}</style><script>\"\nx\n:::\n", wantErr: "unsafe CSS value"},
		{name: "url in css value", src: "::: card background:url(x)\nx\n:::\n", wantErr: "unsafe CSS value"},
		{name: "javascript image", src: "::: section background-image:javascript:alert(1)\nx\n:::\n", wantErr: "unsafe image URL"},
		{name: "css-like props", src: "::: card background-color:#eff color: #000; border-radius:12px\nx\n:::\n",
			want: []string{`style="background-color:#eff;border-radius:12px;color:#000"`}},
		{name: "background image url form", src: "::: section background-image:url('img/hero.jpg')\nx\n:::\n",
			want: []string{`style="background-image:url(&#34;img/hero.jpg&#34;)"`}},
		{name: "unknown property", src: "::: card backgroud-color:#eff\nx\n:::\n", wantErr: `unknown property "backgroud-color"`},
		{name: "bad box type", src: "::: box purple\nx\n:::\n", wantErr: "unknown box type"},
		{name: "chart length mismatch", src: "::: chart\nlabels: a, b\nS: 1\n:::\n", wantErr: "has 1 values, expected 2"},
		{name: "bar chart negative", src: "::: chart bar\nlabels: a, b\nP: -5, 10\n:::\n", want: []string{"<rect", ">-5</text>"}},
		{name: "pie negative", src: "::: chart pie\nA: -1\nB: 2\n:::\n", wantErr: "need non-negative values"},
		{name: "stacked negative", src: "::: chart bar stacked\nlabels: a\nP: -1\n:::\n", wantErr: "stacked charts need non-negative"},
		{name: "chart not a number", src: "::: chart\nA: x\n:::\n", wantErr: `"x" is not a number`},
		{name: "error line inside nested", src: "::: box\nok\n::: bogus\n:::\n:::\n", wantErr: "line 3: unknown block"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := RenderBody(tt.src)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("want error %q, got %v", tt.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			for _, w := range tt.want {
				if !strings.Contains(got, w) {
					t.Errorf("missing %q in\n%s", w, got)
				}
			}
			for _, w := range tt.notWant {
				if strings.Contains(got, w) {
					t.Errorf("unexpected %q in\n%s", w, got)
				}
			}
		})
	}
}

func TestFrontMatterPage(t *testing.T) {
	out, err := Render([]byte("---\ntitle: My <Doc>\ntheme:\n  background-color: #0f172a\n  background-image: img/bg.jpg\n---\n# Hi\n::: bogus\n"))
	if err == nil || !strings.Contains(err.Error(), "line 8:") {
		t.Fatalf("want line 8 error, got %v", err)
	}
	out, err = Render([]byte("---\ntitle: My <Doc>\ntheme:\n  background-color: #0f172a\n  background-image: img/bg.jpg\n---\n# Hi\n"))
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{"<title>My &lt;Doc&gt;</title>", "--page-bg:#0f172a", `--page-image:url("img/bg.jpg")`, `<h1 id="hi">`} {
		if !strings.Contains(string(out), w) {
			t.Errorf("missing %q", w)
		}
	}
	if _, err := Render([]byte("---\ntheme:\n  background-color: red;}body{x\n---\n")); err == nil {
		t.Error("want unsafe front matter error")
	}
}

func TestPageBackgroundImage(t *testing.T) {
	out, err := Render([]byte("---\ntheme:\n  background-image: tile.png\n  background-size: 40px\n  background-repeat: repeat\n  background-attachment: scroll\n---\n# Hi\n"))
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{"--page-size:40px", "--page-repeat:repeat", "--page-attach:scroll",
		// PDF: the image is drawn on the sheet, so it covers the margins too
		`background-image:url("tile.png");background-size:40px;background-position:center;background-repeat:repeat;`,
		"@media print{html{background:none}}"} {
		if !strings.Contains(string(out), w) {
			t.Errorf("missing %q", w)
		}
	}
	// no image: the page keeps painting its own background (gradients can't go on the sheet)
	out, err = Render([]byte("---\ntheme:\n  background: linear-gradient(#000, #fff)\n---\n"))
	if err != nil || strings.Contains(string(out), "html{background:none}") {
		t.Errorf("gradient page: err %v, print rule clears the page background", err)
	}
	for _, bad := range []string{"background-image: javascript:alert(1)", "background-size: 1px;}html{x", "background-repeat: \"a{\""} {
		if _, err := Render([]byte("---\nbackground-image: a.png\n" + bad + "\n---\n")); err == nil {
			t.Errorf("%s: want error", bad)
		}
	}
}

func TestCustomDirective(t *testing.T) {
	Register("shout", Directive{Render: func(ctx *Context, b *Block) (string, error) {
		inner, err := ctx.Inner(b)
		return "<div class=shout>" + strings.ToUpper(inner) + "</div>", err
	}})
	got, err := RenderBody("::: shout\nhello\n:::\n")
	if err != nil || !strings.Contains(got, "<P>HELLO</P>") {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestCustomPropertyAndBlockCSS(t *testing.T) {
	RegisterProperty("glow", func(v string) (string, error) {
		v, err := CSSValue(v)
		return "box-shadow:0 0 12px " + v, err
	})
	Register("note2", Directive{Options: []string{"title"}, CSS: ".note2{x:y}",
		Render: func(ctx *Context, b *Block) (string, error) {
			style, err := b.Style()
			return `<div class="orna-title">` + b.Attrs["title"] + `</div><div` + style + `></div>`, err
		}})
	out, err := Render([]byte("::: note2 title:Hi glow:#f0f\nx\n:::\n"))
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{`style="box-shadow:0 0 12px #f0f"`, ".note2{x:y}", `<div class="orna-title orna-note2">Hi</div>`} {
		if !strings.Contains(string(out), w) {
			t.Errorf("missing %q", w)
		}
	}
	if _, err := RenderBody("::: grid title:x\n:::\n"); err == nil || !strings.Contains(err.Error(), `unknown property "title"`) {
		t.Errorf("grid should reject title option, got %v", err)
	}
}
