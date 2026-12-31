// Package parallel runs work side by side.
package parallel

import (
	"runtime"
	"sync"
)

// Chromes is how many browsers run at once. Each one takes hundreds of
// megabytes, and more than four are hardly faster.
func Chromes() int { return min(4, runtime.NumCPU()) }

// Do calls fn(0) to fn(n-1), at most limit at a time, and waits for them all.
// Each call keeps its result at its own index, so order is stable.
func Do(n, limit int, fn func(i int)) {
	sem := make(chan struct{}, limit)
	var wg sync.WaitGroup
	for i := range n {
		sem <- struct{}{}
		wg.Go(func() {
			defer func() { <-sem }()
			fn(i)
		})
	}
	wg.Wait()
}
