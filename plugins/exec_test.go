package plugins

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// A child of the command that keeps its output open must not outlive the timeout.
func TestExecTimeoutWithChild(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs sh")
	}
	p := &Plugin{Name: "slow", Dir: t.TempDir()}
	var out bytes.Buffer
	start := time.Now()
	err := p.exec([]string{"sh", "-c", "sleep 8 & wait"}, os.Environ(), nil, &out, &out, 100*time.Millisecond)
	if err == nil {
		t.Error("want a timeout error")
	}
	if d := time.Since(start); d > 6*time.Second {
		t.Errorf("returned after %s", d)
	}
}

func TestReadSameErrorEachTime(t *testing.T) {
	dir := t.TempDir()
	manifest := "name: bad\nblocks:\n  a: {}\n  b: {}\n  c: {}\n  d: {}\n"
	if err := os.WriteFile(filepath.Join(dir, Manifest), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	for range 50 {
		if _, err := Read(dir); err == nil || err.Error() != "block a: give either template or run" {
			t.Fatalf("err = %v, want the one about block a", err)
		}
	}
}
