// Package site builds a folder of Ornadoc documents into a static website:
// every .orna/.md page becomes .html (files starting with _ are partials for
// ::: include), other files are copied, links between pages are rewritten,
// and a search index is written for the ::: search block.
package site

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"io/fs"
	"maps"
	neturl "net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/ornadoc/ornadoc/core"
)

// IsPage reports whether a file is a page (not a partial or other file).
func IsPage(rel string) bool {
	return core.IsDocument(rel) && !strings.HasPrefix(filepath.Base(rel), "_")
}

// Routes maps every page ("docs/intro.md", slash form) to its URL from the
// site root: "docs/intro.html", or "docs/intro/" with website: clean-urls,
// or the page's permalink. "" is the home page.
type Routes map[string]string

// File is the output file of a URL: "docs/intro/" -> "docs/intro/index.html".
func File(url string) string {
	if url == "" || strings.HasSuffix(url, "/") {
		return url + "index.html"
	}
	return url
}

var permalinkRe = regexp.MustCompile(`^/[A-Za-z0-9._~/-]*$`)

// config is the settings in the site's .ornarc, nil if there is none.
func config(root string) (map[string]string, error) {
	file := core.ConfigPath("", root)
	if file == "" {
		return nil, nil
	}
	return core.LoadConfig(file)
}

// LoadRoutes reads every page's front matter for its URL.
func LoadRoutes(root string) (Routes, error) {
	meta, err := config(root)
	if err != nil {
		return nil, err
	}
	clean := meta["website.clean-urls"] == "true"
	r, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	routes, owner := Routes{}, map[string]string{} // output file -> page
	ids := map[string]string{}                     // page id -> page
	err = walk(root, "", func(rel string) error {
		if !IsPage(rel) {
			return nil
		}
		src, err := r.ReadFile(rel)
		if err != nil {
			return err
		}
		meta, _, _ := core.SplitFrontMatter(string(src))
		rel = filepath.ToSlash(rel)
		url, err := pageURL(rel, meta["permalink"], clean)
		if err != nil {
			return fmt.Errorf("%s: %w", rel, err)
		}
		if other, ok := owner[File(url)]; ok {
			return fmt.Errorf("%s and %s are both published at /%s", other, rel, url)
		}
		// docs/intro.md and docs-intro.md would share page-docs-intro.
		if id := core.PageID(rel); id != "" {
			if other, ok := ids[id]; ok {
				return fmt.Errorf("%s and %s both get the page id %s; rename one", other, rel, id)
			}
			ids[id] = rel
		}
		owner[File(url)], routes[rel] = rel, url
		return nil
	})
	return routes, err
}

// pageURL is the URL of page rel, from its permalink if it has one.
func pageURL(rel, permalink string, clean bool) (string, error) {
	if permalink == "" {
		stem := strings.TrimSuffix(rel, path.Ext(rel))
		switch {
		case !clean:
			return stem + ".html", nil
		case path.Base(stem) == "index":
			return strings.TrimSuffix(stem, "index"), nil
		}
		return stem + "/", nil
	}
	if !permalinkRe.MatchString(permalink) {
		return "", fmt.Errorf("permalink %q: start with / and use only letters, digits and . _ ~ / -", permalink)
	}
	url := strings.TrimPrefix(path.Clean(permalink), "/") // Clean of a rooted path cannot climb out with ..
	if url == "_orna" || strings.HasPrefix(url, "_orna/") {
		return "", fmt.Errorf("permalink %q: /_orna/ is reserved", permalink)
	}
	switch {
	case url == "" || strings.HasSuffix(url, ".html"):
	case strings.HasSuffix(permalink, "/") || clean:
		url += "/"
	default:
		url += ".html"
	}
	return url, nil
}

