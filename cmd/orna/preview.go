package main

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ornadoc/ornadoc"
)

// reloadScript polls the file version and reloads, keeping the scroll position.
const reloadScript = `<script>
(function(){
  var k="orna-scroll", v=null;
  var y=sessionStorage.getItem(k); if(y){window.scrollTo(0,+y);sessionStorage.removeItem(k);}
  setInterval(function(){
    fetch("/__orna/version").then(function(r){return r.text()}).then(function(t){
      if(v!==null&&t!==v){sessionStorage.setItem(k,window.scrollY);location.reload();}
      v=t;
    }).catch(function(){});
  },250);
})();
</script>`

// previewHandler serves the rendered document at "/", its version for live
// reload, and other files from the document's folder (relative images).
func previewHandler(path, root string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/__orna/version", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, pageVersion(filepath.Dir(path))) // includes, images, data files and the config reload too
	})
	files := folderFiles(filepath.Dir(path))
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
		w.Write(previewPage(path, root, scripts))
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
	if _, err := os.Stat(path); err != nil {
		return err
	}
	ln, err := net.Listen("tcp", addr)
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
