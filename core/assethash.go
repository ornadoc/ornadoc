package core

import (
	"cmp"
	"fmt"
	"hash/crc32"
	"html"
	"io"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Images, fonts, stylesheets and scripts get ?v=HASH at the end of their URL,
// so browsers load a file again when its content changed, and only then.
// build: asset-hash in the site's config picks which: true, false or a list.

// assetKinds are the names asset-hash takes, by file extension.
var assetKinds = map[string]string{
	".png": "images", ".jpg": "images", ".jpeg": "images", ".gif": "images", ".svg": "images", ".webp": "images", ".avif": "images", ".bmp": "images", ".ico": "images",
	".woff2": "fonts", ".woff": "fonts", ".ttf": "fonts", ".otf": "fonts", ".eot": "fonts",
	".css": "css", ".js": "js", ".mjs": "js",
}

// parseAssetHash reads "true" (the default), "false" or "images, fonts" as the kinds that get a hash.
func parseAssetHash(v string) (map[string]bool, error) {
	all := map[string]bool{"images": true, "fonts": true, "css": true, "js": true}
	switch v {
	case "", "true":
		return all, nil
	case "false":
		return nil, nil
	}
	kinds := map[string]bool{}
	for k := range strings.SplitSeq(v, ",") {
		if k = strings.TrimSpace(k); !all[k] {
			return nil, fmt.Errorf("front matter build asset-hash: must be true, false or a list of images, fonts, css and js, got %q", v)
		}
		kinds[k] = true
	}
	return kinds, nil
}

// assetHashFor reads the setting from the top folder's config, like the other
// build: settings: a subfolder's own .ornarc does not change it.
func assetHashFor(o Options) (map[string]bool, error) {
	if !o.Site && !o.ExternalScripts {
		return nil, nil
	}
	file := ConfigPath("", cmp.Or(o.Root, o.Dir))
	if file == "" {
		return parseAssetHash("")
	}
	meta, err := LoadConfig(file)
	if err != nil {
		return nil, err
	}
	return parseAssetHash(meta["build.asset-hash"])
}

// hashQuery is the ?v=... of a script with this content, "" if scripts get no hash.
func hashQuery(o Options, content string) string {
	if !o.assetHash["js"] {
		return ""
	}
	return fmt.Sprintf("?v=%08x", crc32.ChecksumIEEE([]byte(content)))
}

// hashURL adds the hash to u, an address as the published page has it. Web
// addresses, files that are not in the site and addresses with a ?query stay.
func hashURL(u string, o Options, deps *Deps) string {
	p, anchor, hasAnchor := strings.Cut(u, "#")
	if !o.assetHash[assetKinds[strings.ToLower(path.Ext(p))]] || strings.Contains(p, "?") || !linkValueRe.MatchString(p+`"`) {
		return u
	}
	file, err := url.PathUnescape(p)
	if err != nil {
		return u
	}
	if !strings.HasPrefix(file, "/") {
		page, ok := o.Pages[o.Page]
		if !ok {
			page = o.Page
		}
		file = path.Join(path.Dir(page+"x"), file) // from the page's own address: "docs/intro/" is a folder
	}
	file = filepath.FromSlash(strings.TrimPrefix(path.Clean(file), "/"))
	if hidden(file) { // not published, and its hash would tell about its content
		return u
	}
	version := assetVersion(o.Root, file)
	deps.asset(file, version)
	if version == "" {
		return u
	}
	p += "?v=" + version
	if hasAnchor {
		p += "#" + anchor
	}
	return p
}

// hashLinks is hashURL for every href="..." and src="...".
func hashLinks(out string, o Options, deps *Deps) string {
	if !o.Site || len(o.assetHash) == 0 {
		return out
	}
	return eachLink(out, func(_, v string) string {
		u := html.UnescapeString(v)
		if h := hashURL(u, o, deps); h != u {
			return html.EscapeString(h)
		}
		return v
	})
}

// cssURLRe matches url(a.png), url("a.png") and url('a.png').
var cssURLRe = regexp.MustCompile(`(url\(\s*["']?)([^"'()\s]+)(["']?\s*\))`)

// hashCSS is hashURL for every url(...) of a stylesheet inside the page.
func hashCSS(css string, o Options, deps *Deps) string {
	if !o.Site || len(o.assetHash) == 0 {
		return css
	}
	return replaceSubmatches(cssURLRe, css, func(m []string) string { return m[1] + hashURL(m[2], o, deps) + m[3] })
}

// assetHashes keeps the hash of each file: a logo is on every page.
var assetHashes sync.Map // assetKey -> string

// assetKey tells versions of a file apart without reading it.
type assetKey struct {
	root, file string
	size       int64
	changed    time.Time
}

// assetVersion is the hash of a file in root, "" if it cannot be read or is outside root.
func assetVersion(root, file string) string {
	f, err := os.OpenInRoot(root, file)
	if err != nil {
		return ""
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		return ""
	}
	key := assetKey{root, file, st.Size(), st.ModTime()}
	if v, ok := assetHashes.Load(key); ok {
		return v.(string)
	}
	h := crc32.NewIEEE()
	if _, err := io.Copy(h, f); err != nil {
		return ""
	}
	v := fmt.Sprintf("%08x", h.Sum32())
	assetHashes.Store(key, v)
	return v
}