// Clash reports page rel being published at the path of a file the site
// copies as is (the page would overwrite it, or hide it in preview).
func Clash(root, rel string, routes Routes) error {
	out := File(routes[filepath.ToSlash(rel)])
	for part := range strings.SplitSeq(out, "/") {
		if strings.HasPrefix(part, ".") {
			return nil // hidden files are not published
		}
	}
	if st, err := os.Lstat(filepath.Join(root, filepath.FromSlash(out))); err == nil && st.Mode().IsRegular() {
		return fmt.Errorf("%s is published at %s, which is already a file of the site", filepath.ToSlash(rel), out)
	}
	return nil
}

// RenderPage renders one page of the site rooted at root, as preview shows it.
func RenderPage(root, rel string, routes Routes) (*core.Result, error) {
	src, err := readPage(root, rel)
	if err != nil {
		return nil, err
	}
	return core.RenderWith(src, pageOptions(root, rel, routes, false))
}

// notFoundURL is the page web servers show for a missing address, at any depth:
// its links start at the domain's root.
const notFoundURL = "404.html"

// readPage reads a page through os.Root, so a symlink cannot pull in a file from outside the site.
func readPage(root, rel string) ([]byte, error) {
	r, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return r.ReadFile(rel)
}

// pageOptions are the options to render a page with; with publish, ::: pages leaves out drafts.
func pageOptions(root, rel string, routes Routes, publish bool) core.Options {
	page := filepath.ToSlash(rel)
	siteRoot := strings.Repeat("../", strings.Count(File(routes[page]), "/"))
	if publish && routes[page] == notFoundURL {
		siteRoot = "/"
	}
	return core.Options{
		Dir: filepath.Dir(filepath.Join(root, rel)), Root: root,
		Site: true, SiteRoot: siteRoot, Page: page, Pages: routes,
		HideDrafts: publish,
	}
}

// Entry is one page in the search index.
type Entry struct {
	URL   string `json:"url"`
	Title string `json:"title"`
	Text  string `json:"text"`
}

var h1Re = regexp.MustCompile(`(?s)<h1[^>]*>(.*?)</h1>`)

const maxIndexText = 20000 // characters of text per page in the search index

func indexEntry(rel, url string, r *core.Result) Entry {
	text := mainText(string(r.HTML))
	title := r.Meta["title"]
	if title == "" {
		if m := h1Re.FindStringSubmatch(text); m != nil {
			title = plain(m[1])
		}
	}
	if title == "" {
		title = rel
	}
	text = plain(dropElements(text))
	n := 0
	for i := range text { // cut at the rune limit without converting the whole text to runes
		if n == maxIndexText {
			text = text[:i]
			break
		}
		n++
	}
	// "./": a page file named "javascript:x.orna" must stay a relative link.
	return Entry{URL: "./" + (&neturl.URL{Path: url}).EscapedPath(), Title: title, Text: text}
}

// mainText is what is inside the page's <main> element (to its last </main>).
// String scans, not a regexp: this runs over every page of a site, and
// regexps without a literal prefix walk the page byte by byte.
func mainText(page string) string {
	i := strings.Index(page, "<main")
	if i < 0 {
		return ""
	}
	j := strings.IndexByte(page[i:], '>')
	if j < 0 {
		return ""
	}
	start := i + j + 1
	if end := strings.LastIndex(page, "</main>"); end >= start {
		return page[start:end]
	}
	return ""
}

// dropTags are elements whose content is not text for the search index.
var dropTags = [...]string{"script", "style", "svg", "pre"}

var dropClosers = [...]string{"</script>", "</style>", "</svg>", "</pre>"}

