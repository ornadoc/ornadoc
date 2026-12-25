package main

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/ornadoc/ornadoc"
)

// reloadEvery is how long an open page waits between checks for changes (-interval).
var reloadEvery = 250 * time.Millisecond

// reloadScript polls the file version and reloads, keeping the scroll position.
// The next check waits for the last one, so short intervals do not pile up requests.
const reloadScript = `<script>
(function(){
  var k="orna-scroll", v=null;
  var y=sessionStorage.getItem(k); if(y){window.scrollTo(0,+y);sessionStorage.removeItem(k);}
  (function check(){
    fetch("/__orna/version").then(function(r){return r.text()}).then(function(t){
      if(v!==null&&t!==v){sessionStorage.setItem(k,window.scrollY);location.reload();}
      v=t;
    }).catch(function(){}).then(function(){setTimeout(check,ORNA_INTERVAL)});
  })();
})();
</script>`

// previewHandler serves the rendered document at "/", its version for live
// reload, and other files from the document's folder (relative images), else
// from root ("/" paths), if given.
func previewHandler(path, root string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/__orna/version", func(w http.ResponseWriter, _ *http.Request) {
		v := pageVersion(filepath.Dir(path)) // includes, images, data files and the config reload too
		if root != "" {
			v += "-" + dirVersion(root)
		}
		fmt.Fprint(w, v)
	})
	// shortcut: the page is at "/", so a name in both folders is the document's; serve the page at its path in root if users hit it.
	files := folderFiles(filepath.Dir(path), root)
	scripts := &scriptStore{}
	mux.Handle("/_orna/", scripts)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			if strings.Contains(r.URL.Path, "/.") { // no dotfiles (.env, .git)
				http.NotFound(w, r)
				return
			}
			files.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Write(withIcon(previewPage(path, root, scripts), filepath.Dir(path), path))
	})
	return mux
}

// localOnly rejects requests whose Host is not loopback, blocking DNS-rebinding
// pages from reading the previewed folder through the browser, and requests
// that other sites make from the reader's browser.
func localOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isLoopback(r.Host) {
			http.Error(w, "forbidden host", http.StatusForbidden)
			return
		}
		// Other sites could still load our scripts with <script src> and read
		// the search index; browsers mark those requests and pages cannot lie.
		if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" && site != "none" {
			http.Error(w, "forbidden: request from another site", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func isLoopback(hostport string) bool {
	host, _, err := net.SplitHostPort(hostport)
	if err != nil {
		host = hostport
	}
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// previewPage renders the document, or an error page, with the reload script.
// Block scripts go to the store, so reloads do not re-parse them.
func previewPage(path, root string, scripts *scriptStore) []byte {
	src, err := os.ReadFile(path)
	if err != nil {
		return withReload(errorPage(path, err))
	}
	res, err := ornadoc.RenderWith(src, ornadoc.Options{Dir: filepath.Dir(path), Root: root, Page: filepath.Base(path), ExternalScripts: true})
	if err != nil {
		return withReload(errorPage(path, err))
	}
	scripts.add(res.Scripts)
	return withReload(res.HTML)
}

func preview(path, root, addr string) error {
	if reloadEvery < time.Millisecond {
		return fmt.Errorf("-interval %s: use at least 1ms, e.g. 50ms", reloadEvery)
	}
	if _, err := os.Stat(path); err != nil {
		return err
	}
	ln, err := listen(addr)
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "previewing %s at http://%s (Ctrl+C to stop)\n", path, ln.Addr())
	h := previewHandler(path, root)
	if isDir(path) {
		h = sitePreviewHandler(path)
	}
	if isLoopback(ln.Addr().String()) {
		h = localOnly(h)
	} else {
		fmt.Fprintf(os.Stderr, "warning: %s is reachable from other machines, which can read every non-hidden file in the folder\n", ln.Addr())
	}
	srv := &http.Server{Handler: h, ReadHeaderTimeout: 10 * time.Second}
	return srv.Serve(ln)
}

// defaultPorts is where previews look for a free port, unless ORNA_PREVIEW_PORTS says otherwise.
const defaultPorts = "4321-4340"

// previewAddr is the default -addr: loopback and the port range from ORNA_PREVIEW_PORTS.
func previewAddr() string {
	ports := os.Getenv("ORNA_PREVIEW_PORTS")
	if ports == "" {
		ports = defaultPorts
	}
	return "127.0.0.1:" + ports
}

// listen listens on host:port, or on the first free port of host:from-to,
// so several previews can run at once.
func listen(addr string) (net.Listener, error) {
	host, ports, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	first, last, isRange := strings.Cut(ports, "-")
	if !isRange {
		return net.Listen("tcp", addr)
	}
	from, err1 := strconv.Atoi(first)
	to, err2 := strconv.Atoi(last)
	if err1 != nil || err2 != nil || from < 1 || to > 65535 || from > to {
		return nil, fmt.Errorf("bad port range %q (want e.g. %s)", ports, defaultPorts)
	}
	for p := from; p <= to; p++ {
		var ln net.Listener
		if ln, err = net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(p))); err == nil {
			return ln, nil
		}
	}
	return nil, fmt.Errorf("no free port in %s: %w", ports, err)
}
