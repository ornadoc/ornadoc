package ornadoc

import (
	"archive/zip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"time"
)

// chromeList is Google's list of the current Chrome for Testing downloads.
const chromeList = "https://googlechromelabs.github.io/chrome-for-testing/last-known-good-versions-with-downloads.json"

// chromePlatforms maps GOOS/GOARCH to the names Google uses.
var chromePlatforms = map[string]string{
	"linux/amd64":   "linux64",
	"linux/arm64":   "linux-arm64",
	"darwin/amd64":  "mac-x64",
	"darwin/arm64":  "mac-arm64",
	"windows/amd64": "win64",
	"windows/arm64": "win64", // no ARM build: Windows emulates x64
}

func chromePlatform() string { return chromePlatforms[runtime.GOOS+"/"+runtime.GOARCH] }

// chromeDir is where InstallChrome puts the browser, next to the plugins.
func chromeDir() (string, error) {
	d, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "orna", "chrome"), nil
}

// chromeBin is the browser's program inside dir.
func chromeBin(dir string) string {
	name := "chrome-headless-shell"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.Join(dir, "chrome-headless-shell-"+chromePlatform(), name)
}

// InstallChrome downloads Google's current chrome-headless-shell for this
// system into the user's orna folder, replacing an earlier one. HTMLToPDF then
// uses it. Progress goes to log; the result is the program's path.
func InstallChrome(log io.Writer) (string, error) {
	return installChrome(chromeList, log)
}

func installChrome(listURL string, log io.Writer) (string, error) {
	if chromePlatform() == "" {
		return "", fmt.Errorf("Google has no chrome-headless-shell for %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	dst, err := chromeDir()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return "", err
	}
	tmp, err := os.MkdirTemp(filepath.Dir(dst), "chrome-install-") // same disk as dst, so it can be renamed
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()

	version, url, err := chromeDownload(ctx, listURL)
	if err != nil {
		return "", err
	}
	fmt.Fprintf(log, "downloading chrome-headless-shell %s (over 100 MB) from %s\n", version, url)
	archive, unpacked := filepath.Join(tmp, "chrome.zip"), filepath.Join(tmp, "new")
	if err := download(ctx, url, archive); err != nil {
		return "", err
	}
	if err := unzip(archive, unpacked); err != nil {
		return "", fmt.Errorf("unpacking %s: %w", url, err)
	}
	if err := tryChrome(ctx, chromeBin(unpacked)); err != nil {
		return "", err
	}
	return chromeBin(dst), replaceDir(unpacked, dst, filepath.Join(tmp, "old"))
}

// chromeDownload finds this system's current version and its address.
func chromeDownload(ctx context.Context, listURL string) (version, url string, err error) {
	body, err := get(ctx, listURL)
	if err != nil {
		return "", "", err
	}
	defer body.Close()
	var list struct {
		Channels map[string]struct {
			Version   string
			Downloads map[string][]struct{ Platform, URL string }
		}
	}
	if err := json.NewDecoder(body).Decode(&list); err != nil {
		return "", "", fmt.Errorf("reading %s: %w", listURL, err)
	}
	stable := list.Channels["Stable"]
	for _, d := range stable.Downloads["chrome-headless-shell"] {
		if d.Platform == chromePlatform() {
			return stable.Version, d.URL, nil
		}
	}
	return "", "", fmt.Errorf("%s has no chrome-headless-shell for %s", listURL, chromePlatform())
}

func get(ctx context.Context, url string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		res.Body.Close()
		return nil, fmt.Errorf("downloading %s: %s", url, res.Status)
	}
	return res.Body, nil
}

func download(ctx context.Context, url, file string) error {
	body, err := get(ctx, url)
	if err != nil {
		return err
	}
	defer body.Close()
	if err := writeFrom(body, func() (*os.File, error) { return os.Create(file) }); err != nil {
		return fmt.Errorf("downloading %s: %w", url, err)
	}
	return nil
}

func writeFrom(r io.Reader, create func() (*os.File, error)) error {
	f, err := create()
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, r); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// unzip unpacks archive into the new folder dir. os.Root refuses names that
// lead outside it.
func unzip(archive, dir string) error {
	z, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer z.Close()
	if err := os.Mkdir(dir, 0o755); err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	for _, f := range z.File {
		if err := unzipFile(root, f); err != nil {
			return fmt.Errorf("%s: %w", f.Name, err)
		}
	}
	return nil
}

func unzipFile(root *os.Root, f *zip.File) error {
	if f.Mode().IsDir() {
		return root.MkdirAll(path.Clean(f.Name), 0o755)
	}
	if !f.Mode().IsRegular() {
		return fmt.Errorf("not a regular file")
	}
	if err := root.MkdirAll(path.Dir(f.Name), 0o755); err != nil {
		return err
	}
	r, err := f.Open()
	if err != nil {
		return err
	}
	defer r.Close()
	return writeFrom(r, func() (*os.File, error) {
		return root.OpenFile(f.Name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, f.Mode().Perm()|0o600)
	})
}

// tryChrome checks that the browser starts: slim Linux systems lack libraries
// it needs. Chrome on Windows does not print its version, so it is not tried.
func tryChrome(ctx context.Context, bin string) error {
	if runtime.GOOS == "windows" {
		_, err := os.Stat(bin)
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if out, err := exec.CommandContext(ctx, bin, "--version").CombinedOutput(); err != nil {
		return fmt.Errorf("the downloaded browser does not start here, so it was not installed: %w\n%s", err, out)
	}
	return nil
}

// replaceDir moves src to dst. What was at dst goes to old, and back if the
// move fails.
func replaceDir(src, dst, old string) error {
	if err := os.Rename(dst, old); err != nil && !os.IsNotExist(err) {
		return err
	}
	if err := os.Rename(src, dst); err != nil {
		_ = os.Rename(old, dst)
		return err
	}
	return nil
}
