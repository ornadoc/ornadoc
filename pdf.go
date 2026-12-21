package ornadoc

import (
	"bytes"
	"context"
	"crypto/rand"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// findChrome returns a headless-capable browser: $ORNA_CHROME or the first found on PATH.
// chromePaths are the usual install locations on macOS and Windows, where
// browsers are not on PATH.
var chromePaths = []string{
	"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
	"/Applications/Chromium.app/Contents/MacOS/Chromium",
	"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
	`${ProgramFiles}\Google\Chrome\Application\chrome.exe`,
	`${ProgramFiles(x86)}\Google\Chrome\Application\chrome.exe`,
	`${LocalAppData}\Google\Chrome\Application\chrome.exe`,
	`${ProgramFiles(x86)}\Microsoft\Edge\Application\msedge.exe`,
}

func findChrome() (string, error) {
	if p := os.Getenv("ORNA_CHROME"); p != "" {
		return p, nil
	}
	for _, name := range []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "microsoft-edge"} {
		if p, err := exec.LookPath(name); err == nil {
			return p, nil
		}
	}
	for _, p := range chromePaths {
		if _, err := os.Stat(os.ExpandEnv(p)); err == nil {
			return os.ExpandEnv(p), nil
		}
	}
	return "", fmt.Errorf("PDF export needs Chrome, Chromium or Edge (set ORNA_CHROME to its path)")
}

// HTMLToPDF prints an HTML page to pdfPath with headless Chrome. Relative
// images load from baseDir, and only from there: Chrome reads the page from
// a short-lived server on 127.0.0.1 that serves just that folder, never the
// rest of the disk, hidden files or what symlinks point to outside it.
func HTMLToPDF(page []byte, baseDir, pdfPath string) error {
	chrome, err := findChrome()
	if err != nil {
		return err
	}
	out, err := filepath.Abs(pdfPath)
	if err != nil {
		return err
	}
	pageURL, stop, err := printServer(page, baseDir)
	if err != nil {
		return err
	}
	defer stop()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, chrome, "--headless=new", "--disable-gpu", "--no-pdf-header-footer",
		"--virtual-time-budget=15000", // let scripts (math, plugin diagrams) finish before printing
		"--print-to-pdf="+out, pageURL)
	if msg, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("chrome print failed: %w\n%s", err, msg)
	}
	if _, err := os.Stat(out); err != nil {
		return fmt.Errorf("chrome did not produce %s", out)
	}
	return nil
}

// pdfLinksJS drops links a PDF cannot follow (other local pages): they would
// only carry this computer's address into the file. Web, mail and in-page
// links stay.
const pdfLinksJS = `<script>document.querySelectorAll("a[href]").forEach(function(a){
if(!/^(https?:|mailto:|#)/i.test(a.getAttribute("href")))a.removeAttribute("href")})</script>`

// BeforeBodyEnd inserts s before the page's own </body>, the last one:
// inlined libraries (MathJax, plugins) contain "</body>" inside their code.
func BeforeBodyEnd(page []byte, s string) []byte {
	i := bytes.LastIndex(page, []byte("</body>"))
	if i < 0 {
		return append(page, s...)
	}
	return slices.Concat(page[:i], []byte(s), page[i:]) // one copy, not three
}

// printServer serves page and the files of dir on a random loopback port,
// under a random path other local programs cannot guess. stop shuts it down.
func printServer(page []byte, dir string) (pageURL string, stop func(), err error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", nil, err
	}
	prefix := "/" + rand.Text() + "/"
	page = BeforeBodyEnd(page, pdfLinksJS)
	files := http.StripPrefix(prefix, http.FileServerFS(root.FS()))
	mux := http.NewServeMux()
	mux.HandleFunc(prefix+"__orna_print.html", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(page)
	})
	mux.HandleFunc(prefix, func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/.") { // no hidden files (.env, .git)
			http.NotFound(w, r)
			return
		}
		files.ServeHTTP(w, r)
	})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		root.Close()
		return "", nil, err
	}
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	go srv.Serve(ln)
	return "http://" + ln.Addr().String() + prefix + "__orna_print.html", func() { srv.Close(); root.Close() }, nil
}
