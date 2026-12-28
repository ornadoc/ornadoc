package core

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFilesReadsOnce(t *testing.T) {
	dir := t.TempDir()
	csv := filepath.Join(dir, "n.csv")
	put := func(text string) {
		t.Helper()
		if err := os.WriteFile(csv, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	o := Options{Dir: dir}
	c := newContext(o, nil)
	if _, err := c.ReadFile("n.csv"); err == nil {
		t.Fatal("want an error: there is no file yet")
	}
	put("old") // an error is not remembered
	if b, err := c.ReadFile("n.csv"); err != nil || string(b) != "old" {
		t.Fatalf("got %q, %v", b, err)
	}
	put("new")
	for _, name := range []string{"n.csv", "./n.csv", "/n.csv"} {
		if b, err := c.ReadFile(name); err != nil || string(b) != "old" {
			t.Errorf("%s: one page must see one version of a file, got %q, %v", name, b, err)
		}
		if _, ok := c.deps.Files[name]; !ok {
			t.Errorf("%s is not in the page's Deps", name)
		}
	}
	if c.deps.Unchanged(o) {
		t.Error("the file changed since the page read it")
	}
	if b, err := newContext(o, nil).ReadFile("n.csv"); err != nil || string(b) != "new" {
		t.Errorf("the next render must read the file again, got %q, %v", b, err)
	}
}
