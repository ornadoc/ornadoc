// Command orna converts, checks and previews .orna (or .md) documents.
//
//	orna build doc.orna            -> doc.html
//	orna build doc.orna -o doc.pdf -> PDF via headless Chrome
package main

import (
	"cmp"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"

	"github.com/ornadoc/ornadoc"
	"github.com/ornadoc/ornadoc/core"
	"github.com/ornadoc/ornadoc/pptx"
	"github.com/ornadoc/ornadoc/site"
)

const usage = `orna - Markdown with boxes, cards, backgrounds, charts and more

Usage:
  orna build <doc.orna|.md> [-o out.html|out.pdf]   render one document
  orna build <deck.orna> -o deck.pptx                editable PowerPoint (Google Slides) of a slide deck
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
	if len(os.Args) == 2 && (os.Args[1] == "version" || os.Args[1] == "-version" || os.Args[1] == "--version") {
		fmt.Println("orna", versionString())
		return
	}
	if len(os.Args) == 2 && slices.Contains([]string{"help", "-help", "--help", "-h"}, os.Args[1]) {
		fmt.Print(usage)
		return
	}
	if len(os.Args) >= 2 && os.Args[1] == "config" {
		fs := flag.NewFlagSet("config", flag.ExitOnError)
		out := fs.String("o", "", "write to this file instead of printing (never overwrites)")
		_ = fs.Parse(os.Args[2:])
		if err := writeConfig(*out, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, "orna:", err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) >= 2 && os.Args[1] == "new" {
		fs := flag.NewFlagSet("new", flag.ExitOnError)
		kind := fs.String("type", "doc", "starter: "+strings.Join(starterKinds, ", "))
		if err := newDoc(parseOne(fs, os.Args[2:]), *kind); err != nil {
			fmt.Fprintln(os.Stderr, "orna:", err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) >= 2 && os.Args[1] == "plugin" {
		if err := pluginCmd(os.Args[2:], os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, "orna:", err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) < 3 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if err := loadPlugins(); err != nil {
		fmt.Fprintln(os.Stderr, "orna:", err)
		os.Exit(1)
	}
	cmd, args := os.Args[1], os.Args[2:]
	fs := flag.NewFlagSet(cmd, flag.ExitOnError)
	config := fs.String("config", "", "shared front matter file (default: $ORNA_CONFIG, else the nearest .ornarc)")
	var err error
	switch cmd {
	case "build":
		out := fs.String("o", "", "output: .html or .pdf for a document, .pptx for a slide deck, a folder for a site (default dist)")
		base := fs.String("base", "", "with stdin (-): folder that includes, images and src: files resolve from")
		root := fs.String("root", "", `folder that "/" paths start from (default: the document's folder)`)
		in := parseOne(fs, args)
		if err = useConfig(*config); err != nil {
			break
		}
		if isDir(in) {
			if *out == "" {
				*out = "dist"
			}
			if err = site.Build(in, *out, os.Stderr); err == nil {
				err = afterBuild(in, *out)
			}
			break
		}
		err = build(in, *out, *base, *root)
	case "check":
		root := fs.String("root", "", `folder that "/" paths start from (default: each document's folder)`)
		_ = fs.Parse(args)
		if err = useConfig(*config); err != nil {
			break
		}
		if fs.NArg() == 0 {
			fmt.Fprint(os.Stderr, usage)
			os.Exit(2)
		}
		if check(fs.Args(), *root, os.Stdout) > 0 {
			os.Exit(1)
		}
	case "preview":
		addr := fs.String("addr", previewAddr(), "listen address; a port range such as 127.0.0.1:4321-4340 takes the first free port")
		root := fs.String("root", "", `folder that "/" paths start from (default: the document's folder)`)
		fs.DurationVar(&reloadEvery, "interval", reloadEvery, "how often the open page checks for changes, e.g. 50ms")
		in := parseOne(fs, args)
		if err = useConfig(*config); err != nil {
			break
		}
		err = preview(in, *root, *addr)
	default:
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "orna:", err)
		os.Exit(1)
	}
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
	f, err := os.OpenFile(out, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	if _, err = io.WriteString(f, core.DefaultConfig); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err == nil {
		fmt.Fprintln(os.Stderr, "wrote", out)
	}
	return err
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

// renderInput renders a file (it may reference files in its folder), or
// stdin for "-" (file references resolve from base, if given). Paths that
// start with "/" resolve from root, which defaults to the document's folder.
func renderInput(in, base, root string) ([]byte, error) {
	src, base, err := readInput(in, base)
	if err != nil {
		return nil, err
	}
	page := ""
	if in != "-" {
		page = filepath.Base(in) // gives the page id; stdin has none
	}
	r, err := ornadoc.RenderWith(src, ornadoc.Options{Dir: base, Root: root, Page: page})
	if err != nil {
		return nil, err
	}
	return r.HTML, nil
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

// buildPPTX exports a slide deck as an editable PowerPoint file.
func buildPPTX(in, out, baseDir, root string) error {
	src, dir, err := readInput(in, baseDir)
	if err != nil {
		return err
	}
	data, err := pptx.Build(src, ornadoc.Options{Dir: dir, Root: root})
	if err != nil {
		return fmt.Errorf("%s: %w", in, err)
	}
	if err := os.WriteFile(out, data, 0o644); err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr, "wrote", out)
	return nil
}

func build(in, out, baseDir, root string) error {
	if strings.EqualFold(filepath.Ext(out), ".pptx") {
		return buildPPTX(in, out, baseDir, root)
	}
	page, err := renderInput(in, baseDir, root)
	if err != nil {
		return fmt.Errorf("%s: %w", in, err)
	}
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
