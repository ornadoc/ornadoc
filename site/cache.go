package site

import (
	"crypto/sha256"
	"encoding/gob"
	"errors"
	"io"
	"os"
	"path"
	"path/filepath"
	"sync"

	"github.com/ornadoc/ornadoc/core"
)

// Cache keeps how the pages of a site rendered, so that a page renders again
// only when something it depends on changed. The zero value is an empty cache
// in memory, for one site; a nil *Cache renders every page.
type Cache struct {
	file, key string
	pages     map[string]cachedPage // by path from the site root
}

// cachedPage is a page as it last rendered, and what it rendered from.
type cachedPage struct {
	Source   core.FileHash
	Settings core.FileHash // see settings
	URL      string
	Outputs  map[string]core.FileHash // files the build wrote for it, by path in the output folder
	Res      *core.Result             // without HTML and Scripts, which are in Outputs
	Entry    Entry
}

// cacheFile is what Save writes.
type cacheFile struct {
	Key   string
	Pages map[string]cachedPage
}

// OpenCache reads the cache that Save wrote to file. It is empty if there is
// none, if it cannot be read or if it was saved with another key: the key
// stands for what the site does not know about, such as orna's version and the plugins.
func OpenCache(file, key string) *Cache {
	c := &Cache{file: file, key: key}
	f, err := os.Open(file)
	if err != nil {
		return c
	}
	defer f.Close()
	var saved cacheFile
	if err := gob.NewDecoder(f).Decode(&saved); err == nil && saved.Key == key {
		c.pages = saved.Pages
	}
	return c
}

// Save writes the cache to its file, readable only by the user: it has the
// text of drafts. Another build may be reading or writing it.
func (c *Cache) Save() error {
	if err := os.MkdirAll(filepath.Dir(c.file), 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(c.file), ".tmp-*") // only the user can read it
	if err != nil {
		return err
	}
	err = errors.Join(gob.NewEncoder(f).Encode(cacheFile{c.key, c.pages}), f.Close())
	if err == nil {
		err = os.Rename(f.Name(), c.file)
	}
	if err != nil {
		os.Remove(f.Name())
	}
	return err
}

// Incremental reports whether the site's config lets builds and previews
// render only the pages that changed (build: incremental-build, on by default).
func Incremental(root string) (bool, error) {
	meta, err := config(root)
	return meta["build.incremental-build"] != "false", err
}

// checker looks up pages in a cache for one build. Pages share settings and
// scripts, so it reads each only once.
type checker struct {
	cache     *Cache
	root, out string // out is "" for a preview, which writes no files
	routes    Routes
	publish   bool
	once      sync.Map // what was read -> func() core.FileHash
}

func (c *checker) hashOnce(name string, read func() core.FileHash) core.FileHash {
	f, _ := c.once.LoadOrStore(name, sync.OnceValue(read))
	return f.(func() core.FileHash)()
}

// settings identifies what the pages in a folder share: the config, custom.css
// and the plugins' head commands. A small page shows the last two. It is zero
// if that page does not render: nothing is known then, so no page is unchanged.
func (c *checker) settings(dir string) core.FileHash {
	return c.hashOnce("settings "+dir, func() core.FileHash {
		h := sha256.New()
		full := filepath.Join(c.root, dir)
		if cfg := core.ConfigPath("", full); cfg != "" {
			data, _ := os.ReadFile(cfg) // an error fails every page of the folder
			h.Write(data)
		}
		top, err := config(c.root) // its build: asset-hash counts for a folder with its own config too
		if err != nil {
			return core.FileHash{}
		}
		io.WriteString(h, top["build.asset-hash"])
		small, err := core.RenderWith([]byte("x\n"), core.Options{Dir: full, Root: c.root, Site: true,
			Page: path.Join(filepath.ToSlash(dir), "x.orna"), Pages: c.routes})
		if err != nil {
			return core.FileHash{}
		}
		h.Write(small.HTML)
		return core.FileHash(h.Sum(nil))
	})
}

// output is the hash of a file in the output folder, zero if it cannot be read.
func (c *checker) output(name string) core.FileHash {
	return c.hashOnce("output "+name, func() core.FileHash {
		data, err := os.ReadFile(filepath.Join(c.out, name))
		if err != nil {
			return core.FileHash{}
		}
		return sha256.Sum256(data)
	})
}

// find returns page rel as it last rendered, if it would render the same from
// src now and its files in the output folder are still as the build wrote them.
func (c *checker) find(rel string, src []byte) (p cachedPage, ok bool) {
	p, ok = c.cache.pages[rel]
	settings := c.settings(filepath.Dir(rel))
	if !ok || settings == (core.FileHash{}) || p.URL != c.routes[filepath.ToSlash(rel)] || p.Source != sha256.Sum256(src) || p.Settings != settings {
		return p, false
	}
	for name, hash := range p.Outputs {
		if c.output(name) != hash {
			return p, false
		}
	}
	return p, p.Res.Deps.Unchanged(pageOptions(c.root, rel, c.routes, c.publish))
}

// page is what to keep of a page that just rendered; keep adds its files.
func (c *checker) page(src []byte, r rendered) cachedPage {
	res := *r.res
	res.HTML, res.Scripts = nil, nil
	return cachedPage{Source: sha256.Sum256(src), Settings: c.settings(filepath.Dir(r.rel)),
		URL: c.routes[filepath.ToSlash(r.rel)], Res: &res, Entry: r.entry}
}

// keep replaces what is in the cache with results. written has the hashes of
// the files this build wrote, nil for a preview.
func (c *Cache) keep(results []rendered, written map[string]core.FileHash) {
	if c == nil {
		return
	}
	pages := make(map[string]cachedPage, len(results))
	for _, r := range results {
		if r.err != nil {
			continue
		}
		if !r.unchanged && written != nil && !isDraft(r.res) {
			r.cached.Outputs = map[string]core.FileHash{}
			for _, name := range outputs(r) {
				r.cached.Outputs[name] = written[name]
			}
		}
		pages[r.rel] = r.cached
	}
	c.pages = pages
}

// outputs lists the files of a page in the output folder.
func outputs(r rendered) []string {
	names := []string{filepath.FromSlash(File(r.cached.URL))}
	for name := range r.res.Scripts {
		names = append(names, filepath.FromSlash(name))
	}
	return names
}

// Index is the site's search index, rendering only the pages that changed
// since the last call. Pages that fail to render are left out.
func (c *Cache) Index(root string, routes Routes) []Entry {
	rels, _ := pageFiles(root, "")
	results := renderPages(root, "", rels, routes, false, c)
	c.keep(results, nil)
	var entries []Entry
	for _, r := range results {
		if r.err == nil {
			entries = append(entries, r.entry)
		}
	}
	return entries
}
