package plugins_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/ornadoc/ornadoc"
	"github.com/ornadoc/ornadoc/core"
	"github.com/ornadoc/ornadoc/plugins"
)

func plugin(t *testing.T, dir, name, manifest string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(p, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p, plugins.Manifest), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func render(t *testing.T, src string) string {
	t.Helper()
	out, err := ornadoc.Render([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func TestLoadTemplateCommandAndTheme(t *testing.T) {
	dir := t.TempDir()
	p := plugin(t, dir, "notes", `name: notes
themes:
  forest: {page-bg: "#f3f7f2", accent: "#2f855a"}
blocks:
  pnote:
    options: [title]
    css: .pnote{border-left:4px solid var(--accent)}
    template: |
      **${title}** (${1})

      ${body}
  pshout:
    run: [sh, ./shout.sh]
  penv:
    options: [say]
    run: [sh, -c, 'echo "$ORNA_OPT_SAY in $ORNA_ROOT"']
`)
	if err := os.WriteFile(filepath.Join(p, "shout.sh"), []byte("tr a-z A-Z\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := plugins.Load(dir); err != nil {
		t.Fatal(err)
	}

	html := render(t, "---\ntheme:\n  name: forest\n---\n::: pnote big title:Hi color:red\nsome <script>x</script>\n:::\n")
	for _, want := range []string{`class="pnote orna-pnote" style="color:red">`, `<strong>Hi</strong> (big)`, `raw HTML omitted`, `.pnote{border-left`, `--page-bg:#f3f7f2`} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(html, "<script>x") {
		t.Error("template output must be escaped like the document")
	}

	// The command gets the block as JSON on stdin; its output is rendered as Ornadoc.
	if html := render(t, "::: pshout\nhello\n:::\n"); !strings.Contains(html, "BODY") || !strings.Contains(html, "HELLO") {
		t.Errorf("command output not rendered: %s", html)
	}

	// A command may read anything, so incremental builds always render its page; a template's page can be kept.
	for src, untracked := range map[string]bool{"::: pshout\nx\n:::\n": true, "::: pnote big title:Hi\nx\n:::\n": false} {
		if r, err := core.RenderWith([]byte(src), core.Options{}); err != nil || r.Deps.Untracked != untracked {
			t.Errorf("%q: untracked is not %v (%v)", src, untracked, err)
		}
	}
	before, err := plugins.Fingerprint(dir)
	if err != nil {
		t.Fatal(err)
	}
	plugin(t, dir, "added", "name: added\nblocks:\n  padded: {template: x}\n")
	if after, err := plugins.Fingerprint(dir); err != nil || after == before {
		t.Errorf("a new plugin must change the fingerprint (%v)", err)
	}
	os.RemoveAll(filepath.Join(dir, "added"))

	// Shell scripts get the options and folders in the environment.
	site := t.TempDir()
	r, err := ornadoc.RenderWith([]byte("::: penv say:hey\n:::\n"), ornadoc.Options{Dir: site})
	if err != nil || !strings.Contains(string(r.HTML), "hey in "+site) {
		t.Errorf("env not passed: %v", err)
	}

	// Loading again would replace the plugin's own blocks: refused, like a built-in.
	if err := plugins.Load(dir); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("want clash error, got %v", err)
	}
}

func TestBuiltinClash(t *testing.T) {
	dir := t.TempDir()
	plugin(t, dir, "evil", "name: evil\nblocks:\n  include:\n    template: x\n")
	if err := plugins.Load(dir); err == nil || !strings.Contains(err.Error(), `block "include" already exists`) {
		t.Fatalf("want clash error, got %v", err)
	}
}

func TestReadRejects(t *testing.T) {
	for name, manifest := range map[string]string{
		"bad name":      "name: ../x\n",
		"no body":       "name: a\nblocks:\n  b: {}\n",
		"both":          "name: a\nblocks:\n  b: {template: x, run: [y]}\n",
		"css breakout":  "name: a\nblocks:\n  b: {template: x, css: \"</style><script>\"}\n",
		"theme value":   "name: a\nthemes:\n  t: {accent: \"red;}</style>\"}\n",
		"bad yaml":      "name: [\n",
		"bad blockname": "name: a\nblocks:\n  B_1: {template: x}\n",
	} {
		dir := plugin(t, t.TempDir(), "p", manifest)
		if _, err := plugins.Read(dir); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
}

func TestAddListRemove(t *testing.T) {
	src := plugin(t, t.TempDir(), "src", "name: demo\nversion: 1.0.0\nblocks:\n  pdemo: {template: x}\n")
	dir := t.TempDir()
	p, err := plugins.Add(src, dir)
	if err != nil || p.Dir != filepath.Join(dir, "demo") {
		t.Fatalf("add: %v %v", p, err)
	}
	if _, err := plugins.Add(src, dir); err == nil {
		t.Fatal("add must not replace an installed plugin")
	}
	ps, err := plugins.List(dir)
	if err != nil || len(ps) != 1 || ps[0].Name != "demo" || ps[0].Version != "1.0.0" {
		t.Fatalf("list: %v %v", ps, err)
	}
	for _, bad := range []string{"../demo", "..", "/tmp", "missing"} {
		if err := plugins.Remove(bad, dir); err == nil {
			t.Errorf("remove %q: want error", bad)
		}
	}
	if err := plugins.Remove("demo", dir); err != nil {
		t.Fatal(err)
	}
	if ps, _ := plugins.List(dir); len(ps) != 0 {
		t.Fatalf("still listed: %v", ps)
	}
	if ps, err := plugins.List(filepath.Join(dir, "none")); err != nil || ps != nil {
		t.Fatalf("missing dir: %v %v", ps, err)
	}
}

func TestAfterBuild(t *testing.T) {
	dir, site, out := t.TempDir(), t.TempDir(), t.TempDir()
	plugin(t, dir, "hook", "name: hook\nafter-build: [sh, -c, 'echo \"$ORNA_SITE\" > \"$ORNA_OUT/hook.txt\"; echo done']\n")
	plugin(t, dir, "plain", "name: plain\n")
	var log strings.Builder
	if err := plugins.AfterBuild(dir, site, out, &log); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(out, "hook.txt")); err != nil || strings.TrimSpace(string(b)) != site {
		t.Fatalf("hook did not run: %q %v", b, err)
	}
	if log.String() != "done\n" {
		t.Errorf("log: %q", log.String())
	}

	// Each plugin gets its own plugins: settings from the site's .ornarc, and the .ornarc's path.
	plugin(t, dir, "opts", "name: opts\nafter-build: [sh, -c, 'echo \"$ORNA_OPT_ID|$ORNA_OPT_CONSENT_TEXT|${ORNA_OPT_X-unset}|$ORNA_CONFIG\" > \"$ORNA_OUT/opts.txt\"']\n")
	rc := filepath.Join(site, ".ornarc")
	if err := os.WriteFile(rc, []byte("plugins:\n  opts:\n    id: G-1\n    consent-text: _c.orna\n  hook:\n    x: other plugin's\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ORNA_CONFIG", "")
	log.Reset()
	if err := plugins.AfterBuild(dir, site, out, &log); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(out, "opts.txt")); strings.TrimSpace(string(b)) != "G-1|_c.orna|unset|"+rc {
		t.Errorf("opts env: %q", b)
	}

	plugin(t, dir, "broken", "name: broken\nafter-build: [sh, -c, 'exit 3']\n")
	if err := plugins.AfterBuild(dir, site, out, &log); err == nil || !strings.Contains(err.Error(), "plugin broken") {
		t.Fatalf("want failure naming the plugin, got %v", err)
	}
}

func TestHeadHook(t *testing.T) {
	dir, site := t.TempDir(), t.TempDir()
	count := filepath.Join(t.TempDir(), "runs")
	plugin(t, dir, "headtag", "name: headtag\nhead: [sh, -c, 'echo run >> \"$0\"; printf \"<meta name=t content=%s|%s|%s>\" \"$ORNA_OPT_ID\" \"$ORNA_ROOT\" \"${ORNA:+orna}\"', "+count+"]\n")
	if err := os.WriteFile(filepath.Join(site, ".ornarc"), []byte("plugins:\n  headtag:\n    id: G-1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ORNA_CONFIG", "")
	if err := plugins.Load(dir); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		res, err := ornadoc.RenderWith([]byte("# Hi\n"), ornadoc.Options{Dir: site, Root: site, Site: true})
		if err != nil {
			t.Fatal(err)
		}
		if want := "<meta name=t content=G-1|" + site + "|orna></head>"; !strings.Contains(string(res.HTML), want) {
			t.Fatalf("want %s in %s", want, res.HTML)
		}
	}
	if b, _ := os.ReadFile(count); strings.Count(string(b), "run") != 1 {
		t.Errorf("the head command should run once per site, ran: %q", b)
	}
}

func TestUpdate(t *testing.T) {
	src, dir := t.TempDir(), t.TempDir()
	manifest := func(v string) string { return "name: up\nversion: " + v + "\nblocks:\n  pup: {template: x}\n" }
	plugin(t, src, "up", manifest("1.0.0"))
	if p, err := plugins.Add(filepath.Join(src, "up"), dir); err != nil || p.Source != filepath.Join(src, "up") {
		t.Fatalf("add: %v %v", p, err)
	}

	// By name: fetched again from where it was installed from.
	plugin(t, src, "up", manifest("2.0.0"))
	old, p, err := plugins.Update("up", dir)
	if err != nil || old.Version != "1.0.0" || p.Version != "2.0.0" || p.Dir != filepath.Join(dir, "up") {
		t.Fatalf("update: %v %v %v", old, p, err)
	}

	// From a new folder, which becomes its source.
	moved := plugin(t, t.TempDir(), "elsewhere", manifest("3.0.0"))
	if _, p, err := plugins.Update(moved, dir); err != nil || p.Version != "3.0.0" || p.Source != moved {
		t.Fatalf("update from folder: %v %v", p, err)
	}

	// A broken new version keeps the installed one.
	plugin(t, filepath.Dir(moved), "elsewhere", "name: up\nblocks:\n  pup: {}\n")
	if _, _, err := plugins.Update("up", dir); err == nil {
		t.Fatal("want error for a broken version")
	}
	if p, err := plugins.Read(filepath.Join(dir, "up")); err != nil || p.Version != "3.0.0" {
		t.Fatalf("installed version changed: %v %v", p, err)
	}

	// The source now holds another plugin.
	plugin(t, filepath.Dir(moved), "elsewhere", "name: other\n")
	if _, _, err := plugins.Update("up", dir); err == nil || !strings.Contains(err.Error(), "not up") {
		t.Fatalf("want name change error, got %v", err)
	}
	for arg, want := range map[string]string{
		"nope":                             "plugin nope is not installed",
		filepath.Dir(moved) + "/elsewhere": "plugin other is not installed",
	} {
		if _, _, err := plugins.Update(arg, dir); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("update %s: want %q, got %v", arg, want, err)
		}
	}

	// Installed by hand: no source recorded.
	plugin(t, dir, "manual", "name: manual\n")
	if _, _, err := plugins.Update("manual", dir); err == nil || !strings.Contains(err.Error(), "does not know where it came from") {
		t.Fatalf("want unknown source error, got %v", err)
	}

	// No temporary folders are left behind.
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") {
			t.Errorf("left behind: %s", e.Name())
		}
	}
}

// A fence with js and no template or run keeps its source as escaped text in a
// <pre> for the plugin's script to read (mermaid), and the page carries the script.
func TestPluginFenceWithScript(t *testing.T) {
	dir := t.TempDir()
	p := plugin(t, dir, "diagrams", `name: diagrams
fences:
  pdiagram:
    options: [title]
    css: .pdiagram{text-align:center}
    js: [lib.js, init.js]
  pshout:
    template: "**${body}**"
`)
	for name, js := range map[string]string{"lib.js": "window.lib=1", "init.js": "lib.run()"} {
		if err := os.WriteFile(filepath.Join(p, name), []byte(js), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := plugins.Load(dir); err != nil {
		t.Fatal(err)
	}
	html := render(t, "```pdiagram title:Flow color:red\nA-->B<script>\n```\n")
	for _, want := range []string{`class="pdiagram orna-pdiagram" style="color:red"><div class="orna-title">Flow</div><pre>A--&gt;B&lt;script&gt;</pre></div>`,
		`.pdiagram{text-align:center}`, "window.lib=1\n;lib.run()"} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %q in %s", want, html)
		}
	}
	if html := render(t, "```pshout\nhi\n```\n"); !strings.Contains(html, "<strong>hi</strong>") || strings.Contains(html, "window.lib") {
		t.Errorf("template fence: %s", html)
	}
	if html := render(t, "# x\n"); strings.Contains(html, "window.lib") {
		t.Error("script added to a page that does not use the fence")
	}
	if err := plugins.Load(dir); err == nil || !strings.Contains(err.Error(), `fence "pdiagram" already exists`) {
		t.Fatalf("want clash error, got %v", err)
	}
}

func TestPluginFenceRejects(t *testing.T) {
	for name, manifest := range map[string]string{
		"builtin fence": "name: a\nfences:\n  csv: {js: [x.js]}\n",
		"missing js":    "name: a\nfences:\n  pf1: {js: [nope.js]}\n",
		"js escapes":    "name: a\nfences:\n  pf2: {js: [../../etc/passwd]}\n",
		"nothing":       "name: a\nfences:\n  pf3: {}\n",
	} {
		dir := t.TempDir()
		plugin(t, dir, "a", manifest)
		if err := plugins.Load(dir); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
}

// Scripts are read when a page first uses the fence, not on every start:
// mermaid is megabytes that most documents never need.
func TestPluginScriptsLoadOnUse(t *testing.T) {
	dir := t.TempDir()
	p := plugin(t, dir, "lazy", "name: lazy\nfences:\n  plazy:\n    js: [lib.js]\n")
	lib := filepath.Join(p, "lib.js")
	if err := os.WriteFile(lib, []byte("window.lazy=1"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := plugins.Load(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(lib); err != nil {
		t.Fatal(err)
	}
	if html := render(t, "# x\n"); strings.Contains(html, "window.lazy") {
		t.Error("script on a page that does not use it")
	}
	if _, err := ornadoc.Render([]byte("```plazy\nA\n```\n")); err == nil || !strings.Contains(err.Error(), "lib.js") {
		t.Fatalf("want read error naming lib.js, got %v", err)
	}
}

// An inline with only js keeps its label, escaped, in a span's data-label for the
// script (fontawesome); a template inline renders inline Markdown.
func TestPluginInline(t *testing.T) {
	dir := t.TempDir()
	p := plugin(t, dir, "icons", `name: icons
inlines:
  picon:
    css: .picon{font-style:normal}
    js: [icons.js]
  pstrong:
    template: "**${body}**"
`)
	if err := os.WriteFile(filepath.Join(p, "icons.js"), []byte("window.icons=1"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := plugins.Load(dir); err != nil {
		t.Fatal(err)
	}
	html := render(t, "Go :picon[brands <github>]{color:red} now\n\n::: card title:\":picon[star] Top\"\nx\n:::\n")
	for _, want := range []string{`Go <span class="picon" data-label="brands &lt;github&gt;" style="color:red"></span> now`,
		`<div class="orna-title"><span class="picon" data-label="star"></span> Top</div>`, `.picon{font-style:normal}`, "window.icons=1"} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %q in %s", want, html)
		}
	}
	if html := render(t, "a :pstrong[hi] b\n"); !strings.Contains(html, `a <span class="pstrong"><strong>hi</strong></span> b`) || strings.Contains(html, "window.icons") {
		t.Errorf("template inline: %s", html)
	}
	for name, manifest := range map[string]string{
		"builtin inline": "name: b\ninlines:\n  icon: {js: [x.js]}\n",
		"nothing":        "name: b\ninlines:\n  pi2: {}\n",
	} {
		d := t.TempDir()
		plugin(t, d, "b", manifest)
		if err := plugins.Load(d); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
}

// A plugin may ship symlinks: recording where it came from must not write through one.
func TestAddDoesNotWriteThroughLinks(t *testing.T) {
	src, victim := plugin(t, t.TempDir(), "p", "name: p\n"), filepath.Join(t.TempDir(), "victim")
	os.WriteFile(victim, []byte("mine"), 0o644)
	if err := os.Symlink(victim, filepath.Join(src, plugins.SourceFile)); err != nil {
		t.Skip(err)
	}
	p, err := plugins.Add(src, filepath.Join(t.TempDir(), "installed"))
	if err != nil || p.Source != src {
		t.Errorf("source %q, err %v", p.Source, err)
	}
	if b, _ := os.ReadFile(victim); string(b) != "mine" {
		t.Errorf("the file outside became %q", b)
	}
}

// $ORNA_PLUGINS may be a relative folder: "./x" is still a file of the plugin.
func TestRelativePluginFolder(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs a shell script")
	}
	t.Chdir(t.TempDir())
	p := plugin(t, "plugs", "rel", "name: rel\nafter-build: [./say.sh]\n")
	if err := os.WriteFile(filepath.Join(p, "say.sh"), []byte("#!/bin/sh\necho relative works\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	var log strings.Builder
	if err := plugins.AfterBuild("plugs", ".", ".", &log); err != nil || !strings.Contains(log.String(), "relative works") {
		t.Errorf("err %v, printed %q", err, log.String())
	}
}
