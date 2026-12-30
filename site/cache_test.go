package site

import (
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/ornadoc/ornadoc/core"
)

// tree reads every file under dir, by path.
func tree(t *testing.T, dir string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			rel, _ := filepath.Rel(dir, p)
			files[rel] = read(t, p)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// rebuilt lists the pages renderPages renders again, for a build into out with cache.
func rebuilt(t *testing.T, src, out string, cache *Cache) []string {
	t.Helper()
	routes, err := LoadRoutes(src)
	if err != nil {
		t.Fatal(err)
	}
	rels, _ := pageFiles(src, "")
	names := []string{}
	for _, r := range renderPages(src, out, rels, routes, true, cache) {
		if !r.unchanged {
			names = append(names, filepath.ToSlash(r.rel))
		}
	}
	return names
}

// After any change, an incremental build renders the pages the change affects
// and no others, and its output and warnings are those of a full build.
func TestIncrementalBuild(t *testing.T) {
	t.Setenv("ORNA_CONFIG", "")
	src, out := t.TempDir(), filepath.Join(t.TempDir(), "out")
	file, key := filepath.Join(t.TempDir(), "cache", "site"), "v1"
	head := ""                      // what a plugin's head command prints
	t.Cleanup(func() { head = "" }) // the hook stays for the other tests
	core.RegisterHeadHook("cachetest", func(string, string) (string, error) { return head, nil })

	write(t, src, ".ornarc", "vars:\n  who: Ann\n")
	write(t, src, "_nav.orna", "::: include file:/_deep.orna\n")
	write(t, src, "_deep.orna", "[Guide](/docs/guide.orna)\n")
	write(t, src, "index.orna", "::: include file:/_nav.orna\n\n# Home of {{who}}\n\n![x](img/a.png)\n")
	write(t, src, "docs/guide.orna", "# Guide\n\n## Start\n\n```math\nx\n```\n")
	write(t, src, "docs/data.orna", "::: chart bar src:data.csv\n:::\n\n```math\ny\n```\n")
	write(t, src, "docs/data.csv", "x,a\nQ1,1\n")
	write(t, src, "links.orna", "[a](docs/guide.orna#start) [b](new.orna) [folder](more/)\n")
	write(t, src, "blog/index.orna", "::: pages\n")
	write(t, src, "blog/one.orna", "# One\n")
	write(t, src, "img/a.png", "png")
	write(t, src, "draft.orna", "---\ndraft: true\n---\n# Draft\n")

	rm := func(name string) {
		t.Helper()
		if err := os.Remove(name); err != nil {
			t.Fatal(err)
		}
	}
	all := []string{"blog/index.orna", "blog/one.orna", "docs/data.orna", "docs/guide.orna", "draft.orna", "index.orna", "links.orna"}
	const always = "blog/index.orna" // it lists a folder
	for _, step := range []struct {
		name   string
		change func()
		want   []string // the pages to render, besides always; nil: every page there is
	}{
		{"first build", func() {}, nil},
		{"nothing", func() {}, []string{}},
		{"page", func() { write(t, src, "blog/one.orna", "# Two\n") }, []string{"blog/one.orna"}},
		{"nested include", func() { write(t, src, "_deep.orna", "[The guide](/docs/guide.orna)\n") }, []string{"index.orna"}},
		{"data file", func() { write(t, src, "docs/data.csv", "x,a\nQ1,2\n") }, []string{"docs/data.orna"}},
		{"image gone", func() { rm(filepath.Join(src, "img/a.png")) }, []string{"index.orna"}},
		{"image back", func() { write(t, src, "img/a.png", "png") }, []string{"index.orna"}},
		{"image content", func() { write(t, src, "img/a.png", "png 2") }, []string{"index.orna"}},
		{"new page that was a broken link", func() { write(t, src, "new.orna", "# New\n") }, []string{"links.orna", "new.orna"}},
		{"new index of a linked folder", func() { write(t, src, "more/index.orna", "---\npermalink: /else/\n---\n# More\n") }, []string{"links.orna", "more/index.orna"}},
		{"linked page moves", func() {
			write(t, src, "docs/guide.orna", "---\npermalink: /g/\n---\n# Guide\n\n## Start\n\n```math\nx\n```\n")
		}, []string{"docs/guide.orna", "index.orna", "links.orna"}},
		{"linked heading renamed", func() {
			write(t, src, "docs/guide.orna", "---\npermalink: /g/\n---\n# Guide\n\n## Begin\n\n```math\nx\n```\n")
		}, []string{"docs/guide.orna"}},
		{"linked page removed", func() { rm(filepath.Join(src, "docs/guide.orna")) }, []string{"index.orna", "links.orna"}},
		{"draft published", func() { write(t, src, "draft.orna", "# Draft\n") }, []string{"draft.orna"}},
		{"draft again", func() { write(t, src, "draft.orna", "---\ndraft: true\n---\n# Draft\n") }, []string{"draft.orna"}},
		{"custom.css of a folder", func() { write(t, src, "docs/custom.css", "p{color:red}") }, []string{"docs/data.orna"}},
		{"config of a folder", func() { write(t, src, "blog/.ornarc", "theme:\n  name: dark\n") }, []string{"blog/one.orna"}},
		{"custom.css", func() { write(t, src, "custom.css", "p{color:blue}") },
			[]string{"blog/one.orna", "draft.orna", "index.orna", "links.orna", "more/index.orna", "new.orna"}}, // docs has its own
		{"config", func() { write(t, src, ".ornarc", "vars:\n  who: Bob\n") },
			[]string{"docs/data.orna", "draft.orna", "index.orna", "links.orna", "more/index.orna", "new.orna"}}, // blog has its own
		{"asset hashes off", func() { write(t, src, ".ornarc", "vars:\n  who: Bob\nbuild:\n  asset-hash: false\n") }, nil}, // in blog too
		{"image content without hashes", func() { write(t, src, "img/a.png", "png 3") }, []string{}},
		{"asset hashes on", func() { write(t, src, ".ornarc", "vars:\n  who: Bob\n") }, nil},
		{"slides for a folder", func() { write(t, src, "docs/.ornarc", "layout: slides\n") }, []string{"docs/data.orna"}},
		{"custom.css of slides", func() { write(t, src, "docs/custom.css", "p{color:green}") }, []string{"docs/data.orna"}},
		{"head command", func() { head = "<meta name=x>" }, nil},
		{"output edited", func() { write(t, out, "new.html", "mine") }, []string{"new.orna"}},
		{"output deleted", func() { rm(filepath.Join(out, "index.html")) }, []string{"index.orna"}},
		{"script deleted", func() { rm(filepath.Join(out, "_orna", "fence-math.js")) }, []string{"docs/data.orna"}},
		{"another key", func() { key = "v2" }, nil},
		{"broken cache", func() { os.WriteFile(file, []byte("not a cache"), 0o600) }, nil},
	} {
		step.change()
		cache := OpenCache(file, key)
		want := step.want
		if want == nil {
			want = slices.Clone(all)
			if step.name != "first build" {
				want, _ = pageFiles(src, "")
			}
		} else {
			want = append(slices.Clone(want), always)
		}
		slices.Sort(want)
		got := rebuilt(t, src, out, cache)
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("%s: renders %q, want %q", step.name, got, want)
		}
		r, err := BuildReport(src, out, BuildOptions{Cache: cache}, io.Discard)
		if err != nil {
			t.Fatalf("%s: %v", step.name, err)
		}
		if err := cache.Save(); err != nil {
			t.Fatal(err)
		}
		fresh := t.TempDir()
		full, err := BuildReport(src, fresh, BuildOptions{}, io.Discard)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(r.Warnings, full.Warnings) || r.Files != full.Files {
			t.Errorf("%s: %+v, a full build says %+v", step.name, r, full)
		}
		if a, b := tree(t, out), tree(t, fresh); !maps.Equal(a, b) {
			for name := range b {
				if a[name] != b[name] {
					t.Errorf("%s: %s differs from a full build", step.name, name)
				}
			}
			t.Errorf("%s: %d files, a full build has %d", step.name, len(a), len(b))
		}
	}
	if st, err := os.Stat(file); err != nil || st.Mode().Perm() != 0o600 {
		t.Errorf("the cache has the text of drafts, only the user may read it: %v %v", st.Mode(), err)
	}
}

// The preview's search index renders only what changed, and finds what a full one does.
func TestCacheIndex(t *testing.T) {
	src := t.TempDir()
	for i := range 3 {
		write(t, src, fmt.Sprintf("p%d.orna", i), "# Page\n")
	}
	routes, err := LoadRoutes(src)
	if err != nil {
		t.Fatal(err)
	}
	cache := &Cache{}
	cache.Index(src, routes)
	before := cache.pages["p0.orna"].Res
	write(t, src, "p1.orna", "# Changed\n")
	if got, want := cache.Index(src, routes), Index(src, routes); !slices.Equal(got, want) || got[1].Title != "Changed" {
		t.Errorf("got %v, want %v", got, want)
	}
	if cache.pages["p0.orna"].Res != before {
		t.Error("a page that did not change rendered again")
	}
}
