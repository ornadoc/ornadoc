package pptx

import (
	"strings"
	"testing"

	"github.com/ornadoc/ornadoc/core"
)

// Text inside lists and quotes was once dropped or run together.
func TestNestedBlocks(t *testing.T) {
	t.Setenv("ORNA_CONFIG", "")
	tests := []struct{ name, src, want string }{
		{"code in a list", "- item\n\n  ```go\n  x := 1\n  y := 2\n  ```\n- next\n", "• item|x := 1|y := 2|• next"},
		{"second paragraph has no bullet", "- one\n\n  more\n", "• one|more"},
		{"list in a quote", "> - a\n> - b\n>\n> end\n", "• a|• b|end"},
		{"code in a quote", "> ```\n> q\n> ```\n", "q"},
		{"quote in a list", "- a\n\n  > said\n", "• a|said"},
		{"nested lists", "- a\n  - b\n- c\n", "• a|• b|• c"},
		{"table in a list", "- a\n\n  | x | y |\n  |---|---|\n  | 1 | 2 |\n", "• a|x|y|1|2"},
		{"tasks", "- [ ] todo\n- [x] done\n", "• ☐ todo|• ☑ done"},
		{"numbers start", "3. c\n4. d\n", "#3 c|#3 d"},
		{"numbers go on after code", "1. a\n\n   ```\n   x\n   ```\n2. b\n3. c\n", "#1 a|x|#2 b|#2 c"},
		{"inline code is literal", "`:kbd[x]` :kbd[y] arr:a[0]\n", ":kbd[x] y arr:a[0]"},
		{"block title", "::: card title:\"C **bold** `x`\"\nin\n:::\n", "C bold x|in"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data, err := Build([]byte("---\nlayout: slides\n---\n## T\n\n"+tt.src), core.Options{})
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			s := parts(t, data)["ppt/slides/slide1.xml"]
			for _, p := range strings.Split(s, "<a:p>")[2:] { // after the title
				p, _, _ = strings.Cut(p, "</a:p>")
				line := texts(p)
				if strings.Contains(p, "<a:buChar") {
					line = "• " + line
				}
				if _, n, ok := strings.Cut(p, `<a:buAutoNum type="arabicPeriod"`); ok {
					start := "1"
					if v, ok := strings.CutPrefix(n, ` startAt="`); ok {
						start, _, _ = strings.Cut(v, `"`)
					}
					line = "#" + start + " " + line
				}
				got = append(got, line)
			}
			if strings.Join(got, "|") != tt.want {
				t.Errorf("got  %s\nwant %s", strings.Join(got, "|"), tt.want)
			}
		})
	}
}

// Without lvl, PowerPoint sees one flat list and nested items change its count.
func TestListLevels(t *testing.T) {
	t.Setenv("ORNA_CONFIG", "")
	src := "---\nlayout: slides\n---\n## T\n\n1. a\n   - sub\n2. b\n   1. x\n\n   more\n3. c\n"
	data, err := Build([]byte(src), core.Options{})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range strings.Split(parts(t, data)["ppt/slides/slide1.xml"], "<a:pPr")[2:] {
		lvl, start := "-", "-"
		if _, v, ok := strings.Cut(p, ` lvl="`); ok {
			lvl = v[:1]
		}
		if _, v, ok := strings.Cut(p, `startAt="`); ok {
			start = v[:1]
		}
		got = append(got, texts(p)+lvl+start)
	}
	if want := "a0- sub1- b02 x1- more0- c03"; strings.Join(got, " ") != want {
		t.Errorf("got %q, want %q", strings.Join(got, " "), want)
	}
}
