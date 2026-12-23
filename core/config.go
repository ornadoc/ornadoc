package core

import (
	_ "embed"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
)

// ConfigName is the shared front matter file: colors, variables, headers and
// page settings that many documents use, so each file does not repeat them.
// Hidden, so websites never publish it and previews never serve it.
const ConfigName = ".ornarc"

// DefaultConfig is a commented .ornarc with every setting and its default
// value: what `orna config` prints and the website shows.
//
//go:embed default.ornarc
var DefaultConfig string

// ConfigPath returns the config file for a document in dir: explicit (from
// Options.Config), else $ORNA_CONFIG, else the nearest .ornarc in dir or a
// folder above it. "" means none. Documents without a folder (stdin) only
// use an explicit file.
func ConfigPath(explicit, dir string) string {
	if explicit != "" {
		return explicit
	}
	if env := os.Getenv("ORNA_CONFIG"); env != "" {
		return env
	}
	if dir == "" {
		return ""
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return ""
	}
	for d := abs; ; d = filepath.Dir(d) {
		p := filepath.Join(d, ConfigName)
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
		if filepath.Dir(d) == d {
			return ""
		}
	}
}

// LoadConfig reads a config file: the same `key: value` lines as front
// matter (with or without the --- lines). Values are checked like front
// matter, and errors name the file.
func LoadConfig(path string) (map[string]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("config: %w", err)
	}
	src := strings.TrimPrefix(strings.ReplaceAll(string(data), "\r\n", "\n"), bom)
	if !strings.HasPrefix(src, "---\n") {
		src = "---\n" + src + "\n---\n"
	}
	meta, _, _ := SplitFrontMatter(src)
	flat, err := normalize(meta)
	if err == nil {
		_, err = newPage(flat, "")
	}
	if err != nil {
		return nil, fmt.Errorf("config %s: %w", path, err)
	}
	return meta, nil // grouped: merged with the document's front matter, then normalized
}

// withConfig returns the config's values overridden by the document's own.
func withConfig(meta map[string]string, o Options) (map[string]string, error) {
	path := ConfigPath(o.Config, o.Dir)
	if path == "" {
		return meta, nil
	}
	merged, err := LoadConfig(path)
	if err != nil {
		return nil, err
	}
	maps.Copy(merged, meta)
	return merged, nil
}

// CustomCSSName is an optional stylesheet added after Ornadoc's own styles, so
// it can change any of them; every block has an id to target one item.
const CustomCSSName = "custom.css"

const maxCustomCSS = 1 << 20

// CustomCSSPath returns the custom.css for a document: in its folder, else in
// root (a website's top folder), else next to the .ornarc in use. "" means none.
func CustomCSSPath(dir, root, config string) string {
	dirs := []string{dir, root}
	if config != "" {
		dirs = append(dirs, filepath.Dir(config))
	}
	for _, d := range dirs {
		if d == "" {
			continue
		}
		p := filepath.Join(d, CustomCSSName)
		if st, err := os.Lstat(p); err == nil && st.Mode().IsRegular() { // not a symlink: it could point at any file
			return p
		}
	}
	return ""
}

// loadCustomCSS reads the document's custom.css, ready to go inside <style>.
func loadCustomCSS(o Options) (string, error) {
	path := CustomCSSPath(o.Dir, o.Root, ConfigPath(o.Config, o.Dir))
	if path == "" {
		return "", nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("custom css: %w", err)
	}
	if len(data) > maxCustomCSS {
		return "", fmt.Errorf("custom css %s: larger than 1 MB", path)
	}
	// "</" could close the <style> element; "<\/" means the same in CSS.
	return strings.ReplaceAll(string(data), "</", `<\/`), nil
}
