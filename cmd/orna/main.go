// Command orna converts, checks and previews .orna (or .md) documents.
//
//	orna build doc.orna            -> doc.html
//	orna build doc.orna -o doc.pdf -> PDF via headless Chrome
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"

	"github.com/ornadoc/ornadoc"
	"github.com/ornadoc/ornadoc/core"
)

const usage = `orna - Markdown with boxes, cards, backgrounds, charts and more

Usage:
  orna build <doc.orna|.md> [-o out.html|out.pdf]   render one document
  orna build <deck.orna> -o deck.pptx [-editable]   PowerPoint (Google Slides) that looks like the HTML;
                                                  -editable: text and tables to edit, a simpler look
  orna build - [-base dir] [-o out.html|out.pdf]  read stdin; -base resolves includes/images
  orna build <folder> [-o dist] [-rebuild-all]    build a website from a folder; the next builds render
                                                  only the pages that changed, or all with -rebuild-all
  orna build ... [-strict] [-json] [-format html|pdf|pptx]
                                                  -strict: fail on warnings, writing nothing;
                                                  -json: print a report of the build;
                                                  -format: the output format, without -o or its extension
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

  -output is the same as -o, and every flag also works with two dashes (--strict).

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

// docCmd runs the commands that render documents.
func docCmd(cmd string, args []string) error {
	fs := flag.NewFlagSet(cmd, flag.ExitOnError)
	config := fs.String("config", "", "shared front matter file (default: $ORNA_CONFIG, else the nearest .ornarc)")
	root := fs.String("root", "", `folder that "/" paths start from (default: the document's folder)`)
	if cmd == "build" {
		return buildCmd(fs, config, root, args) // loads the plugins itself, to report a broken one
	}
	if err := loadPlugins(); err != nil {
		return err
	}
	if cmd == "check" {
		return checkCmd(fs, config, root, args)
	}
	return previewCmd(fs, config, root, args)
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
