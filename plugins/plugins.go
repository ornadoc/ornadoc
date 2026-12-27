// Package plugins loads Ornadoc plugins: folders with a plugin.yaml that add
// themes and ::: blocks to the orna CLI without rebuilding it.
//
//	name: callout
//	themes:
//	  forest: {page-bg: "#f3f7f2", text: "#1f2d1c", accent: "#2f855a"}
//	blocks:
//	  note:
//	    options: [title]
//	    css: .note{border-left:4px solid var(--accent);padding-left:1em}
//	    template: |
//	      **${title}**
//
//	      ${body}
//	  quote:
//	    run: [python3, quote.py]   # gets the block as JSON, prints Ornadoc source
//	after-build: [bash, ./post.sh] # runs after `orna build <folder>`, e.g. to write sitemap.xml
//
// Plugin output is Ornadoc source, rendered like the document itself, so a
// document using a plugin block still cannot inject HTML or scripts.
package plugins

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ornadoc/ornadoc/core"
	"gopkg.in/yaml.v3"
)

// Manifest is the file plugin.yaml, at the top of a plugin's folder.
const Manifest = "plugin.yaml"

// RunTimeout stops a block command that hangs, so builds and previews go on.
const RunTimeout = 10 * time.Second

// BuildTimeout stops an after-build command that hangs.
const BuildTimeout = 2 * time.Minute

// waitDelay is how long a stopped command's children may keep its output open;
// without it, one that hangs would hold up the build past the timeout.
const waitDelay = 2 * time.Second

// Plugin is a parsed plugin.yaml.
type Plugin struct {
	Name        string                       `yaml:"name"`
	Version     string                       `yaml:"version"`
	Description string                       `yaml:"description"`
	Themes      map[string]map[string]string `yaml:"themes"`
	Blocks      map[string]Block             `yaml:"blocks"`
	Fences      map[string]Block             `yaml:"fences"`      // ```name blocks
	Inlines     map[string]Block             `yaml:"inlines"`     // :name[label] elements
	AfterBuild  []string                     `yaml:"after-build"` // command run after a website build
	Head        []string                     `yaml:"head"`        // command whose output goes in every website page's <head>
	Dir         string                       `yaml:"-"`
	Source      string                       `yaml:"-"` // where it was installed from, if known
}

// Block is one ::: block a plugin adds: a template or a command.
type Block struct {
	Options  []string `yaml:"options"`  // attributes the block reads, as ${name}
	Void     bool     `yaml:"void"`     // one line, no body and no closing :::
	CSS      string   `yaml:"css"`      // added to pages that use the block
	Template string   `yaml:"template"` // Ornadoc source with ${body}, ${option}, ${1}...
	Run      []string `yaml:"run"`      // command; "./x" is relative to the plugin folder
	JS       []string `yaml:"js"`       // script files of the plugin, added to pages that use the block
}

// Input is the JSON a block command reads on stdin.
type Input struct {
	Name  string            `json:"name"`
	Args  []string          `json:"args"`
	Attrs map[string]string `json:"attrs"`
	Body  string            `json:"body"`
	Dir   string            `json:"dir"`  // the document's folder, absolute ("" for stdin)
	Root  string            `json:"root"` // where "/" paths start: the site root, else dir
}

var nameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// Dir is where plugins are installed: $ORNA_PLUGINS, else the user config
// folder (~/.config/orna/plugins on Linux).
func Dir() (string, error) {
	if d := os.Getenv("ORNA_PLUGINS"); d != "" {
		return d, nil
	}
	d, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "orna", "plugins"), nil
}

