package fences

import (
	"strings"
	"testing"
)

// A made-up reference must stay out of range, not overflow to a negative column.
func TestColIndex(t *testing.T) {
	for ref, want := range map[string]int{"A1": 0, "C7": 2, "AA1": 26, "XFD1": 16383, "7": 5} {
		if got := colIndex(ref, 5); got != want {
			t.Errorf("colIndex(%q) = %d, want %d", ref, got, want)
		}
	}
	for n := 4; n < 40; n++ {
		if got := colIndex(strings.Repeat("Z", n)+"1", 0); got < maxColumns {
			t.Errorf("%d letters: column %d passes the range check", n, got)
		}
	}
}
