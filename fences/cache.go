package fences

import (
	"slices"
	"sync"
	"sync/atomic"

	"github.com/ornadoc/ornadoc/core"
	"github.com/ornadoc/ornadoc/data"
)

const (
	maxCached      = 256 << 20 // bytes of parsed files to keep, about
	maxCachedFiles = 64
	cellSize       = 16 // bytes a cell takes besides its text
)

// parsed holds the files read last. A workbook behind ten charts, or on every
// page of a site, is unzipped and parsed once. Files are known by their
// content, so an edited one is read again.
var parsed = &fileCache{files: map[core.FileHash]*parsedFile{}, limit: maxCached}

type fileCache struct {
	mu    sync.Mutex
	files map[core.FileHash]*parsedFile
	order []core.FileHash // the last used at the end
	limit int64
}

type parsedFile struct {
	mu     sync.Mutex // held while parsing: others that need the file wait for it
	book   *workbook
	tables map[tableID]data.Table
	size   atomic.Int64
}

type tableID struct {
	excel            bool
	sheet, delimiter string
}

// table returns the table in the content of a file. Callers must not change its rows.
func (c *fileCache) table(file core.File, id tableID) (data.Table, error) {
	key := file.Hash
	c.mu.Lock()
	f := c.files[key]
	if f == nil {
		f = &parsedFile{tables: map[tableID]data.Table{}}
		c.files[key] = f
	}
	c.order = append(slices.DeleteFunc(c.order, func(k core.FileHash) bool { return k == key }), key)
	c.mu.Unlock()

	t, err := f.table(file.Data, id)

	c.mu.Lock()
	defer c.mu.Unlock()
	total := int64(0)
	for _, f := range c.files {
		total += f.size.Load()
	}
	for len(c.order) > 1 && (total > c.limit || len(c.order) > maxCachedFiles) {
		total -= c.files[c.order[0]].size.Load()
		delete(c.files, c.order[0])
		c.order = c.order[1:]
	}
	return t, err
}

func (f *parsedFile) table(raw []byte, id tableID) (data.Table, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if t, ok := f.tables[id]; ok {
		return t, nil
	}
	rows, err := f.rows(raw, id)
	if err != nil {
		return data.Table{}, err
	}
	t, err := data.New(rows, id.excel, id.delimiter == ";")
	if err != nil {
		return t, err
	}
	f.tables[id] = t
	size := 0
	for _, r := range slices.Concat([][]string{t.Header}, t.Rows) {
		for _, c := range r {
			size += len(c) + cellSize
		}
	}
	f.size.Add(int64(size))
	return t, nil
}

func (f *parsedFile) rows(raw []byte, id tableID) ([][]string, error) {
	if !id.excel {
		return ParseCSV(string(raw), id.delimiter)
	}
	if f.book == nil {
		b, err := openXLSX(raw)
		if err != nil {
			return nil, err
		}
		f.book = b
		size := len(raw)
		for _, s := range b.texts {
			size += len(s) + cellSize
		}
		f.size.Add(int64(size))
	}
	return f.book.sheet(id.sheet)
}
