package core

import "testing"

func TestScrollTables(t *testing.T) {
	const open, end = `<div class="orna-wide"><table>` + "\n", "</table>\n</div>"
	for in, want := range map[string]string{
		"a<table>\n1</table>\nb<table>\n2</table>\nc": "a" + open + "1" + end + "b" + open + "2" + end + "c",
		"<table><tr></table>\n":                       "<table><tr></table>\n", // a fence's own table
		"a<table>\n1":                                 "a<table>\n1",
		"":                                            "",
	} {
		if got := scrollTables(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}
