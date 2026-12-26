package site

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// manifestName is a hidden file in the output folder that lists what the build
// wrote, so the next build can remove pages that were deleted or became drafts
// and leave files Ornadoc did not write (CNAME, .git) alone.
const manifestName = ".orna-files"

// siteKey is the manifest's first line. Two sites built into one folder must
// not remove each other's files. A hash: the folder may be published.
func siteKey(src string) string {
	return fmt.Sprintf("# site %x", sha256.Sum256([]byte(src)))
}

// syncManifest deletes from out the files an earlier build of src wrote that
// are not in written, the pages in drafts and the folders this leaves empty,
// then records written.
func syncManifest(src, out string, written, drafts []string) error {
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	root, err := os.OpenRoot(out) // no path, symlinks included, leads outside out
	if err != nil {
		return err
	}
	defer root.Close()
	data, err := root.ReadFile(manifestName)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	stale := slices.Clone(drafts)
	if key, list, _ := strings.Cut(string(data), "\n"); key == siteKey(src) {
		stale = append(stale, strings.Split(strings.TrimSuffix(list, "\n"), "\n")...)
	}
	for _, rel := range stale {
		rel = filepath.FromSlash(rel)
		if rel == "" || slices.Contains(written, rel) {
			continue
		}
		if st, err := root.Lstat(rel); err != nil || st.IsDir() {
			continue // already gone, or not a file of ours
		}
		if err := root.Remove(rel); err != nil {
			return err
		}
		for dir := filepath.Dir(rel); dir != "."; dir = filepath.Dir(dir) {
			if st, err := root.Lstat(dir); err != nil || !st.IsDir() || root.Remove(dir) != nil {
				break // not a folder of ours, or not empty
			}
		}
	}
	var b strings.Builder
	b.WriteString(siteKey(src) + "\n")
	for _, rel := range slices.Sorted(slices.Values(written)) {
		if !strings.Contains(rel, "\n") {
			b.WriteString(filepath.ToSlash(rel) + "\n")
		}
	}
	return root.WriteFile(manifestName, []byte(b.String()), 0o644)
}
