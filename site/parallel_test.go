package site

import (
	"sync/atomic"
	"testing"
)

func TestInParallel(t *testing.T) {
	const n = 100
	var ran [n]atomic.Int32
	inParallel(n, func(i int) { ran[i].Add(1) })
	for i := range ran {
		if got := ran[i].Load(); got != 1 {
			t.Errorf("item %d ran %d times, want once", i, got)
		}
	}
	inParallel(0, func(int) { t.Error("ran an item of an empty list") })
}
