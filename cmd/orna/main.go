// Command orna converts, checks and previews .orna (or .md) documents.
//
//	orna build doc.orna            -> doc.html
//	orna build doc.orna -o doc.pdf -> PDF via headless Chrome
package main

import (
	"cmp"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"

	"github.com/ornadoc/ornadoc"
	"github.com/ornadoc/ornadoc/core"
	"github.com/ornadoc/ornadoc/pptx"
	"github.com/ornadoc/ornadoc/site"
)

const usage = `orna - Markdown with boxes, cards, backgrounds, charts and more

Usage:
  orna build <doc.orna|.md> [-o out.html|out.pdf]   render one document
  orna build <deck.orna> -o deck.pptx [-editable]   PowerPoint (Google Slides) that looks like the HTML;
                                                  -editable: text and tables to edit, a simpler look
  orna build - [-base dir] [-o out.html|out.pdf]  read stdin; -base resolves includes/images
  orna build <folder> [-o dist]                   build a website from a folder
  orna check [-root dir] <doc|folder>...          validate, exit 1 on errors
  orna preview <doc|folder> [-addr 127.0.0.1:4321-4340] [-interval 250ms]
                                                  live preview on the first free port, reloads on save;
                                                  -interval is how often the page checks for changes
  orna new <file> [-type doc|slides|report]       start a document from a template
  orna config [-o .ornarc]                      print every setting with its default value,
                                                  or write it to a new file
  orna plugin list                                list installed plugins
  orna plugin add <folder|git-url>                install a plugin
  orna plugin update <name|folder|git-url>        reinstall a plugin from where it came from,
                                                  or from a new folder or git URL
  orna plugin remove <name>                       uninstall a plugin
  orna install-chrome                             download a small Chrome for PDF and PowerPoint
                                                  export (over 100 MB), or update it
  orna version                                    print the version

  -root dir     for a single page of a site: where "/" paths such as
                "::: include file:/_nav.orna" start (default: the page's folder)
  -config file  shared colors, variables and page settings for every page
                (default: $ORNA_CONFIG, else the nearest .ornarc above the page)

Plugins add blocks and themes. They live in $ORNA_PLUGINS
(default: <user config folder>/orna/plugins).
Previews take the first free port of $ORNA_PREVIEW_PORTS (default: 4321-4340).
`

// version is set by release builds: -ldflags "-X main.version=v1.2.3".
var version = ""

// versionString is the release version, the module version for go install, or "dev".
func versionString() string {
	if version != "" {
		return version
	}
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		return bi.Main.Version
	}
	return "dev"
}

func main() {
	if len(os.Args) < 2 {
		exitUsage()
	}
	if err := run(os.Args[1], os.Args[2:]); err != nil {
		fmt.Fprintln(os.Stderr, "orna:", err)
		os.Exit(1)
	}
}

func exitUsage() {
	fmt.Fprint(os.Stderr, usage)
	os.Exit(2)
}

// run runs one orna command. Wrong usage exits with status 2.
func run(cmd string, args []string) error {
	switch cmd {
	case "version", "-version", "--version":
		if len(args) == 0 {
			fmt.Println("orna", versionString())
			return nil
		}
	case "help", "-help", "--help", "-h":
		if len(args) == 0 {
			fmt.Print(usage)
			return nil
		}
	case "install-chrome":
		if len(args) == 0 {
			bin, err := ornadoc.InstallChrome(os.Stderr)
			if err == nil {
				fmt.Println("installed", bin)
			}
			return err
		}
	case "config":
		return configCmd(args)
	case "new":
		return newCmd(args)
	case "plugin":
		return pluginCmd(args, os.Stdout)
	case "build", "check", "preview":
		if len(args) > 0 {
			return docCmd(cmd, args)
		}
	}
	exitUsage()
	return nil
}

func configCmd(args []string) error {
	fs := flag.NewFlagSet("config", flag.ExitOnError)
	out := fs.String("o", "", "write to this file instead of printing (never overwrites)")
	_ = fs.Parse(args)
	return writeConfig(*out, os.Stdout)
}

func newCmd(args []string) error {
	fs := flag.NewFlagSet("new", flag.ExitOnError)
	kind := fs.String("type", "doc", "starter: "+strings.Join(starterKinds, ", "))
	return newDoc(parseOne(fs, args), *kind)
}