// dropElements replaces each <script>, <style>, <svg> and <pre> element,
// up to the first closing tag of any of these kinds, with a space.
func dropElements(s string) string {
	var b strings.Builder
	last := 0 // s[last:] is not written yet
	// next[t] is where dropClosers[t] next starts, -1 if nowhere, -2 if not
	// looked up yet: each closer is searched for once per element it closes,
	// not once per element.
	next := [len(dropClosers)]int{-2, -2, -2, -2}
	firstClose := func(from int) int {
		end := -1
		for t, closer := range dropClosers {
			if next[t] == -2 || next[t] >= 0 && next[t] < from {
				next[t] = strings.Index(s[from:], closer)
				if next[t] >= 0 {
					next[t] += from
				}
			}
			if e := next[t] + len(closer); next[t] >= 0 && (end < 0 || e < end) {
				end = e
			}
		}
		return end
	}
	for i := 0; ; i++ {
		j := strings.IndexByte(s[i:], '<')
		if j < 0 {
			break
		}
		i += j
		for _, tag := range dropTags {
			rest := s[i+1:]
			if !strings.HasPrefix(rest, tag) || len(rest) > len(tag) && isWordByte(rest[len(tag)]) {
				continue
			}
			if end := firstClose(i); end >= 0 {
				b.WriteString(s[last:i])
				b.WriteByte(' ')
				last = end
				i = last - 1
			}
			break
		}
	}
	if last == 0 {
		return s
	}
	b.WriteString(s[last:])
	return b.String()
}

func isWordByte(c byte) bool {
	return c == '_' || '0' <= c && c <= '9' || 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z'
}

// plain is the text of HTML: tags become spaces, entities are decoded and
// runs of whitespace become one space.
func plain(s string) string {
	return strings.TrimSpace(collapseSpace(html.UnescapeString(stripTags(s))))
}

// stripTags replaces each tag (< then at least one character then >) with a space.
func stripTags(s string) string {
	var b strings.Builder
	last := 0 // s[last:] is not written yet
	for i := 0; ; {
		j := strings.IndexByte(s[i:], '<')
		if j < 0 {
			break
		}
		i += j
		k := strings.IndexByte(s[i+1:], '>')
		if k < 0 {
			break // no tag can close any more
		}
		if k == 0 { // "<>" is not a tag
			i++
			continue
		}
		b.WriteString(s[last:i])
		b.WriteByte(' ')
		i += k + 2
		last = i
	}
	if last == 0 {
		return s
	}
	b.WriteString(s[last:])
	return b.String()
}

// collapseSpace turns each run of ASCII whitespace (\t \n \f \r and space,
// what \s means in Go regexps) into one space.
func collapseSpace(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	space := false
	for i := range len(s) {
		switch c := s[i]; c {
		case ' ', '\t', '\n', '\f', '\r':
			space = true
		default:
			if space {
				b.WriteByte(' ')
				space = false
			}
			b.WriteByte(c)
		}
	}
	if space {
		b.WriteByte(' ')
	}
	return b.String()
}

// SearchScript returns the search index as a script (works on file:// too).
func SearchScript(entries []Entry) string {
	slices.SortFunc(entries, func(a, b Entry) int { return strings.Compare(a.URL, b.URL) })
	data, _ := json.Marshal(entries)
	return "window.ORNA_SEARCH=" + string(data) + ";"
}

// walk calls fn for every file under root except hidden ones and skip.
func walk(root, skip string, fn func(rel string) error) error {
	return filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path != root && strings.HasPrefix(d.Name(), ".") || skip != "" && path == skip {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() || !d.Type().IsRegular() {
			return nil // directories, symlinks and devices are not published
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		return fn(rel)
	})
}

// rendered is one page of renderPages: its result, or why it failed.
type rendered struct {
	rel   string
	res   *core.Result
	entry Entry // the page in the search index, built here so it runs in parallel too
	err   error
	clash bool // err is from Clash, not from rendering

	cached    cachedPage // for Cache.keep
	unchanged bool       // res is from the cache, without HTML and Scripts
}

