package main

import (
	"cmp"
	"crypto/sha256"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/ornadoc/ornadoc"
	"github.com/ornadoc/ornadoc/core"
	"github.com/ornadoc/ornadoc/docx"
	"github.com/ornadoc/ornadoc/plugins"
	"github.com/ornadoc/ornadoc/pptx"
	"github.com/ornadoc/ornadoc/site"
)

// buildOptions are the flags of orna build.
type buildOptions struct {
	out, format      string // -o, -format
	base, root       string
	editable, strict bool
	rebuildAll       bool // -rebuild-all
}

func buildCmd(fs *flag.FlagSet, config, root *string, args []string) error {
	var o buildOptions
	const outUsage = "output: .html, .pdf or .docx for a document, .pptx for a slide deck, a folder for a site (default dist)"
	fs.StringVar(&o.out, "o", "", outUsage)
	fs.StringVar(&o.out, "output", "", outUsage)
	fs.StringVar(&o.format, "format", "", "output format: html, pdf, docx or pptx (default: the extension of -o, else html)")
	fs.StringVar(&o.base, "base", "", "with stdin (-): folder that includes, images and src: files resolve from")
	fs.BoolVar(&o.editable, "editable", false, "with a .pptx output: text and tables to edit in PowerPoint, instead of slides that look exactly like the HTML")
	fs.BoolVar(&o.strict, "strict", false, "fail on warnings, such as broken links and missing images, and write nothing")
	fs.BoolVar(&o.rebuildAll, "rebuild-all", false, "with a folder: render every page, not only the ones that changed since the last build")
	asJSON := fs.Bool("json", false, "print a report of the build as JSON on standard output")
	in := parseOne(fs, args)
	o.root = *root
	if *asJSON && in == "-" && o.out == "" {
		return errors.New("-json and the page would both go to standard output: add -o")
	}
	r := newReport(os.Stderr)
	err := runBuild(in, *config, o, r)
	if *asJSON {
		if werr := r.write(os.Stdout, err); werr != nil {
			return errors.Join(err, werr)
		}
	}
	return err
}

// runBuild builds the document or folder in, and fills in the report.
func runBuild(in, config string, o buildOptions, r *report) error {
	if err := loadPlugins(); err != nil {
		return err
	}
	if err := useConfig(config); err != nil {
		return err
	}
	if !isDir(in) {
		return build(in, o, r)
	}
	if o.editable {
		return errors.New("-editable is for slide decks, not folders")
	}
	if o.format != "" && o.format != "html" {
		return fmt.Errorf("-format %s: a folder builds a website, which is always html", o.format)
	}
	dist := o.out
	if dist == "" {
		dist = "dist"
		if err := notLink(dist); err != nil {
			return err
		}
	}
	cache, err := buildCache(in, dist, o.rebuildAll)
	if err != nil {
		return err
	}
	done, err := site.BuildReport(in, dist, site.BuildOptions{Strict: o.strict, Cache: cache}, os.Stderr) // logs its warnings itself
	r.Files, r.Warnings = done.Files, append(r.Warnings, done.Warnings...)
	if err != nil {
		return err
	}
	if cache != nil {
		if err := cache.Save(); err != nil { // the site is fine: only the next build is slower
			fmt.Fprintln(os.Stderr, "note: the next build will render every page:", err)
		}
	}
	return afterBuild(in, dist)
}

// buildCache is what the last build of the folder in to out left for this
// one, nil if builds are not incremental. It is in the user's cache folder,
// not in out, which gets published.
func buildCache(in, out string, rebuildAll bool) (*site.Cache, error) {
	if on, err := site.Incremental(in); err != nil || !on {
		return nil, err
	}
	dir, err := os.UserCacheDir()
	if err != nil {
		return nil, nil // no home folder, as in some containers: render every page
	}
	key, err := buildKey()
	if err != nil {
		return nil, err
	}
	src, err := filepath.Abs(in)
	if err != nil {
		return nil, err
	}
	dst, err := filepath.Abs(out)
	if err != nil {
		return nil, err
	}
	file := filepath.Join(dir, "orna", "builds", fmt.Sprintf("%x", sha256.Sum256([]byte(src+"\x00"+dst))))
	if rebuildAll {
		if err := os.Remove(file); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
	}
	cache := site.OpenCache(file, key)
	pruneCaches(filepath.Dir(file))
	return cache, nil
}

// cacheAge is how long the cache of a site that is not built stays.
const cacheAge = 30 * 24 * time.Hour

