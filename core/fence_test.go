package core

import "testing"

// As in CommonMark: a closing fence has nothing after its marker.
func TestFenceCloses(t *testing.T) {
	for _, tc := range []struct{ line, open, want string }{
		{"```", "```", ""},
		{"  ````  ", "```", ""},
		{"```js", "```", "```"},
		{"~~~", "```", "```"},
		{"``", "```", "```"},
		{"```js", "", "```"},
	} {
		if got := Fence(tc.line, tc.open); got != tc.want {
			t.Errorf("Fence(%q, %q) = %q, want %q", tc.line, tc.open, got, tc.want)
		}
	}
}
