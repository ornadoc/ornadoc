package ornadoc

import (
	"bytes"
	"context"
	"crypto/rand"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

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

// findChrome returns a headless-capable browser: $ORNA_CHROME, else the
// one InstallChrome downloaded, else the first found on PATH or in
// chromePaths. chrome-headless-shell comes first: it
// starts about three times faster than full Chrome.
func findChrome() (string, error) {
	if p := os.Getenv("ORNA_CHROME"); p != "" {
		return p, nil
	}
	if dir, err := chromeDir(); err == nil {
		if _, err := os.Stat(chromeBin(dir)); err == nil {
			return chromeBin(dir), nil
		}
	}
	for _, name := range []string{"chrome-headless-shell", "google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "microsoft-edge"} {
		if p, err := exec.LookPath(name); err == nil {
			return p, nil
		}
	}
	for _, p := range chromePaths {
		if _, err := os.Stat(os.ExpandEnv(p)); err == nil {
			return os.ExpandEnv(p), nil
		}
	}
	return "", fmt.Errorf("PDF export and the pictures in PowerPoint and Word files need Chrome, Chromium or Edge: run `orna install-chrome`, or set ORNA_CHROME to its path")
}

// HTMLToPDF prints an HTML page to pdfPath with headless Chrome. Relative
// images load from baseDir, and only from there: Chrome reads the page from
// a short-lived server on 127.0.0.1 that serves just that folder, never the
// rest of the disk, hidden files or what symlinks point to outside it.
func HTMLToPDF(page []byte, baseDir, pdfPath string) error {
	return HTMLToPDFRoot(page, baseDir, baseDir, pdfPath)
}

// HTMLToPDFRoot is HTMLToPDF for a page of a website: baseDir is inside
// rootDir, "/x" images load from rootDir, and files are served from there.
func HTMLToPDFRoot(page []byte, baseDir, rootDir, pdfPath string) error {
	out, err := filepath.Abs(pdfPath)
	if err != nil {
		return err
	}
	return runChrome(page, baseDir, rootDir, out, "--no-pdf-header-footer",
		"--generate-pdf-document-outline", // the headings as bookmarks
		"--print-to-pdf="+out)
}

// runChrome opens the page in headless Chrome with args, which make it write out.
func runChrome(page []byte, baseDir, rootDir, out string, args ...string) error {
	old, _ := os.Stat(out) // nil if there is none
	if _, err := chromeOutput(page, baseDir, rootDir, args...); err != nil {
		return err
	}
	if st, err := os.Stat(out); err != nil || old != nil && st.ModTime().Equal(old.ModTime()) {
		return fmt.Errorf("chrome did not produce %s", out)
	}
	return nil
}

// chromeOutput opens the page in headless Chrome with args and returns what it prints.
func chromeOutput(page []byte, baseDir, rootDir string, args ...string) ([]byte, error) {
	chrome, err := findChrome()
	if err != nil {
		return nil, err
	}
	pageURL, stop, err := printServer(page, baseDir, rootDir)
	if err != nil {
		return nil, err
	}
	defer stop()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, chrome, slices.Concat([]string{"--headless=new", "--disable-gpu",
		"--virtual-time-budget=15000"}, // let scripts (math, plugin diagrams) finish before printing
		args, []string{pageURL})...)
	cmd.WaitDelay = 5 * time.Second // Chrome's child processes may keep the output open after a timeout
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("chrome print failed: %w\n%s", err, stderr.Bytes())
	}
	return stdout.Bytes(), nil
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
		return slices.Concat(page, []byte(s)) // append could write into the caller's array
	}
	return slices.Concat(page[:i], []byte(s), page[i:]) // one copy, not three
}

// printServer serves page, as a file in dir, and the files of rootDir on a
// random loopback port, under a random path other local programs cannot guess.
// "/x" addresses miss that path, so they need the cookie the page sets.
// stop shuts it down.
func printServer(page []byte, dir, rootDir string) (pageURL string, stop func(), err error) {
	rel, err := relDir(rootDir, dir)
	if err != nil {
		return "", nil, err
	}
	root, err := os.OpenRoot(rootDir)
	if err != nil {
		return "", nil, err
	}
	token := rand.Text()
	prefix := "/" + token + "/"
	pagePath := prefix + rel + "__orna_print.html"
	page = BeforeBodyEnd(page, pdfLinksJS)
	fileServer := http.FileServerFS(root.FS())
	files := http.StripPrefix(prefix, fileServer)
	mux := http.NewServeMux()
	mux.HandleFunc(prefix, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != pagePath {
			if strings.Contains(r.URL.Path, "/.") { // no hidden files (.env, .git)
				http.NotFound(w, r)
				return
			}
			files.ServeHTTP(w, r)
			return
		}
		http.SetCookie(w, &http.Cookie{Name: "orna", Value: token, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(page)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie("orna"); err != nil || c.Value != token || strings.Contains(r.URL.Path, "/.") {
			http.NotFound(w, r)
			return
		}
		fileServer.ServeHTTP(w, r)
	})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		root.Close()
		return "", nil, err
	}
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	go srv.Serve(ln)
	return "http://" + ln.Addr().String() + (&url.URL{Path: pagePath}).EscapedPath(), func() { srv.Close(); root.Close() }, nil
}

// relDir is dir's path inside root as a URL prefix: "" or "docs/".
func relDir(root, dir string) (string, error) {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(absRoot, absDir)
	if err != nil || rel != "." && !filepath.IsLocal(rel) {
		return "", fmt.Errorf("the document's folder %s is not inside the root %s", dir, root)
	}
	if rel == "." {
		return "", nil
	}
	return filepath.ToSlash(rel) + "/", nil
}
