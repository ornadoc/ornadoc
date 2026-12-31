// Package ooxml has what the PowerPoint and Word exports share: the zip file
// of XML parts that both formats are, and the pictures they can hold.
package ooxml

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"path"
	"strings"

	"github.com/ornadoc/ornadoc/core"
)

// RelNS is the namespace of relationships between parts.
const RelNS = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"

// Writer adds parts to a file; the first error sticks.
type Writer struct {
	buf bytes.Buffer
	z   *zip.Writer
	err error
}

// NewWriter starts an empty file.
func NewWriter() *Writer {
	w := &Writer{}
	w.z = zip.NewWriter(&w.buf)
	return w
}

// Add writes a part.
func (w *Writer) Add(name string, data []byte) {
	if w.err != nil {
		return
	}
	f, err := w.z.Create(name)
	if err == nil {
		_, err = f.Write(data)
	}
	w.err = err
}

// XML writes a part that is an XML document, given without its declaration.
func (w *Writer) XML(name, s string) {
	w.Add(name, []byte(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`+"\n"+s))
}

// Bytes finishes the file.
func (w *Writer) Bytes() ([]byte, error) {
	if w.err != nil {
		return nil, w.err
	}
	if err := w.z.Close(); err != nil {
		return nil, err
	}
	return w.buf.Bytes(), nil
}

// Rels is the relationships part with the <Relationship> elements s.
func Rels(s string) string {
	return `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` + s + `</Relationships>`
}

// PictureTypes is what [Content_Types].xml needs for the picture formats used.
func PictureTypes(exts map[string]bool) string {
	var b strings.Builder
	for _, e := range []string{"png", "jpeg", "gif"} {
		if exts[e] {
			b.WriteString(`<Default Extension="` + e + `" ContentType="image/` + e + `"/>`)
		}
	}
	return b.String()
}

// Esc escapes text for XML; characters XML cannot hold become U+FFFD.
func Esc(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

// PictureFile reads a png, jpeg or gif of the document. ext is "" if it is
// another kind of file or cannot be read.
func PictureFile(files *core.Files, name string) (data []byte, ext string) {
	ext = strings.ToLower(strings.TrimPrefix(path.Ext(name), "."))
	if ext == "jpg" {
		ext = "jpeg"
	}
	if ext != "png" && ext != "jpeg" && ext != "gif" {
		return nil, ""
	}
	f, err := files.File(name)
	if err != nil {
		return nil, ""
	}
	return f.Data, ext
}
