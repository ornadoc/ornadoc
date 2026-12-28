package core

import (
	"cmp"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// File is the content of a file and its hash. Files shares Data: do not change it.
type File struct {
	Data []byte
	Hash FileHash
}

// Files reads the files one document refers to, each only once: ten charts of
// a big CSV file read and hash it once, and all see the same version of it.
type Files struct {
	dir, root string
	read      map[string]File // by real path
}

// NewFiles returns a reader for one render of a document with options o.
func NewFiles(o Options) *Files {
	return &Files{dir: o.Dir, root: cmp.Or(o.Root, o.Dir), read: map[string]File{}}
}

// File reads a file. Relative names resolve from the document's folder, names
// starting with / from the root (the site root, or the document's folder).
// Reads never leave the root, symlinks included, and never touch hidden
// files or folders (.env, .git), which hold secrets.
func (f *Files) File(name string) (File, error) {
	real, err := f.resolve(name)
	if err != nil {
		return File{}, err
	}
	if file, ok := f.read[real]; ok {
		return file, nil
	}
	data, err := os.ReadFile(real)
	if err != nil {
		return File{}, err
	}
	file := File{data, sha256.Sum256(data)}
	f.read[real] = file
	return file, nil
}

// resolve returns the real path of a file the document may read.
func (f *Files) resolve(name string) (string, error) {
	if f.dir == "" {
		return "", fmt.Errorf("cannot read %q: file references need a document file (not stdin)", name)
	}
	root, err := filepath.EvalSymlinks(f.root)
	if err != nil {
		return "", err
	}
	full := filepath.Join(f.dir, filepath.FromSlash(name))
	if strings.HasPrefix(name, "/") {
		full = filepath.Join(f.root, filepath.FromSlash(name))
	}
	real, err := filepath.EvalSymlinks(full)
	if err != nil {
		return "", fmt.Errorf("%q: file not found", name)
	}
	rel, err := filepath.Rel(root, real)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("%q is outside the document folder", name)
	}
	if hidden(filepath.Clean(filepath.FromSlash(name))) || hidden(rel) {
		return "", fmt.Errorf("%q is a hidden file; documents cannot read hidden files or folders", name)
	}
	return real, nil
}

// hidden reports whether any part of path starts with a dot (".." excepted).
func hidden(path string) bool {
	for part := range strings.SplitSeq(filepath.ToSlash(path), "/") {
		if strings.HasPrefix(part, ".") && part != "." && part != ".." {
			return true
		}
	}
	return false
}
