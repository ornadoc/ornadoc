package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPPTXReportsErrors(t *testing.T) {
	t.Setenv("ORNA_CONFIG", "")
	dir := t.TempDir()
	for name, body := range map[string]string{
		"block": "::: bogus\nx\n:::\n",
		"excel": "```excel src:gone.xlsx\n```\n",
	} {
		in := write(t, dir, name+".orna", "---\nlayout: slides\n---\n# A\n\n"+body)
		out := filepath.Join(dir, name+".pptx")
		if err := build(in, buildOptions{out: out}, newReport(io.Discard)); err == nil {
			t.Errorf("%s: no error", name)
		}
		if _, err := os.Stat(out); !os.IsNotExist(err) {
			t.Errorf("%s: a file was written", name)
		}
	}
}

func TestPluginAddKeepsOnlyWorkingPlugins(t *testing.T) {
	for name, manifest := range map[string]string{
		"clash":     "name: broken\nblocks:\n  card: {template: x}\n",
		"no script": "name: broken\nfences:\n  brokenfence: {js: [gone.js]}\n",
	} {
		dir := filepath.Join(t.TempDir(), "plugins")
		t.Setenv("ORNA_PLUGINS", dir)
		src := t.TempDir()
		write(t, src, "plugin.yaml", manifest)
		var out bytes.Buffer
		if err := pluginCmd([]string{"add", src}, &out); err == nil || !strings.Contains(err.Error(), "broken") {
			t.Errorf("%s: err = %v", name, err)
		}
		if out.Len() > 0 {
			t.Errorf("%s: printed %q", name, out.String())
		}
		if _, err := os.Stat(filepath.Join(dir, "broken")); !os.IsNotExist(err) {
			t.Errorf("%s: the plugin was kept", name)
		}
		if err := loadPlugins(); err != nil {
			t.Errorf("%s: later commands fail: %v", name, err)
		}
	}
}

func TestCheckWarnsAboutImages(t *testing.T) {
	t.Setenv("ORNA_CONFIG", "")
	doc := write(t, t.TempDir(), "doc.orna", "![x](gone.png)\n")
	var out bytes.Buffer
	if n := check([]string{doc}, "", &out); n != 0 || !strings.Contains(out.String(), "warn "+doc+": image gone.png") {
		t.Errorf("%d failed:\n%s", n, out.String())
	}
}