// pruneCaches deletes the files in dir that no build saved for cacheAge: caches
// of sites that moved or are gone, and what interrupted builds left. Every
// build saves its cache again. An error only leaves a file for the next build.
func pruneCaches(dir string) {
	files, _ := os.ReadDir(dir)
	for _, f := range files {
		if st, err := f.Info(); err == nil && st.Mode().IsRegular() && time.Since(st.ModTime()) > cacheAge {
			os.Remove(filepath.Join(dir, f.Name()))
		}
	}
}

// buildKey changes with this program and the installed plugins: either may render pages differently.
func buildKey() (string, error) {
	self, err := os.Executable()
	if err != nil {
		return "", err
	}
	f, err := os.Open(self)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New() // of the content: a script may build the same orna again before every build
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	dir, err := plugins.Dir()
	if err != nil {
		return "", err
	}
	added, err := plugins.Fingerprint(dir)
	return fmt.Sprintf("%x %s", h.Sum(nil), added), err
}

var formats = []string{"html", "pdf", "docx", "pptx"}

// outputFormat is the format to write: -format, else what the extension of out says.
func outputFormat(format, out string) (string, error) {
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(out)), ".")
	if ext == "htm" {
		ext = "html"
	}
	known := slices.Contains(formats, ext)
	switch {
	case format == "" && out == "":
		return "html", nil
	case format == "" && !known:
		return "", fmt.Errorf("unsupported output %q (use .html, .pdf, .docx or .pptx)", out)
	case format == "":
		return ext, nil
	case !slices.Contains(formats, format):
		return "", fmt.Errorf("-format %q: use html, pdf, docx or pptx", format)
	case known && ext != format:
		return "", fmt.Errorf("-format %s does not match the output %s", format, out)
	}
	return format, nil
}

// build renders one document, or stdin for "-", to a file or standard output.
func build(in string, o buildOptions, r *report) error {
	if o.out != "" && sameFile(in, o.out) {
		return replacesItself(in)
	}
	format, err := outputFormat(o.format, o.out)
	if err != nil {
		return err
	}
	if o.editable && format != "pptx" {
		return errors.New("-editable is for PowerPoint files: add -o deck.pptx")
	}
	if in == "-" && o.out == "" && format != "html" {
		return fmt.Errorf("-format %s with standard input: add -o and a file name", format)
	}
	if o.out == "" && in != "-" {
		o.out = strings.TrimSuffix(in, filepath.Ext(in)) + "." + format
		if sameFile(in, o.out) {
			return replacesItself(in)
		}
		if err := notLink(o.out); err != nil {
			return err
		}
	}
	switch format {
	case "pptx":
		err = buildPPTX(in, o, r)
	case "docx":
		err = buildDOCX(in, o, r)
	default:
		err = buildPage(in, format, o, r)
	}
	if err != nil {
		return err
	}
	r.Files = 1
	if o.out != "" {
		fmt.Fprintln(os.Stderr, "wrote", o.out)
	}
	return nil
}

// notLink refuses a symlink at an output that orna picked, not the user: next
// to files someone else made, it could lead to any file of the user.
func notLink(out string) error {
	if st, err := os.Lstat(out); err == nil && st.Mode()&fs.ModeSymlink != 0 {
		return fmt.Errorf("%s is a symbolic link; to write to where it leads, add -o %s", out, out)
	}
	return nil
}

func replacesItself(in string) error {
	return fmt.Errorf("%s: the output would replace the document itself; pick another file with -o", in)
}

// buildPage writes a document as HTML or PDF.
func buildPage(in, format string, o buildOptions, r *report) error {
	page, err := renderDoc(in, o.base, o.root)
	if err != nil {
		return fmt.Errorf("%s: %w", in, err)
	}
	if err := r.lint(in, page); err != nil {
		return err
	}
	if err := r.strict(o.strict); err != nil {
		return err
	}
	switch {
	case format == "pdf":
		base := filepath.Dir(in)
		if in == "-" {
			base = cmp.Or(o.base, ".")
		}
		return ornadoc.HTMLToPDFRoot(page.HTML, base, cmp.Or(o.root, base), o.out)
	case o.out == "":
		_, err := os.Stdout.Write(page.HTML)
		return err
	}
	return os.WriteFile(o.out, page.HTML, 0o644)
}

// readPage renders a document that an export reads again, and reports its mistakes as check does.
func readPage(in string, o buildOptions, r *report) ([]byte, *ornadoc.Result, ornadoc.Options, error) {
	src, dir, err := readInput(in, o.base)
	if err != nil {
		return nil, nil, ornadoc.Options{}, err
	}
	opts := ornadoc.Options{Dir: dir, Root: o.root}
	if in != "-" {
		opts.Page = filepath.Base(in) // the page id, for custom.css
	}
	page, err := ornadoc.RenderWith(src, opts)
	if err != nil {
		return nil, nil, opts, fmt.Errorf("%s: %w", in, err)
	}
	return src, page, opts, r.lint(in, page)
}