// renderPages renders pages concurrently (see inParallel). The results keep the order of rels, so reports and errors are the same on every
// run. With publish, pages render as orna build writes them: a page published
// over a file of the site fails (see Clash) and ::: pages leaves out drafts.
// Pages that did not change come from cache, unless it is nil; out is the
// output folder, "" for none.
func renderPages(root, out string, rels []string, routes Routes, publish bool, cache *Cache) []rendered {
	results := make([]rendered, len(rels))
	check := &checker{cache: cache, root: root, out: out, routes: routes, publish: publish}
	inParallel(len(rels), func(i int) {
		rel := rels[i]
		r := rendered{rel: rel}
		if publish {
			r.err = Clash(root, rel, routes)
			r.clash = r.err != nil
		}
		var src []byte
		if r.err == nil {
			src, r.err = readPage(root, rel)
		}
		if r.err == nil && cache != nil {
			if p, ok := check.find(rel, src); ok {
				r.res, r.entry, r.cached, r.unchanged = p.Res, p.Entry, p, true
				results[i] = r
				return
			}
		}
		if r.err == nil {
			r.res, r.err = core.RenderWith(src, pageOptions(root, rel, routes, publish))
		}
		if r.err == nil {
			r.entry = indexEntry(rel, routes[filepath.ToSlash(rel)], r.res)
			if cache != nil {
				r.cached = check.page(src, r)
			}
		}
		results[i] = r
	})
	return results
}

// pageFiles lists the pages under root, in walk order, skipping skip.
func pageFiles(root, skip string) ([]string, error) {
	var rels []string
	err := walk(root, skip, func(rel string) error {
		if IsPage(rel) {
			rels = append(rels, rel)
		}
		return nil
	})
	return rels, err
}

// Check renders every page and reports each; it returns the failure count.
func Check(root string, w io.Writer) (int, error) {
	routes, err := LoadRoutes(root)
	if err != nil {
		fmt.Fprintf(w, "FAIL %s: %v\n", root, err)
		return 1, nil
	}
	rels, err := pageFiles(root, "")
	if err != nil {
		return 0, err
	}
	failed := 0
	results := renderPages(root, "", rels, routes, true, nil)
	pages := pageResults(results)
	for _, r := range results {
		if r.err != nil {
			failed++
			fmt.Fprintf(w, "FAIL %s: %v\n", filepath.Join(root, r.rel), r.err)
			continue
		}
		name := filepath.Join(root, r.rel)
		found := lintSite(name, r.res, pages)
		if len(found.Errors) > 0 {
			failed++
		}
		found.Print(w, name)
	}
	return failed, nil
}

// pageResults is the pages that rendered, by source path.
func pageResults(results []rendered) map[string]*core.Result {
	pages := map[string]*core.Result{}
	for _, r := range results {
		if r.err == nil {
			pages[filepath.ToSlash(r.rel)] = r.res
		}
	}
	return pages
}

func isDraft(r *core.Result) bool { return r != nil && r.Meta["draft"] == "true" }

// Findings are the mistakes on a page that rendered. Its lint: settings say
// which of them are errors.
type Findings struct{ Warnings, Errors []string }

// add files msg under the lint: key; "" is for what is always a warning.
// Drafts are not finished: they only get warnings.
func (f *Findings) add(res *core.Result, key, msg string) {
	if key != "" && res.Meta["lint."+key] == "error" && !isDraft(res) {
		f.Errors = append(f.Errors, msg)
		return
	}
	f.Warnings = append(f.Warnings, msg)
}

// lintSite is Lint and the page's links to pages, or places on them, that do
// not exist or, unless it is a draft itself, are drafts.
func lintSite(name string, res *core.Result, pages map[string]*core.Result) Findings {
	var f Findings
	for _, link := range res.Missing {
		f.add(res, "broken-links", fmt.Sprintf("%s: link to %s, which is not a page of the site", name, link))
	}
	for _, page := range res.Linked {
		if isDraft(pages[page]) && !isDraft(res) {
			f.add(res, "broken-links", fmt.Sprintf("%s: link to /%s, which is a draft", name, page))
		}
	}
	own := Lint(name, res)
	f = Findings{slices.Concat(f.Warnings, own.Warnings), slices.Concat(f.Errors, own.Errors)}
	seen := map[core.PageLink]bool{}
	for _, l := range res.Anchored {
		if seen[l] {
			continue
		}
		seen[l] = true
		if p := pages[l.Page]; p != nil && !p.HasAnchor(l.Link) { // nil: it failed to render, which is reported
			f.add(res, "broken-anchors", fmt.Sprintf("%s: link to %s, but that page has no heading or id with that name", name, l.Link))
		}
	}
	return f
}

