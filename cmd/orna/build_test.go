package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuild(t *testing.T) {
	t.Setenv("ORNA_CONFIG", "")
	dir := t.TempDir()
	good := write(t, dir, "good.orna", "# Good\n")
	bad := write(t, dir, "bad.orna", "::: nope\n:::\n")
	deck := write(t, dir, "deck.orna", "---\nlayout: slides\n---\n# One\n")

	tests := []struct {
		name, in, out string
		wantFile      string // file that must exist afterwards
		wantErr       string
	}{
		{"default html next to source", good, "", filepath.Join(dir, "good.html"), ""},
		{"explicit .htm", good, filepath.Join(dir, "x.htm"), filepath.Join(dir, "x.htm"), ""},
		{"upper-case pptx", deck, filepath.Join(dir, "d.PPTX"), filepath.Join(dir, "d.PPTX"), ""},
		{"unsupported output", good, filepath.Join(dir, "x.txt"), "", "unsupported output"},
		{"broken document", bad, "", "", "unknown block"},
		{"missing input", filepath.Join(dir, "nope.orna"), "", "", "nope.orna"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := build(tt.in, buildOptions{out: tt.out}, newReport(io.Discard))
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if st, err := os.Stat(tt.wantFile); err != nil || st.Size() == 0 {
				t.Fatalf("%s not written: %v", tt.wantFile, err)
			}
		})
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "good.html")); !bytes.Contains(b, []byte(`<h1 id="good">Good</h1>`)) {
		t.Error("good.html does not hold the rendered heading")
	}
}

func TestVersionString(t *testing.T) {
	if v := versionString(); v == "" {
		t.Error("empty version")
	}
	old := version
	t.Cleanup(func() { version = old })
	version = "v9.9.9"
	if v := versionString(); v != "v9.9.9" {
		t.Errorf("versionString() = %q, want the release version", v)
	}
}

// Next to a document someone else made, doc.html may be a symlink to any file:
// only an output the user names may follow it.
func TestDefaultOutputIsNotALink(t *testing.T) {
	t.Setenv("ORNA_CONFIG", "")
	t.Setenv("ORNA_PLUGINS", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Chdir(t.TempDir())
	victim := write(t, t.TempDir(), "victim", "mine")
	write(t, ".", "doc.orna", "# Doc\n")
	os.Mkdir("site", 0o755)
	write(t, "site", "index.orna", "# Home\n")
	outside := t.TempDir()
	if err := errors.Join(os.Symlink(victim, "doc.html"), os.Symlink(outside, "dist")); err != nil {
		t.Skip(err)
	}
	for _, in := range []string{"doc.orna", "site"} {
		err := runBuild(in, "", buildOptions{}, newReport(io.Discard))
		if err == nil || !strings.Contains(err.Error(), "symbolic link") {
			t.Errorf("%s: want symbolic link, got %v", in, err)
		}
	}
	if b, _ := os.ReadFile(victim); string(b) != "mine" {
		t.Errorf("the file outside became %q", b)
	}
	if files, _ := os.ReadDir(outside); len(files) > 0 {
		t.Errorf("wrote %v outside", files)
	}
	for in, out := range map[string]string{"doc.orna": "doc.html", "site": "dist"} {
		if err := runBuild(in, "", buildOptions{out: out}, newReport(io.Discard)); err != nil {
			t.Errorf("control: -o %s: %v", out, err)
		}
	}
}
