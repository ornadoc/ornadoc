package site

import (
	"errors"
	"testing"
)

// Every item runs even when some fail, and errors keep the order of items.
func TestInParallel(t *testing.T) {
	items := make([]string, 100)
	for i := range items {
		items[i] = "ok"
	}
	items[3], items[90] = "a", "b"
	ran := make(chan string, len(items))
	err := inParallel(items, func(s string) error {
		ran <- s
		if s == "ok" {
			return nil
		}
		return errors.New(s)
	})
	if len(ran) != len(items) {
		t.Errorf("ran %d of %d items", len(ran), len(items))
	}
	if err == nil || err.Error() != "a\nb" {
		t.Errorf("err = %v, want a then b", err)
	}
	if err := inParallel(nil, nil); err != nil {
		t.Errorf("no items: %v", err)
	}
}