// Lint finds a page's images that do not exist or that it may not use, and
// its links to a place on the page that is not there.
func Lint(name string, res *core.Result) Findings {
	var f Findings
	for _, file := range res.MissingFiles {
		f.add(res, "", fmt.Sprintf("%s: image %s was not found, or is outside the folder", name, file))
	}
	for _, link := range res.MissingAnchors {
		f.add(res, "broken-anchors", fmt.Sprintf("%s: link to %s, but the page has no heading or id with that name", name, link))
	}
	return f
}

// Print reports a page as orna check does: ok or its errors, then its warnings.
func (f Findings) Print(w io.Writer, name string) {
	if len(f.Errors) == 0 {
		fmt.Fprintf(w, "ok   %s\n", name)
	}
	for _, msg := range f.Errors {
		fmt.Fprintln(w, "FAIL", msg)
	}
	for _, msg := range f.Warnings {
		fmt.Fprintln(w, "warn", msg)
	}
}

// Report is what a site build did.
type Report struct {
	Files    int // pages and copied files written; 0 if the build failed
	Warnings []string
}

// BuildOptions are the options of BuildReport.
type BuildOptions struct {
	Strict bool // warnings are a failure too
	// Cache makes the build incremental: pages that did not change since the
	// build that filled it are not rendered. A successful build updates it, for
	// Cache.Save. nil renders every page.
	Cache *Cache
}

// Build is BuildReport for builds that go on with warnings and render every page.
func Build(src, out string, w io.Writer) error {
	_, err := BuildReport(src, out, BuildOptions{}, w)
	return err
}