// buildDOCX exports a document as a Word file: text, tables and pictures to edit.
func buildDOCX(in string, o buildOptions, r *report) error {
	_, page, opts, err := readPage(in, o, r)
	if err != nil {
		return err
	}
	data, err := drawAhead(func(png pngFunc, r *report) ([]byte, error) {
		return docx.Build(page, opts, pageDrawer(png, r))
	}, chromePNGs(opts), r)
	if err != nil {
		return fmt.Errorf("%s: %w", in, err)
	}
	if err := r.strict(o.strict); err != nil {
		return err
	}
	return os.WriteFile(o.out, data, 0o644)
}

// buildPPTX exports a slide deck as a PowerPoint file: slides that look exactly
// like the HTML, as pictures, or with editable as text, tables and pictures.
func buildPPTX(in string, o buildOptions, r *report) error {
	src, page, opts, err := readPage(in, o, r) // the export skips what it cannot show, so mistakes are reported from the page
	if err != nil {
		return err
	}
	var data []byte
	if o.editable {
		data, err = drawAhead(func(png pngFunc, r *report) ([]byte, error) {
			return pptx.BuildWith(src, opts, drawer(opts, png, r))
		}, chromePNGs(opts), r)
	} else {
		data, err = pptx.Build(src, opts)
	}
	if err != nil {
		return fmt.Errorf("%s: %w", in, err)
	}
	if !o.editable {
		if exact, err := exactPPTX(src, page, opts); err == nil {
			data = exact
		} else {
			r.warn(fmt.Sprintf("the slides are exported as editable text, which does not look like the HTML: %v", err))
		}
	}
	if err := r.strict(o.strict); err != nil {
		return err
	}
	return os.WriteFile(o.out, data, 0o644)
}

func exactPPTX(src []byte, r *ornadoc.Result, o ornadoc.Options) ([]byte, error) {
	base := cmp.Or(o.Dir, ".")
	w, h := core.SlideSize(r.Meta["page-size"])
	images, err := ornadoc.DrawSlides(r.HTML, w, h, base, cmp.Or(o.Root, base))
	if err != nil {
		return nil, err
	}
	return pptx.BuildPictures(src, o, w, h, images)
}

// drawer draws a deck's charts and diagrams with Chrome. What it cannot draw
// is exported as text, with a warning in the report.
func drawer(o ornadoc.Options, png pngFunc, r *report) pptx.Draw {
	noPlugin := errors.New("mermaid diagrams are exported as text: install the mermaid plugin to draw them (orna plugin add https://github.com/ornadoc/plugin-mermaid)")
	warned := false
	draw := pageDrawer(png, r)
	return func(block string, deck []byte) ([]byte, error) {
		if block == "mermaid" && !core.IsFence(block) {
			if !warned {
				warned = true
				r.warn(noPlugin.Error())
			}
			return nil, noPlugin
		}
		page, err := ornadoc.RenderWith(deck, o)
		if err != nil {
			r.warn(fmt.Sprintf("a %s is exported as text: %v", block, err))
			return nil, err
		}
		return draw(block, page.HTML)
	}
}

// chromePNGs draws pages with Chrome.
func chromePNGs(o ornadoc.Options) pngsFunc {
	base := cmp.Or(o.Dir, ".")
	return func(pages [][]byte) ([][]byte, error) {
		if len(pages) > 1 {
			return ornadoc.HTMLToPNGs(pages, base, cmp.Or(o.Root, base))
		}
		png, err := ornadoc.HTMLToPNG(pages[0], base, cmp.Or(o.Root, base))
		if errors.Is(err, ornadoc.ErrEmptyDrawing) {
			err = nil
		}
		return [][]byte{png}, err
	}
}

// pageDrawer draws pages that show one chart, diagram or picture with png,
// and warns as drawer does.
func pageDrawer(png pngFunc, r *report) docx.Draw {
	var failed error // Chrome does not work: do not try it for every block
	return func(block string, page []byte) ([]byte, error) {
		if failed != nil {
			return nil, failed
		}
		data, err := png(page)
		switch {
		case err == nil:
			return data, nil
		case errors.Is(err, ornadoc.ErrEmptyDrawing): // only this block is at fault
			r.warn(fmt.Sprintf("a %s is exported as text: %v", block, err))
		default:
			failed = err
			r.warn(fmt.Sprintf("charts and diagrams are exported as text: %v", err))
		}
		return nil, err
	}
}
