package main

import (
	"embed"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
)

//go:embed starters/*.orna
var starters embed.FS

// starterKinds are the -type values of orna new, one file each in starters/.
var starterKinds = []string{"doc", "slides", "report"}

// newDoc writes a starter document of the given kind to path (.orna added if it
// has no extension). It never overwrites a file.
func newDoc(path, kind string) error {
	tmpl, err := starters.ReadFile("starters/" + kind + ".orna")
	if err != nil {
		return fmt.Errorf("unknown type %q (use %s)", kind, strings.Join(starterKinds, ", "))
	}
	if filepath.Ext(path) == "" {
		path += ".orna"
	}
	src := strings.NewReplacer(
		"__TITLE__", titleFromName(path),
		"__FILE__", filepath.Base(path),
		"__DATE__", time.Now().Format("2 January 2006"),
	).Replace(string(tmpl))
	return createFile(path, src)
}

// createFile writes a new file and says so; it never overwrites one.
func createFile(path, content string) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	if _, err = f.WriteString(content); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err == nil {
		fmt.Fprintln(os.Stderr, "wrote", path)
	}
	return err
}

// titleFromName turns "q3-sales_report.orna" into "Q3 sales report". Only
// letters and digits survive, so the title is safe in front matter.
func titleFromName(path string) string {
	name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	words := strings.FieldsFunc(name, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	if len(words) == 0 {
		return "Untitled"
	}
	t := []rune(strings.Join(words, " "))
	t[0] = unicode.ToUpper(t[0])
	return string(t)
}
