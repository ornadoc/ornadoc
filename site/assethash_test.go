package site

import (
	"fmt"
	"hash/crc32"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ornadoc/ornadoc/core"
)

// Images, fonts, styles and scripts of the site get a hash of their content in
// their address, unless build: asset-hash is off in the top folder's config.
func TestAssetHash(t *testing.T) {
	t.Setenv("ORNA_CONFIG", "")
	head := ""
	t.Cleanup(func() { head = "" }) // the hook stays for the other tests
	core.RegisterHeadHook("hashtest", func(string, string) (string, error) { return head, nil })
	head = `<link rel="stylesheet" href="/extra.css"><script src="/x.js"></script><script>var s='<img src="/logo.svg">'</script>`

	const config = "website:\n  favicon: /logo.svg\n  clean-urls: true\ntheme:\n  background-image: /img/bg.jpg\n"
	src := t.TempDir()
	files := map[string]string{"logo.svg": "<svg/>", "img/bg.jpg": "bg", "docs/a b.png": "ab", "fonts/f.woff2": "font", "extra.css": "p{}", "x.js": "1", "data.csv": "a,b", ".private/s.svg": "secret"}
	for name, content := range files {
		write(t, src, name, content)
	}
	write(t, src, "custom.css", `@font-face{font-family:F;src:url("../../fonts/f.woff2") format("woff2")}`+"\n"+
		`#a{mask:url("data:image/svg+xml,%3Csvg xmlns='http://x'%3E")}`+"\n")
	write(t, src, "docs/page.orna", "::: search\n\n![a](<a b.png>) ![b](/logo.svg#icon) ![c](/logo.svg?v=mine) ![d](https://a.test/x.png) ![e](gone.png) ![h](/.private/s.svg) [f](/data.csv)\n\n"+
		"::: section background-image:/img/bg.jpg\nx\n:::\n\n`src=\"/logo.svg\"` `url(/logo.svg)`\n")
	write(t, src, "docs/.ornarc", config) // the folder's own config does not decide about hashes

	v := func(name string) string { return fmt.Sprintf("?v=%08x", crc32.ChecksumIEEE([]byte(files[name]))) }
	build := func() string {
		t.Helper()
		out := filepath.Join(t.TempDir(), "out")
		if err := Build(src, out, io.Discard); err != nil {
			t.Fatal(err)
		}
		return read(t, filepath.Join(out, "docs", "page", "index.html"))
	}
	write(t, src, ".ornarc", config)
	page := build()
	for _, want := range []string{
		`src="../../docs/a%20b.png` + v("docs/a b.png") + `"`,
		`src="../../logo.svg` + v("logo.svg") + `#icon"`,
		`src="../../logo.svg?v=mine"`, `src="https://a.test/x.png"`, `src="../../docs/gone.png"`, `src="../../.private/s.svg"`, `href="../../data.csv"`,
		`background-image:url(&#34;../../img/bg.jpg` + v("img/bg.jpg") + `&#34;)`,
		`--page-image:url("../../img/bg.jpg` + v("img/bg.jpg") + `")`,
		`<link rel="icon" href="../../logo.svg` + v("logo.svg") + `">`,
		`url("../../fonts/f.woff2` + v("fonts/f.woff2") + `")`, `url("data:image/svg+xml,%3Csvg xmlns='http://x'%3E")`,
		`href="../../extra.css` + v("extra.css") + `"`, `<script src="../../x.js` + v("x.js") + `"></script>`,
		`var s='<img src="/logo.svg">'`, `url(/logo.svg)</code>`, `_orna/block-search.js?v=`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("missing %s", want)
		}
	}

	// Each kind can be picked on its own.
	kinds := map[string][]string{"images": {"logo.svg", "img/bg.jpg", "docs/a%20b.png"}, "fonts": {"fonts/f.woff2"}, "css": {"extra.css"}, "js": {"x.js", "_orna/block-search.js"}}
	for _, on := range []string{"images", "fonts", "css", "js", "images, fonts,js"} {
		write(t, src, ".ornarc", config+"build:\n  asset-hash: "+on+"\n")
		page := strings.ReplaceAll(build(), "?v=mine", "")
		for kind, names := range kinds {
			for _, name := range names {
				if got := strings.Contains(page, name+"?v="); got != strings.Contains(on, kind) {
					t.Errorf("asset-hash: %s: %s has a hash: %v", on, name, got)
				}
			}
		}
	}

	write(t, src, ".ornarc", config+"build:\n  asset-hash: false\n")
	if off := strings.ReplaceAll(build(), "?v=mine", ""); strings.Contains(off, "?v=") {
		t.Errorf("turned off, but the page has a hash: %.200s", off[strings.Index(off, "?v=")-60:])
	}
}
