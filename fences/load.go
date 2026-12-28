package fences

import (
	"cmp"
	"errors"
	"path"
	"strings"

	"github.com/ornadoc/ornadoc/core"
	"github.com/ornadoc/ornadoc/data"
)

// Source reads the files of a document and its settings: a *core.Context, or
// the PowerPoint export.
type Source interface {
	File(name string) (core.File, error)
	Meta(key string) string
}

// Load reads the table that src: names in attrs: a CSV or .xlsx file, or a
// name from data: in the front matter. sheet: and delimiter: go with it.
func Load(s Source, attrs map[string]string) (data.Table, error) { return load(s, attrs, false) }

// load reads a file as a workbook whatever its name is, if excel is set.
func load(s Source, attrs map[string]string, excel bool) (data.Table, error) {
	src, sheet, delimiter := attrs["src"], attrs["sheet"], attrs["delimiter"]
	key := "data." + strings.ToLower(src)
	if file := cmp.Or(s.Meta(key), s.Meta(key+".src")); file != "" {
		src, excel = file, false
		sheet, delimiter = cmp.Or(sheet, s.Meta(key+".sheet")), cmp.Or(delimiter, s.Meta(key+".delimiter"))
	}
	excel = excel || strings.EqualFold(path.Ext(src), ".xlsx")
	if sheet != "" && !excel {
		return data.Table{}, errors.New("sheet: works only with .xlsx files")
	}
	file, err := s.File(src)
	if err != nil {
		return data.Table{}, err
	}
	return parsed.table(file, tableID{excel, sheet, delimiter})
}
