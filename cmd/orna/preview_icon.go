package main

import (
	"bytes"
	"fmt"
	"html"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var iconLink = regexp.MustCompile(`(?i)<link[^>]+rel=["']?(shortcut )?icon\b`)

// withIcon gives a previewed page without a favicon one that shows the source
// file's extension (.md, .orna). A favicon.ico in dir, the folder served at
// "/", counts as a favicon: browsers load it without a <link>.
func withIcon(page []byte, dir, name string) []byte {
	ext := strings.ToLower(filepath.Ext(name))
	end := bytes.Index(page, []byte("</head>"))
	if ext == "" || end < 0 || iconLink.Match(page[:end]) {
		return page
	}
	if _, err := os.Stat(filepath.Join(dir, "favicon.ico")); err == nil {
		return page
	}
	link := `<link rel="icon" href="data:image/svg+xml,` + url.PathEscape(extIcon(ext)) + `">` + "\n"
	return bytes.Join([][]byte{page[:end], []byte(link), page[end:]}, nil)
}

// extIcon draws ext on a rounded square; textLength keeps it inside in any font.
func extIcon(ext string) string {
	size, width := 17, 26
	if len(ext) > 3 {
		size, width = 13, 30
	}
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32"><rect width="32" height="32" rx="6" fill="#2563eb"/>`+
		`<text x="16" y="21" text-anchor="middle" textLength="%d" lengthAdjust="spacingAndGlyphs" font-family="sans-serif" font-weight="700" font-size="%d" fill="#fff">%s</text></svg>`,
		width, size, html.EscapeString(ext))
}
