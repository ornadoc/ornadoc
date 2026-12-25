package fences

import (
	"reflect"
	"testing"
)

// Empty cells of tab-separated data once vanished, moving the rest of the row one column left.
func TestTabCellsStayInTheirColumn(t *testing.T) {
	got, err := ParseCSV("\n\tQ1\tQ2\r\nCost\t\t5\nTax\t7\t\n\n", "tab")
	want := [][]string{{"", "Q1", "Q2"}, {"Cost", "", "5"}, {"Tax", "7", ""}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %q (%v), want %q", got, err, want)
	}
	got, err = ParseCSV("  a, \"b, c\"\n", ",") // control: spaces after a comma are still dropped
	if want := [][]string{{"a", "b, c"}}; err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %q (%v), want %q", got, err, want)
	}
}
