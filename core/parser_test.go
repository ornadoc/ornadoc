package core

import (
	"strings"
	"testing"
)

func TestParseAttrs(t *testing.T) {
	args, attrs, err := parseAttrs(` warning title="Hello world" bg: '#fff' size:12px; "quoted arg"`)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(args, "|") != "warning|quoted arg" || attrs["title"] != "Hello world" || attrs["bg"] != "#fff" || attrs["size"] != "12px" {
		t.Fatalf("args=%v attrs=%v", args, attrs)
	}
}

func TestParseAttrsSemicolon(t *testing.T) {
	_, attrs, err := parseAttrs(`delimiter:; color: #000; title:"a b";`)
	if err != nil || attrs["delimiter"] != ";" || attrs["color"] != "#000" || attrs["title"] != "a b" {
		t.Fatalf("attrs=%v err=%v", attrs, err)
	}
}

func TestSyntaxHighlighting(t *testing.T) {
	for _, lang := range []string{"go", "js", "typescript", "php", "java", "css", "html", "python", "rust", "sql", "bash", "yaml"} {
		code := "function main() { return \"x\" }"
		if lang == "html" {
			code = `<div class="a">x</div>`
		}
		got, err := RenderBody("```" + lang + "\n" + code + "\n```\n")
		if err != nil || !strings.Contains(got, `<span style="color:`) {
			t.Errorf("%s: not highlighted: %v\n%s", lang, err, got)
		}
	}
}
