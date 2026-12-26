package core

import (
	"slices"
	"testing"
)

func TestMissingAnchors(t *testing.T) {
	for name, tt := range map[string]struct {
		src  string
		want []string
	}{
		"broken":           {"## Real\n\n[a](#gone) [b](#gone) [c](#real)\n", []string{"#gone"}},
		"block id":         {"::: notebox id:mine\nx\n:::\n\n[a](#mine)\n", nil},
		"repeated heading": {"## A\n\n## A\n\n[a](#a-1) [b](#a-2)\n", []string{"#a-2"}},
		"page id":          {"[a](#page-doc)\n", nil},
		"browser anchors":  {"[a](#) [b](#top) [c](#:~:text=hi) [d](#real:~:text=hi)\n\n## Real\n", nil},
		"footnotes":        {"A[^1]\n\n[^1]: Note\n", nil},
		"code":             {"`[a](#gone)`\n\n```\nhref=\"#gone\" id=\"x\"\n```\n", nil},
		"slide numbers":    {"---\nlayout: slides\n---\n## One\n\n[a](#2) [b](#gone)\n", []string{"#gone"}},
		"number elsewhere": {"[a](#2)\n", []string{"#2"}},
	} {
		r, err := RenderWith([]byte(tt.src), Options{Page: "doc.orna"})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !slices.Equal(r.MissingAnchors, tt.want) {
			t.Errorf("%s: got %q, want %q", name, r.MissingAnchors, tt.want)
		}
	}
}