// docCmd runs the commands that render documents, with the plugins loaded.
func docCmd(cmd string, args []string) error {
	if err := loadPlugins(); err != nil {
		return err
	}
	fs := flag.NewFlagSet(cmd, flag.ExitOnError)
	config := fs.String("config", "", "shared front matter file (default: $ORNA_CONFIG, else the nearest .ornarc)")
	root := fs.String("root", "", `folder that "/" paths start from (default: the document's folder)`)
	switch cmd {
	case "build":
		return buildCmd(fs, config, root, args)
	case "check":
		return checkCmd(fs, config, root, args)
	}
	return previewCmd(fs, config, root, args)
}

func buildCmd(fs *flag.FlagSet, config, root *string, args []string) error {
	out := fs.String("o", "", "output: .html or .pdf for a document, .pptx for a slide deck, a folder for a site (default dist)")
	base := fs.String("base", "", "with stdin (-): folder that includes, images and src: files resolve from")
	editable := fs.Bool("editable", false, "with a .pptx output: text and tables to edit in PowerPoint, instead of slides that look exactly like the HTML")
	in := parseOne(fs, args)
	if err := useConfig(*config); err != nil {
		return err
	}
	if !isDir(in) {
		return build(in, *out, *base, *root, *editable)
	}
	if *editable {
		return errors.New("-editable is for slide decks, not folders")
	}
	dist := cmp.Or(*out, "dist")
	if err := site.Build(in, dist, os.Stderr); err != nil {
		return err
	}
	return afterBuild(in, dist)
}

func checkCmd(fs *flag.FlagSet, config, root *string, args []string) error {
	_ = fs.Parse(args)
	if err := useConfig(*config); err != nil {
		return err
	}
	if fs.NArg() == 0 {
		exitUsage()
	}
	if check(fs.Args(), *root, os.Stdout) > 0 {
		os.Exit(1) // each failure is already reported
	}
	return nil
}

func previewCmd(fs *flag.FlagSet, config, root *string, args []string) error {
	addr := fs.String("addr", previewAddr(), "listen address; a port range such as 127.0.0.1:4321-4340 takes the first free port")
	fs.DurationVar(&reloadEvery, "interval", reloadEvery, "how often the open page checks for changes, e.g. 50ms")
	in := parseOne(fs, args)
	if err := useConfig(*config); err != nil {
		return err
	}
	return preview(in, *root, *addr)
}

// parseOne parses arguments that name one file or folder, with flags before
// or after it, and returns the name. Anything else is wrong usage.
func parseOne(fs *flag.FlagSet, args []string) string {
	_ = fs.Parse(args)
	name := fs.Arg(0)
	if fs.NArg() > 0 {
		_ = fs.Parse(fs.Args()[1:])
	}
	switch {
	case fs.NArg() > 0:
		fmt.Fprintf(os.Stderr, "orna: unexpected argument %q: orna %s takes one file or folder\n\n%s", fs.Arg(0), fs.Name(), usage)
	case name == "":
		fmt.Fprint(os.Stderr, usage)
	default:
		return name
	}
	os.Exit(2)
	return ""
}

// writeConfig prints the default config, or writes it to out if that file does not exist yet.
func writeConfig(out string, stdout io.Writer) error {
	if out == "" {
		_, err := io.WriteString(stdout, core.DefaultConfig)
		return err
	}
	return createFile(out, core.DefaultConfig)
}

