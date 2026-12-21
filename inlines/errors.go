package inlines

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

func errUnknownWord(w string, words map[string]bool) error {
	if len(words) == 0 {
		return fmt.Errorf("unknown option %q", w)
	}
	list := slices.Sorted(maps.Keys(words))
	return fmt.Errorf("unknown option %q (use %s)", w, strings.Join(list, ", "))
}
