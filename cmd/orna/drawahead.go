package main

import (
	"cmp"
	"hash/maphash"
	"io"
	"slices"
	"sync/atomic"

	"github.com/ornadoc/ornadoc"
	"github.com/ornadoc/ornadoc/internal/parallel"
)

// pngFunc draws a page that shows one chart, diagram or picture.
type pngFunc func(page []byte) ([]byte, error)

// pngsFunc draws up to ornadoc.MaxPNGs pages; the picture of one that shows nothing is nil.
type pngsFunc func(pages [][]byte) ([][]byte, error)

// drawAhead runs build, which asks for its pictures one by one, with several
// drawn at a time. If there are any, it builds twice: the first build only
// tells which pages to draw, the second gets the pictures and reports to r.
func drawAhead(build func(pngFunc, *report) ([]byte, error), pngs pngsFunc, r *report) ([]byte, error) {
	var (
		pages [][]byte
		index = map[uint64]int{} // of a page, by its hash
		seed  = maphash.MakeSeed()
		first = newReport(io.Discard)
	)
	data, err := build(func(page []byte) ([]byte, error) {
		key := maphash.Bytes(seed, page)
		if _, ok := index[key]; !ok {
			index[key] = len(pages)
			pages = append(pages, page)
		}
		return nil, ornadoc.ErrEmptyDrawing // the error that pageDrawer goes on after
	}, first)
	if err != nil {
		return nil, err
	}
	if len(pages) == 0 && len(first.Warnings) == 0 {
		return data, nil // nothing to draw or report: this is the file
	}
	pictures, failed := drawPages(pages, pngs)
	return build(func(page []byte) ([]byte, error) {
		i, ok := index[maphash.Bytes(seed, page)]
		switch {
		case ok && pictures[i] != nil:
			return pictures[i], nil
		case failed != nil:
			return nil, failed
		}
		return nil, ornadoc.ErrEmptyDrawing
	}, r)
}

// drawPages spreads the pages evenly over a few Chromes. After an error, which
// means that Chrome does not work, it starts no more.
func drawPages(pages [][]byte, pngs pngsFunc) ([][]byte, error) {
	size := min(max((len(pages)+parallel.Chromes()-1)/parallel.Chromes(), 1), ornadoc.MaxPNGs)
	batches := slices.Collect(slices.Chunk(pages, size))
	pictures, errs := make([][]byte, len(pages)), make([]error, len(batches))
	var broken atomic.Bool
	parallel.Do(len(batches), parallel.Chromes(), func(i int) {
		if broken.Load() {
			return
		}
		out, err := pngs(batches[i])
		if err != nil {
			errs[i] = err
			broken.Store(true)
			return
		}
		copy(pictures[i*size:], out)
	})
	return pictures, cmp.Or(errs...)
}