// useConfig makes every page of this run use the config file at path, through
// ORNA_CONFIG, which documents, sites and previews all read.
func useConfig(path string) error {
	if path == "" {
		return nil
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	if st, err := os.Stat(abs); err != nil || st.IsDir() {
		return fmt.Errorf("-config %s: not a file", path)
	}
	return os.Setenv("ORNA_CONFIG", abs)
}

func sameFile(a, b string) bool {
	sa, errA := os.Stat(a)
	sb, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(sa, sb)
}

func isDir(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

// renderInput is the HTML of renderDoc.
func renderInput(in, base, root string) ([]byte, error) {
	r, err := renderDoc(in, base, root)
	if err != nil {
		return nil, err
	}
	return r.HTML, nil
}

// renderDoc renders a file (it may reference files in its folder), or
// stdin for "-" (file references resolve from base, if given). Paths that
// start with "/" resolve from root, which defaults to the document's folder.
func renderDoc(in, base, root string) (*ornadoc.Result, error) {
	src, base, err := readInput(in, base)
	if err != nil {
		return nil, err
	}
	page := ""
	if in != "-" {
		page = filepath.Base(in) // gives the page id; stdin has none
	}
	return ornadoc.RenderWith(src, ornadoc.Options{Dir: base, Root: root, Page: page})
}

// readInput reads a file, or stdin for "-"; dir is where its file references resolve.
func readInput(in, base string) (src []byte, dir string, err error) {
	if in == "-" {
		src, err = io.ReadAll(os.Stdin)
		return src, base, err
	}
	src, err = os.ReadFile(in)
	return src, filepath.Dir(in), err
}

// drawer draws a deck's charts and diagrams with Chrome. What it cannot draw
// is exported as text, with a warning on log.
func drawer(o ornadoc.Options, log io.Writer) pptx.Draw {
	base := cmp.Or(o.Dir, ".")
	noPlugin := errors.New("mermaid diagrams are exported as text: install the mermaid plugin to draw them (orna plugin add https://github.com/ornadoc/plugin-mermaid)")
	var failed error // Chrome does not work: do not try it for every block
	warned := false
	return func(block string, deck []byte) ([]byte, error) {
		if block == "mermaid" && !core.IsFence(block) {
			if !warned {
				warned = true
				fmt.Fprintln(log, "warning:", noPlugin)
			}
			return nil, noPlugin
		}
		if failed != nil {
			return nil, failed
		}
		var png []byte
		r, err := ornadoc.RenderWith(deck, o)
		if err == nil {
			png, err = ornadoc.HTMLToPNG(r.HTML, base, cmp.Or(o.Root, base))
			if err == nil {
				return png, nil
			}
		}
		if r == nil || errors.Is(err, ornadoc.ErrEmptyDrawing) { // only this block is at fault
			fmt.Fprintf(log, "warning: a %s is exported as text: %v\n", block, err)
			return nil, err
		}
		failed = err
		fmt.Fprintln(log, "warning: charts and diagrams are exported as text:", err)
		return nil, err
	}
}

// buildPPTX exports a slide deck as a PowerPoint file: slides that look exactly
// like the HTML, as pictures, or with editable as text, tables and pictures.
func buildPPTX(in, out, baseDir, root string, editable bool) error {
	src, dir, err := readInput(in, baseDir)
	if err != nil {
		return err
	}
	opts := ornadoc.Options{Dir: dir, Root: root}
	if in != "-" {
		opts.Page = filepath.Base(in) // the page id, for custom.css
	}
	r, err := ornadoc.RenderWith(src, opts) // the export skips what it cannot show: report mistakes as check does
	if err != nil {
		return fmt.Errorf("%s: %w", in, err)
	}
	site.WarnFiles(os.Stderr, in, r)
	var draw pptx.Draw
	if editable {
		draw = drawer(opts, os.Stderr)
	}
	data, err := pptx.BuildWith(src, opts, draw)
	if err != nil {
		return fmt.Errorf("%s: %w", in, err)
	}
	if !editable {
		if exact, err := exactPPTX(src, r, opts); err == nil {
			data = exact
		} else {
			fmt.Fprintln(os.Stderr, "warning: the slides are exported as editable text, which does not look like the HTML:", err)
		}
	}
	if err := os.WriteFile(out, data, 0o644); err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr, "wrote", out)
	return nil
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

func build(in, out, baseDir, root string, editable bool) error {
	if out != "" && sameFile(in, out) {
		return fmt.Errorf("%s: the output would replace the document itself; pick another file with -o", in)
	}
	if strings.EqualFold(filepath.Ext(out), ".pptx") {
		return buildPPTX(in, out, baseDir, root, editable)
	}
	if editable {
		return errors.New("-editable is for PowerPoint files: add -o deck.pptx")
	}
	r, err := renderDoc(in, baseDir, root)
	if err != nil {
		return fmt.Errorf("%s: %w", in, err)
	}
	site.WarnFiles(os.Stderr, in, r)
	page := r.HTML
	if in == "-" && out == "" {
		_, err = os.Stdout.Write(page)
		return err
	}
	if out == "" {
		out = strings.TrimSuffix(in, filepath.Ext(in)) + ".html"
	}
	if sameFile(in, out) {
		return fmt.Errorf("%s: the output would replace the document itself; pick another file with -o", in)
	}
	switch strings.ToLower(filepath.Ext(out)) {
	case ".pdf":
		base := "."
		if in != "-" {
			base = filepath.Dir(in)
		} else if baseDir != "" {
			base = baseDir
		}
		err = ornadoc.HTMLToPDFRoot(page, base, cmp.Or(root, base), out)
	case ".html", ".htm":
		err = os.WriteFile(out, page, 0o644)
	default:
		return fmt.Errorf("unsupported output %q (use .html, .pdf or .pptx)", out)
	}
	if err == nil {
		fmt.Fprintln(os.Stderr, "wrote", out)
	}
	return err
}
