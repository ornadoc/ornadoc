package main

import (
	"fmt"
	"hash/crc32"
	"hash/fnv"
	"html"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ornadoc/ornadoc"
	"github.com/ornadoc/ornadoc/core"
	"github.com/ornadoc/ornadoc/site"
)

const maxWatchedFiles = 5000

// dirVersion changes whenever a file under root changes, so pages reload on
// edits to included files, images and data too.
func dirVersion(root string) string {
	h := fnv.New64a() // every name, size and time: an older file can replace a newer one
	n := 0
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || p != root && strings.HasPrefix(d.Name(), ".") {
			if d != nil && d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if n++; n > maxWatchedFiles {
			return filepath.SkipAll
		}
		if info, err := d.Info(); err == nil {
			fmt.Fprintf(h, "%s\x00%d\x00%d\n", p, info.Size(), info.ModTime().UnixNano())
		}
		return nil
	})
	return fmt.Sprintf("%x-%d", h.Sum64(), n)
}

// pageVersion is dirVersion plus the shared config, which is hidden or outside
// the folder, so dirVersion does not see it.
func pageVersion(dir string) string {
	v := dirVersion(dir)
	cfg := core.ConfigPath("", dir)
	for _, p := range []string{cfg, core.CustomCSSPath(dir, dir, cfg)} {
		if st, err := os.Stat(p); p != "" && err == nil {
			v += fmt.Sprintf("-%d", st.ModTime().UnixNano())
		}
	}
	return v
}

// siteCache keeps a site's routes and search index until a file of the site
// (or its config) changes, so requests for images do not read every page and
// the search index is not rendered again on every search.
type siteCache struct {
	root    string
	mu      sync.Mutex
	version string
	routes  site.Routes
	err     error
	index   string      // "" until requested
	pages   *site.Cache // so an edit renders only the pages it changed again for the index; nil: all
}

// refresh drops what is cached if the site changed; call with mu held.
func (c *siteCache) refresh() {
	if v := pageVersion(c.root); v != c.version { // never "", so the first call loads
		c.version, c.index = v, ""
		c.routes, c.err = site.LoadRoutes(c.root)
		if on, _ := site.Incremental(c.root); !on { // LoadRoutes reports a broken config
			c.pages = nil
		} else if c.pages == nil {
			c.pages = &site.Cache{}
		}
	}
}

func (c *siteCache) Routes() (site.Routes, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.refresh()
	return c.routes, c.err
}

func (c *siteCache) SearchScript() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.refresh()
	if c.index == "" {
		c.index = site.SearchScript(c.pages.Index(c.root, c.routes)) // a bad permalink shows on its page
	}
	return c.index
}

// sitePreviewHandler renders the pages of a site folder on request.
func sitePreviewHandler(root string) http.Handler {
	cache := &siteCache{root: root}
	scripts := &scriptStore{}
	files := folderFiles(root)
	mux := http.NewServeMux()
	mux.HandleFunc("/__orna/version", func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, pageVersion(root)) })
	mux.HandleFunc("/_orna/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/_orna/search-index.js" {
			w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
			fmt.Fprint(w, cache.SearchScript())
			return
		}
		scripts.ServeHTTP(w, r)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/.") { // no dotfiles (.env, .git)
			http.NotFound(w, r)
			return
		}
		routes, err := cache.Routes()
		if err != nil {
			w.Header().Set("Cache-Control", "no-store")
			w.Write(withReload(errorPage(root, err)))
			return
		}
		rel, ok := pageFor(routes, r.URL.Path)
		if !ok {
			if _, ok := pageFor(routes, r.URL.Path+"/"); ok && !strings.HasSuffix(r.URL.Path, "/") {
				// clean URL: relative links need the slash; the cleaned path cannot be "//host"
				to := url.URL{Path: path.Clean("/"+r.URL.Path) + "/"}
				http.Redirect(w, r, to.EscapedPath(), http.StatusMovedPermanently)
				return
			}
			files.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		if err := site.Clash(root, rel, routes); err != nil {
			w.Write(withIcon(withReload(errorPage(rel, err)), root, rel))
			return
		}
		res, err := site.RenderPage(root, rel, routes)
		if err != nil {
			w.Write(withIcon(withReload(errorPage(rel, err)), root, rel))
			return
		}
		scripts.add(res.Scripts)
		w.Write(withIcon(withReload(res.HTML), root, rel))
	})
	return mux
}

// folderFiles serves the files under dirs, from the first that has the file; ""
// is skipped. os.Root refuses paths, symlinks included, that lead outside a dir.
// shortcut: symlinks with absolute targets are refused even when they point inside dir; resolve them first if users need that.
func folderFiles(dirs ...string) http.Handler {
	var all firstFS
	for _, dir := range dirs {
		if dir == "" {
			continue
		}
		if r, err := os.OpenRoot(dir); err == nil {
			all = append(all, r.FS()) // r stays open for the life of the server
		}
	}
	return http.FileServerFS(all)
}

// firstFS opens a file from the first file system that has it.
type firstFS []fs.FS

func (all firstFS) Open(name string) (fs.File, error) {
	err := error(&fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist})
	for _, f := range all {
		var file fs.File
		if file, err = f.Open(name); err == nil {
			return file, nil
		}
	}
	return nil, err
}

// pageFor maps "/docs/", "/docs/intro.html" or a clean URL to its source page.
func pageFor(routes site.Routes, urlPath string) (string, bool) {
	p := strings.TrimPrefix(path.Clean("/"+urlPath), "/")
	if strings.HasSuffix(urlPath, "/") || p == "" {
		p = path.Join(p, "index.html")
	}
	for rel, url := range routes {
		if site.File(url) == p {
			return filepath.FromSlash(rel), true
		}
	}
	return "", false
}

func errorPage(name string, err error) []byte {
	return []byte(`<!DOCTYPE html><html><head><meta charset="utf-8"><title>orna: error</title></head>` +
		`<body style="font:15px/1.5 ui-monospace,monospace;padding:32px;background:#fef2f2;color:#991b1b">` +
		`<h2>Cannot render ` + html.EscapeString(filepath.Base(name)) + `</h2><pre style="white-space:pre-wrap">` +
		html.EscapeString(err.Error()) + `</pre></body></html>`)
}

// withReload adds the reload script before the page's own </body>.
func withReload(page []byte) []byte {
	ms := strconv.FormatInt(reloadEvery.Milliseconds(), 10)
	return ornadoc.BeforeBodyEnd(page, strings.Replace(reloadScript, "ORNA_INTERVAL", ms, 1))
}

type script struct{ js, etag string }

// scriptStore serves the block scripts pages load from /_orna/, filled as
// pages render. The ETag lets the browser keep its copy, and its compiled
// code, across live reloads instead of fetching megabytes of MathJax again.
type scriptStore struct {
	mu sync.Mutex
	m  map[string]script
}

func (s *scriptStore) add(scripts map[string]string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.m == nil {
		s.m = map[string]script{}
	}
	for name, js := range scripts {
		if s.m[name].js != js { // same string each render: hash it once
			s.m[name] = script{js, fmt.Sprintf(`"%x"`, crc32.ChecksumIEEE([]byte(js)))}
		}
	}
}

func (s *scriptStore) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	sc, ok := s.m[strings.TrimPrefix(r.URL.Path, "/")]
	s.mu.Unlock()
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("ETag", sc.etag)
	http.ServeContent(w, r, "", time.Time{}, strings.NewReader(sc.js))
}
