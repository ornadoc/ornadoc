package parallel

import (
	"sync/atomic"
	"testing"
)

func TestDo(t *testing.T) {
	const n, limit = 100, 3
	var ran [n]atomic.Int32
	var now, most atomic.Int32
	Do(n, limit, func(i int) {
		most.Store(max(most.Load(), now.Add(1)))
		ran[i].Add(1)
		now.Add(-1)
	})
	for i := range ran {
		if got := ran[i].Load(); got != 1 {
			t.Errorf("item %d ran %d times, want once", i, got)
		}
	}
	if most.Load() > limit {
		t.Errorf("%d ran at once, want at most %d", most.Load(), limit)
	}
	Do(0, limit, func(int) { t.Error("ran an item of an empty list") })
}