// BuildReport renders the site in src into out, and logs to w. Every page must
// render: errors from all pages are reported together and nothing is written on
// failure. Files an earlier build of src wrote that are gone now are removed
// from out, and files whose content stays the same are not written.
// Pages render concurrently, so plugin commands may run at the same time.
func BuildReport(src, out string, o BuildOptions, w io.Writer) (Report, error) {
	var report Report
	src, err := filepath.Abs(src)
	if err != nil {
		return report, err
	}
	out, err = filepath.Abs(out)
	if err != nil {
		return report, err
	}
	if out == src || strings.HasPrefix(src, out+string(filepath.Separator)) {
		return report, fmt.Errorf("output %s must not be the source folder or contain it", out)
	}
	routes, err := LoadRoutes(src)
	if err != nil {
		return report, err
	}
	var pages, copies []string
	err = walk(src, out, func(rel string) error {
		if IsPage(rel) {
			pages = append(pages, rel)
		} else if !core.IsDocument(rel) { // a document that is not a page is a partial
			copies = append(copies, rel)
		}
		return nil
	})
	if err != nil {
		return report, err
	}
	files := map[string][]byte{} // output path -> content, nil for what an earlier build wrote and is the same
	entries := make([]Entry, 0, len(pages))
	var errs []error
	unchanged := 0
	var drafts []string // where drafts would be: an earlier build may have published them
	results := renderPages(src, out, pages, routes, true, o.Cache)
	byPath := pageResults(results)
	for _, r := range results {
		switch {
		case r.clash:
			errs = append(errs, r.err)
		case r.err != nil:
			errs = append(errs, fmt.Errorf("%s: %w", r.rel, r.err))
		case isDraft(r.res): // rendered all the same, so a broken draft still fails the build
			drafts = append(drafts, filepath.FromSlash(File(routes[filepath.ToSlash(r.rel)])))
		default:
			found := lintSite(r.rel, r.res, byPath)
			for _, msg := range found.Warnings {
				report.Warnings = append(report.Warnings, msg)
				fmt.Fprintln(w, "warn", msg)
			}
			for _, msg := range found.Errors {
				errs = append(errs, errors.New(msg))
			}
			url := routes[filepath.ToSlash(r.rel)]
			if url != notFoundURL {
				entries = append(entries, r.entry)
			}
			if r.unchanged {
				unchanged++
				for name := range r.cached.Outputs {
					if _, ok := files[name]; !ok { // a page that rendered may have the script too
						files[name] = nil
					}
				}
				continue
			}
			files[filepath.FromSlash(File(url))] = r.res.HTML
			for name, js := range r.res.Scripts {
				if name = filepath.FromSlash(name); files[name] == nil { // shared by many pages: copy it once
					files[name] = []byte(js)
				}
			}
		}
	}
	if len(errs) > 0 {
		return report, errors.Join(errs...)
	}
	if n := len(report.Warnings); o.Strict && n > 0 {
		return report, StrictError(n)
	}
	files[filepath.Join("_orna", "search-index.js")] = []byte(SearchScript(entries))
	for _, rel := range copies {
		if _, ok := files[rel]; ok {
			return report, fmt.Errorf("%s would replace a file the build generates: rename it", rel)
		}
	}
	written := slices.Concat(slices.Collect(maps.Keys(files)), copies)
	if err := syncManifest(src, out, written, drafts); err != nil {
		return report, err
	}
	dst, err := os.OpenRoot(out) // no symlink in out leads a file outside it
	if err != nil {
		return report, err
	}
	defer dst.Close()
	writeErrs := make([]error, len(written))
	hashes := make([]core.FileHash, len(written))
	inParallel(len(written), func(i int) {
		rel := written[i]
		data, ok := files[rel]
		if ok && data == nil {
			return
		}
		if ok && o.Cache != nil {
			hashes[i] = sha256.Sum256(data)
		}
		if !ok {
			data, writeErrs[i] = os.ReadFile(filepath.Join(src, rel))
		}
		if writeErrs[i] == nil {
			writeErrs[i] = writeFile(dst, rel, data)
		}
	})
	if err := errors.Join(writeErrs...); err != nil {
		return report, err
	}
	byName := make(map[string]core.FileHash, len(written))
	for i, rel := range written {
		byName[rel] = hashes[i]
	}
	o.Cache.keep(results, byName)
	var notes []string
	if unchanged > 0 {
		notes = append(notes, fmt.Sprintf("%d pages unchanged", unchanged))
	}
	if len(drafts) > 0 {
		notes = append(notes, fmt.Sprintf("%d drafts left out", len(drafts)))
	}
	fmt.Fprintf(w, "built %d pages, copied %d files into %s", len(pages)-len(drafts), len(copies), out)
	if len(notes) > 0 {
		fmt.Fprintf(w, " (%s)", strings.Join(notes, ", "))
	}
	fmt.Fprintln(w)
	report.Files = len(pages) - len(drafts) + len(copies)
	return report, nil
}

// StrictError is why a strict build with n warnings wrote nothing.
func StrictError(n int) error {
	if n == 1 {
		return errors.New("1 warning in a strict build: nothing was written")
	}
	return fmt.Errorf("%d warnings in a strict build: nothing was written", n)
}

// inParallel calls fn(0) to fn(n-1), at most GOMAXPROCS at a time, and waits
// for them all. Each call keeps its result at its own index, so order is stable.
func inParallel(n int, fn func(i int)) {
	sem := make(chan struct{}, runtime.GOMAXPROCS(0))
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

// writeFile writes data to the file name in dir, unless that is what it has already.
func writeFile(dir *os.Root, name string, data []byte) error {
	if old, err := dir.ReadFile(name); err == nil && bytes.Equal(old, data) {
		return nil
	}
	if err := dir.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		return err
	}
	return dir.WriteFile(name, data, 0o644)
}

// Index renders every page of the site and returns the search index.
// Pages that fail to render are left out.
func Index(root string, routes Routes) []Entry { return (*Cache)(nil).Index(root, routes) }
