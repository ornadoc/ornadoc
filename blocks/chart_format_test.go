package blocks

import (
	"strings"
	"testing"

	"github.com/ornadoc/ornadoc/core"
)

func TestChartFormat(t *testing.T) {
	render := func(src string) string {
		t.Helper()
		out, err := core.RenderBody("::: chart " + src + "\n:::\n")
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	for src, want := range map[string][]string{
		"bar format:\"$0a\" lines:\"Goal: 1250000\" stats:average\nA: 1234567\nB: 0": {">$500k<", ">$1M<", ">$1.5M<", ">Goal $1.25M<", ">Average $617k<", "<title>$1,234,567<"},
		"line format:\"0,0 €\" lines:\"Goal: 5000\"\nA: 1000\nB: 2000":               {">Goal 5,000 €<", ">2,000 €<"},
		"scatter format:\"$0,0\"\nA: 1000 2000, 2000 3000":                           {">$2,000<", ">1000<", "A (1000, $2,000)<"},
		"pie format:\"$0,0\"\nA: 1000\nB: 1000":                                      {"A $1,000<"},
		"bar format:\"<b>0</b>\"\nA: 1":                                              {"&lt;b&gt;1&lt;/b&gt;"},
	} {
		out := render(src)
		for _, w := range want {
			if !strings.Contains(out, w) {
				t.Errorf("%q: missing %q in %s", src, w, out)
			}
		}
		if strings.Contains(out, "<b>") {
			t.Errorf("%q: HTML from the format got into the page", src)
		}
	}
	// A long value keeps its unit when the name in front of it is shortened.
	out := render("bar format:\"0,0 kg\" lines:\"" + strings.Repeat("long ", 20) + ": 5000\"\nA: 1")
	if !strings.Contains(out, "… 5,000 kg<") {
		t.Errorf("the value of a line was cut: %s", out)
	}
	if _, err := core.RenderBody("::: chart bar format:nope\nA: 1\n:::\n"); err == nil || !strings.Contains(err.Error(), "$0,0") {
		t.Errorf("want an error with an example, got %v", err)
	}
}
