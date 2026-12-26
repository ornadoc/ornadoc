package main

import (
	"fmt"
	"io"

	"github.com/ornadoc/ornadoc/site"
)

// check renders every file without writing output and reports each result.
// It returns the number of failing files.
func check(files []string, root string, w io.Writer) int {
	failed := 0
	for _, f := range files {
		if isDir(f) {
			n, err := site.Check(f, w)
			failed += n
			if err != nil {
				failed++
				fmt.Fprintf(w, "FAIL %s: %v\n", f, err)
			}
			continue
		}
		r, err := renderDoc(f, "", root)
		if err != nil {
			failed++
			fmt.Fprintf(w, "FAIL %s: %v\n", f, err)
			continue
		}
		found := site.Lint(f, r)
		if len(found.Errors) > 0 {
			failed++
		}
		found.Print(w, f)
	}
	return failed
}