// Read parses and checks the plugin in folder dir.
func Read(dir string) (*Plugin, error) {
	b, err := os.ReadFile(filepath.Join(dir, Manifest))
	if err != nil {
		return nil, err
	}
	p := &Plugin{Dir: dir}
	if src, err := os.ReadFile(filepath.Join(dir, SourceFile)); err == nil {
		p.Source = strings.TrimSpace(string(src))
	}
	if err := yaml.Unmarshal(b, p); err != nil {
		return nil, fmt.Errorf("%s: %w", Manifest, err)
	}
	if !nameRe.MatchString(p.Name) {
		return nil, fmt.Errorf("%s: name %q must be lowercase letters, digits and -", Manifest, p.Name)
	}
	for _, n := range sortedKeys(p.Themes) {
		vars := p.Themes[n]
		if !nameRe.MatchString(n) {
			return nil, fmt.Errorf("theme %q: names are lowercase letters, digits and -", n)
		}
		for _, k := range sortedKeys(vars) {
			if _, err := core.CSSValue(vars[k]); err != nil {
				return nil, fmt.Errorf("theme %s: %s: %w", n, k, err)
			}
		}
	}
	for _, k := range p.kinds() {
		for _, n := range sortedKeys(k.blocks) { // the same error first on every run
			if err := checkBlock(n, k.blocks[n], k.jsOnly); err != nil {
				return nil, fmt.Errorf("%s %w", k.name, err)
			}
		}
	}
	return p, nil
}

// kind is one of the three sorts of elements a plugin can add.
type kind struct {
	name     string
	blocks   map[string]Block
	jsOnly   bool // may have only js: its source then stays text for the script to read
	exists   func(name string) bool
	register func(name string, d core.Directive)
	render   func(Block, *core.Context, *core.Block) (string, error)
}

func (p *Plugin) kinds() []kind {
	return []kind{
		{"block", p.Blocks, false, core.IsBlock, core.Register, p.render},
		{"fence", p.Fences, true, core.IsFence, core.RegisterFence, p.render},
		{"inline", p.Inlines, true, core.IsInline, core.RegisterInline, p.renderInline},
	}
}

// checkBlock checks a block, fence or inline element.
func checkBlock(n string, bl Block, jsOnly bool) error {
	if !nameRe.MatchString(n) {
		return fmt.Errorf("%q: names are lowercase letters, digits and -", n)
	}
	tpl, run := bl.Template != "", len(bl.Run) > 0
	if tpl && run || !tpl && !run && !(jsOnly && len(bl.JS) > 0) {
		if jsOnly {
			return fmt.Errorf("%s: give template, run or js", n)
		}
		return fmt.Errorf("%s: give either template or run", n)
	}
	if strings.Contains(bl.CSS, "</") {
		return fmt.Errorf("%s: css must not contain \"</\"", n)
	}
	return nil
}

// List reads every plugin installed in dir, sorted by folder name. A missing
// dir means no plugins.
func List(dir string) ([]*Plugin, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []*Plugin
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		p, err := Read(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, fmt.Errorf("plugin %s: %w", e.Name(), err)
		}
		out = append(out, p)
	}
	return out, nil
}

// Load registers the themes and blocks of every plugin in dir. A plugin may
// not replace a built-in or another plugin's block or theme.
func Load(dir string) error {
	ps, err := List(dir)
	if err != nil {
		return err
	}
	for _, p := range ps {
		if err := p.Register(); err != nil {
			return err
		}
	}
	return nil
}

