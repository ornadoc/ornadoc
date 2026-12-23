package ornadoc

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// chromeServer serves a download list and a zip with the given files.
func chromeServer(t *testing.T, files map[string]string) string {
	t.Helper()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for name, body := range files {
		h := &zip.FileHeader{Name: name}
		h.SetMode(0o755)
		w, err := z.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		io.WriteString(w, body)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	mux.HandleFunc("/list", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, `{"channels":{"Stable":{"version":"1.2","downloads":{"chrome-headless-shell":[{"platform":"other","url":"x"},{"platform":%q,"url":%q}]}}}}`,
			chromePlatform(), srv.URL+"/zip")
	})
	mux.HandleFunc("/zip", func(w http.ResponseWriter, _ *http.Request) { w.Write(buf.Bytes()) })
	return srv.URL + "/list"
}

// ownConfigDir points os.UserConfigDir at an empty folder.
func ownConfigDir(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	for _, v := range []string{"HOME", "XDG_CONFIG_HOME", "AppData"} {
		t.Setenv(v, dir)
	}
	t.Setenv("ORNA_CHROME", "")
}

func TestInstallChrome(t *testing.T) {
	if runtime.GOOS == "windows" || chromePlatform() == "" {
		t.Skip("the fake browser is a shell script")
	}
	ownConfigDir(t)
	bin := filepath.ToSlash(chromeBin(""))
	good := func(v string) map[string]string { return map[string]string{bin: "#!/bin/sh\n# " + v + "\n"} }

	for _, v := range []string{"one", "two"} { // the second replaces the first
		got, err := installChrome(chromeServer(t, good(v)), io.Discard)
		if err != nil {
			t.Fatal(err)
		}
		if b, _ := os.ReadFile(got); !strings.Contains(string(b), v) {
			t.Errorf("installed %q, want version %s", b, v)
		}
		if found, err := findChrome(); err != nil || found != got {
			t.Errorf("findChrome() = %q, %v, want %q", found, err, got)
		}
	}

	bad := map[string]string{
		"does not start":  chromeServer(t, map[string]string{bin: "#!/bin/sh\necho missing libnss3.so\nexit 1\n"}),
		"missing program": chromeServer(t, map[string]string{"readme": "x"}),
		"leaves folder":   chromeServer(t, map[string]string{bin: "#!/bin/sh\n", "../../evil": "x"}),
		"no list":         chromeServer(t, nil) + "/404",
	}
	for name, list := range bad {
		if _, err := installChrome(list, io.Discard); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	dir, _ := chromeDir()
	if b, _ := os.ReadFile(chromeBin(dir)); !strings.Contains(string(b), "two") {
		t.Errorf("a failed install must keep the old browser, got %q", b)
	}
	if left, _ := os.ReadDir(filepath.Dir(dir)); len(left) != 1 {
		t.Errorf("files left behind: %v", left)
	}
}