// Fingerprint changes when what the plugins in dir add to a page may have
// changed. The programs they run are not in it: pages that use one are never
// cached (see core.Context.NoCache), and head commands run in every build.
func Fingerprint(dir string) (string, error) {
	ps, err := List(dir)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	enc := json.NewEncoder(h)
	for _, p := range ps {
		if err := enc.Encode(p); err != nil {
			return "", err
		}
		for _, k := range p.kinds() {
			for _, n := range sortedKeys(k.blocks) {
				js, err := p.scripts(k.blocks[n].JS, true)
				if err != nil {
					return "", fmt.Errorf("plugin %s: %w", p.Name, err)
				}
				fmt.Fprintf(h, "%d\n%s", len(js), js)
			}
		}
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

// Register adds the plugin's themes and blocks, as Load does for every plugin.
func (p *Plugin) Register() error {
	if err := p.register(); err != nil {
		return fmt.Errorf("plugin %s: %w", p.Name, err)
	}
	return nil
}

func (p *Plugin) register() error {
	if len(p.Head) > 0 {
		core.RegisterHeadHook(p.Name, p.headHook())
	}
	for _, n := range sortedKeys(p.Themes) {
		if core.IsTheme(n) {
			return fmt.Errorf("theme %q already exists", n)
		}
		core.RegisterTheme(n, core.Theme{Vars: p.Themes[n]})
	}
	for _, k := range p.kinds() {
		for _, n := range sortedKeys(k.blocks) {
			if k.exists(n) {
				return fmt.Errorf("%s %q already exists", k.name, n)
			}
			d, err := p.directive(k.blocks[n], k.render)
			if err != nil {
				return fmt.Errorf("%s %s: %w", k.name, n, err)
			}
			k.register(n, d)
		}
	}
	return nil
}

// directive checks the block's script files now but reads them only when a
// page first uses the block; a read error then fails that block's render.
func (p *Plugin) directive(bl Block, render func(Block, *core.Context, *core.Block) (string, error)) (core.Directive, error) {
	if _, err := p.scripts(bl.JS, false); err != nil {
		return core.Directive{}, err
	}
	load := sync.OnceValues(func() (string, error) { return p.scripts(bl.JS, true) })
	d := core.Directive{Void: bl.Void, Options: bl.Options, CSS: bl.CSS,
		Render: func(ctx *core.Context, b *core.Block) (string, error) {
			if _, err := load(); err != nil {
				return "", err
			}
			return render(bl, ctx, b)
		}}
	if len(bl.JS) > 0 {
		d.LoadJS = func() string { js, _ := load(); return js } // Render has already failed on its error
	}
	return d, nil
}

// scripts reads script files of the plugin, joined, or only checks that they
// exist; os.Root refuses paths that lead outside the plugin folder.
func (p *Plugin) scripts(files []string, read bool) (string, error) {
	if len(files) == 0 {
		return "", nil
	}
	r, err := os.OpenRoot(p.Dir)
	if err != nil {
		return "", err
	}
	defer r.Close()
	parts := make([]string, 0, len(files))
	for _, f := range files {
		if !read {
			if _, err := r.Stat(filepath.FromSlash(f)); err != nil {
				return "", err
			}
			continue
		}
		b, err := r.ReadFile(filepath.FromSlash(f))
		if err != nil {
			return "", err
		}
		parts = append(parts, string(b))
	}
	return strings.Join(parts, "\n;"), nil
}

// render turns the block into Ornadoc source (template or command), renders
// that, and wraps it in a div with the block's name and CSS properties. A
// fence with neither keeps its source as escaped text for its script.
func (p *Plugin) render(bl Block, ctx *core.Context, b *core.Block) (string, error) {
	style, err := b.Style()
	if err != nil {
		return "", err
	}
	open := `<div class="` + strings.ToLower(b.Name) + `"` + style + `>`
	if bl.Template == "" && len(bl.Run) == 0 {
		title := ""
		if t := b.Attrs["title"]; t != "" {
			title = `<div class="orna-title">` + html.EscapeString(t) + `</div>`
		}
		return open + title + `<pre>` + html.EscapeString(b.Body) + `</pre></div>`, nil
	}
	src, err := p.source(bl, ctx, b)
	if err != nil {
		return "", err
	}
	out, err := ctx.Render(src, b.Line+1)
	if err != nil {
		return "", err
	}
	return open + out + `</div>`, nil
}

// renderInline is render for :name[label] elements: a span. With no template
// or run, the label goes in data-label for the plugin's script, not in the
// text, so search, summaries and the table of contents never show it.
func (p *Plugin) renderInline(bl Block, ctx *core.Context, b *core.Block) (string, error) {
	style, err := b.Style()
	if err != nil {
		return "", err
	}
	span := `<span class="` + strings.ToLower(b.Name) + `"`
	if bl.Template == "" && len(bl.Run) == 0 {
		return span + ` data-label="` + html.EscapeString(b.Body) + `"` + style + `></span>`, nil
	}
	src, err := p.source(bl, ctx, b)
	if err != nil {
		return "", err
	}
	out, err := ctx.Inline(strings.TrimSpace(src))
	if err != nil {
		return "", err
	}
	return span + style + `>` + out + `</span>`, nil
}

// source is the Ornadoc source of a block: what its command prints, else its
// filled-in template.
func (p *Plugin) source(bl Block, ctx *core.Context, b *core.Block) (string, error) {
	if len(bl.Run) > 0 {
		return p.run(bl.Run, b, ctx)
	}
	return fill(bl.Template, b), nil
}

var placeholderRe = regexp.MustCompile(`\$\{([a-z0-9-]+)\}`)

// fill replaces ${body}, ${1}... (positional words) and ${option} in a template.
func fill(tpl string, b *core.Block) string {
	return placeholderRe.ReplaceAllStringFunc(tpl, func(m string) string {
		k := m[2 : len(m)-1]
		if k == "body" {
			return b.Body
		}
		if i, err := strconv.Atoi(k); err == nil && strconv.Itoa(i) == k {
			return b.Arg(i-1, "")
		}
		return b.Attrs[k]
	})
}

// run starts the block's command in the plugin folder, writes the block as
// JSON to its stdin and returns what it prints. For shell scripts, the
// folders and options are also in ORNA_DIR, ORNA_ROOT and ORNA_OPT_<NAME>.
func (p *Plugin) run(argv []string, b *core.Block, c *core.Context) (string, error) {
	c.NoCache() // the command may read anything
	in := Input{Name: b.Name, Args: b.Args, Attrs: b.Attrs, Body: b.Body, Dir: abs(c.Dir()), Root: abs(c.Root())}
	data, err := json.Marshal(in)
	if err != nil {
		return "", err
	}
	env := append(os.Environ(), "ORNA_DIR="+in.Dir, "ORNA_ROOT="+in.Root)
	for k, v := range b.Attrs {
		env = append(env, optEnv(k, v))
	}
	return p.output(argv, env, bytes.NewReader(data))
}

// output runs argv like exec and returns what it prints; an error includes its stderr.
func (p *Plugin) output(argv, env []string, stdin io.Reader) (string, error) {
	var stdout, stderr bytes.Buffer
	if err := p.exec(argv, env, stdin, &stdout, &stderr, RunTimeout); err != nil {
		return "", fmt.Errorf("%w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return stdout.String(), nil
}

// settingsEnv returns env plus the site's config file in ORNA_CONFIG and the
// plugin's own settings, from its plugins: <name>: group, in ORNA_OPT_<KEY>.
func (p *Plugin) settingsEnv(env []string, config string) ([]string, error) {
	out := slices.Clone(env)
	if config == "" {
		return out, nil
	}
	cfg, err := core.LoadConfig(config)
	if err != nil {
		return nil, err
	}
	out = append(out, "ORNA_CONFIG="+abs(config))
	prefix := "plugins." + strings.ToLower(p.Name) + "."
	for _, k := range sortedKeys(cfg) {
		if key, ok := strings.CutPrefix(k, prefix); ok {
			out = append(out, optEnv(key, cfg[k]))
		}
	}
	return out, nil
}

// headHook runs the plugin's head command with the site's folder in ORNA_ROOT
// and its settings, and returns what it prints. Once per site and config file:
// shortcut: a running preview keeps the first output, so changed settings need a restart.
func (p *Plugin) headHook() core.HeadHook {
	var mu sync.Mutex
	cache := map[[2]string]string{}
	return func(config, root string) (string, error) {
		mu.Lock()
		defer mu.Unlock()
		key := [2]string{config, root}
		if out, ok := cache[key]; ok {
			return out, nil
		}
		env, err := p.settingsEnv(append(os.Environ(), "ORNA_ROOT="+abs(root)), config)
		if err != nil {
			return "", err
		}
		out, err := p.output(p.Head, env, nil)
		if err != nil {
			return "", fmt.Errorf("head: %w", err)
		}
		cache[key] = out
		return out, nil
	}
}

// optEnv is an option as an environment variable: consent-text -> ORNA_OPT_CONSENT_TEXT=v.
func optEnv(k, v string) string {
	return "ORNA_OPT_" + strings.ToUpper(strings.ReplaceAll(k, "-", "_")) + "=" + v
}

// exec runs argv in the plugin folder; "./x" is a file of the plugin.
func (p *Plugin) exec(argv, env []string, stdin io.Reader, stdout, stderr io.Writer, timeout time.Duration) error {
	bin := argv[0]
	if strings.HasPrefix(bin, "./") || strings.HasPrefix(bin, ".\\") {
		bin = filepath.Join(abs(p.Dir), bin) // the command starts in p.Dir, where a relative one leads elsewhere
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, argv[1:]...)
	if self, err := os.Executable(); err == nil {
		env = append(slices.Clone(env), "ORNA="+self) // a plugin that runs orna runs this one
	}
	cmd.Dir, cmd.Env, cmd.Stdin, cmd.Stdout, cmd.Stderr = p.Dir, env, stdin, stdout, stderr
	cmd.WaitDelay = waitDelay
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			err = fmt.Errorf("timed out after %s", timeout)
		}
		return fmt.Errorf("plugin %s: %w", p.Name, err)
	}
	return nil
}

// AfterBuild runs the after-build command of every plugin in dir, once a
// website in folder site has been built into folder out. The commands get
// both folders, absolute, in ORNA_SITE and ORNA_OUT, the site's .ornarc in
// ORNA_CONFIG, and the plugin's own settings from its plugins: <name>: group
// in ORNA_OPT_<KEY>; what they print goes to log.
func AfterBuild(dir, site, out string, log io.Writer) error {
	ps, err := List(dir)
	if err != nil {
		return err
	}
	env := append(os.Environ(), "ORNA_SITE="+abs(site), "ORNA_OUT="+abs(out))
	for _, p := range ps {
		if len(p.AfterBuild) == 0 {
			continue
		}
		penv, err := p.settingsEnv(env, core.ConfigPath("", site))
		if err != nil {
			return err
		}
		if err := p.exec(p.AfterBuild, penv, nil, log, log, BuildTimeout); err != nil {
			return fmt.Errorf("after-build: %w", err)
		}
	}
	return nil
}

func abs(dir string) string {
	if dir == "" {
		return ""
	}
	if a, err := filepath.Abs(dir); err == nil {
		return a
	}
	return dir
}

func sortedKeys[V any](m map[string]V) []string {
	return slices.Sorted(maps.Keys(m))
}

// SourceFile is the file in an installed plugin's folder that says where it came
// from (a folder or a git URL), for Update.
const SourceFile = ".source"

// Add installs the plugin in folder src, or in the git repository at src
// (a URL), into dir as dir/<name>. It never replaces an installed plugin.
func Add(src, dir string) (*Plugin, error) {
	from, cleanup, err := fetch(src)
	if err != nil {
		return nil, err
	}
	defer cleanup()
	p, err := Read(from)
	if err != nil {
		return nil, err
	}
	dst := filepath.Join(dir, p.Name)
	if _, err := os.Stat(dst); err == nil {
		return nil, fmt.Errorf("plugin %s is already installed; update it with: orna plugin update %s", p.Name, p.Name)
	}
	if err := install(from, src, dst); err != nil {
		return nil, err
	}
	return Read(dst)
}

// Update replaces an installed plugin with a fresh copy. arg is the plugin's
// name, to fetch it again from where it was installed from, or a folder or
// git URL holding a new version of it. A new version that fails to copy or
// to read leaves the installed one as it was. It returns the old and new plugin.
func Update(arg, dir string) (old, updated *Plugin, err error) {
	src := arg
	if nameRe.MatchString(arg) {
		if old, err = Read(filepath.Join(dir, arg)); err == nil {
			if old.Source == "" {
				return nil, nil, fmt.Errorf("plugin %s does not know where it came from: run orna plugin update <folder|git-url> once", arg)
			}
			src = old.Source
		} else if _, statErr := os.Stat(arg); statErr != nil {
			return nil, nil, fmt.Errorf("plugin %s is not installed", arg)
		}
	}
	from, cleanup, err := fetch(src)
	if err != nil {
		return nil, nil, err
	}
	defer cleanup()
	p, err := Read(from)
	if err != nil {
		return nil, nil, err
	}
	if old != nil && p.Name != old.Name {
		return nil, nil, fmt.Errorf("%s now holds plugin %s, not %s", src, p.Name, old.Name)
	}
	dst := filepath.Join(dir, p.Name)
	if old == nil {
		if old, err = Read(dst); err != nil {
			return nil, nil, fmt.Errorf("plugin %s is not installed; install it with: orna plugin add %s", p.Name, src)
		}
	}
	// Copy next to it under hidden names (List skips them), then swap.
	next, prev := filepath.Join(dir, "."+p.Name+".new"), filepath.Join(dir, "."+p.Name+".old")
	os.RemoveAll(next)
	os.RemoveAll(prev)
	if err := install(from, src, next); err != nil {
		return nil, nil, err
	}
	if err := os.Rename(dst, prev); err != nil {
		os.RemoveAll(next)
		return nil, nil, err
	}
	if err := os.Rename(next, dst); err != nil {
		if rerr := os.Rename(prev, dst); rerr != nil { // put the old version back
			return nil, nil, fmt.Errorf("%w; restoring the old version failed, it is in %s: %w", err, prev, rerr)
		}
		os.RemoveAll(next)
		return nil, nil, err
	}
	os.RemoveAll(prev)
	updated, err = Read(dst)
	return old, updated, err
}

// isGitURL reports whether src names a git repository rather than a folder.
func isGitURL(src string) bool {
	return strings.Contains(src, "://") || strings.HasPrefix(src, "git@")
}

// fetch returns a folder holding the plugin at src: src itself, or a fresh
// clone when src is a git URL. cleanup removes the clone.
func fetch(src string) (from string, cleanup func(), err error) {
	if !isGitURL(src) {
		return src, func() {}, nil
	}
	tmp, err := os.MkdirTemp("", "orna-plugin-")
	if err != nil {
		return "", nil, err
	}
	cleanup = func() { os.RemoveAll(tmp) }
	cmd := exec.Command("git", "clone", "--depth", "1", "--", src, tmp)
	if out, err := cmd.CombinedOutput(); err != nil {
		cleanup()
		return "", nil, fmt.Errorf("git clone %s: %w: %s", src, err, strings.TrimSpace(string(out)))
	}
	os.RemoveAll(filepath.Join(tmp, ".git"))
	return tmp, cleanup, nil
}

// install copies the plugin in folder from to dst, which must not exist,
// and records src (absolute, for a folder) as its source.
func install(from, src, dst string) error {
	if !isGitURL(src) {
		src = abs(src)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	err := os.CopyFS(dst, os.DirFS(from))
	source := filepath.Join(dst, SourceFile)
	if err == nil {
		err = os.RemoveAll(source) // the plugin's own: a symlink would lead the write to another file
	}
	if err == nil {
		err = os.WriteFile(source, []byte(src+"\n"), 0o644)
	}
	if err != nil {
		os.RemoveAll(dst)
		return fmt.Errorf("copy %s: %w", src, err)
	}
	return nil
}

// Remove deletes the installed plugin name from dir.
func Remove(name, dir string) error {
	if !nameRe.MatchString(name) {
		return fmt.Errorf("invalid plugin name %q", name)
	}
	p := filepath.Join(dir, name)
	if _, err := os.Stat(filepath.Join(p, Manifest)); err != nil {
		return fmt.Errorf("plugin %s is not installed", name)
	}
	return os.RemoveAll(p)
}
