package fences

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"path"
	"strconv"
	"strings"

	"github.com/ornadoc/ornadoc/data"
)

const (
	maxXMLPart = 64 << 20 // bytes per unzipped part, guards against zip bombs
	maxColumns = 16384    // Excel's own limit
	maxText    = 64 << 20 // bytes in all cells: many can point to one shared text
)

type xlsxWorkbook struct {
	Props struct {
		Date1904 string `xml:"date1904,attr"`
	} `xml:"workbookPr"`
	Sheets []struct {
		Name string `xml:"name,attr"`
		RID  string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships id,attr"`
	} `xml:"sheets>sheet"`
}

type xlsxRels struct {
	Rels []struct {
		ID     string `xml:"Id,attr"`
		Target string `xml:"Target,attr"`
	} `xml:"Relationship"`
}

type xlsxText struct {
	T    string `xml:"t"`
	Runs []struct {
		T string `xml:"t"`
	} `xml:"r"`
}

func (t xlsxText) String() string {
	var s strings.Builder
	s.WriteString(t.T)
	for _, r := range t.Runs {
		s.WriteString(r.T)
	}
	return s.String()
}

type xlsxSheet struct {
	Rows []struct {
		R     int `xml:"r,attr"`
		Cells []struct {
			Ref    string   `xml:"r,attr"`
			Type   string   `xml:"t,attr"`
			Style  int      `xml:"s,attr"`
			Value  string   `xml:"v"`
			Inline xlsxText `xml:"is"`
		} `xml:"c"`
	} `xml:"sheetData>row"`
}

// workbook is an opened .xlsx: what its sheets share is read once.
type workbook struct {
	zr     *zip.Reader
	wb     xlsxWorkbook
	rels   xlsxRels
	texts  []string
	styles xlsxStyles
}

// readXLSX returns the cell text of one sheet (by name, or the first sheet).
// Dates and percents show as such (xlsx_styles.go), other numbers as stored.
func readXLSX(raw []byte, sheetName string) ([][]string, error) {
	b, err := openXLSX(raw)
	if err != nil {
		return nil, err
	}
	return b.sheet(sheetName)
}

func openXLSX(raw []byte) (*workbook, error) {
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return nil, fmt.Errorf("not an .xlsx file: %w", err)
	}
	var wb xlsxWorkbook
	if err := readXMLPart(zr, "xl/workbook.xml", &wb); err != nil {
		return nil, err
	}
	var rels xlsxRels
	if err := readXMLPart(zr, "xl/_rels/workbook.xml.rels", &rels); err != nil {
		return nil, err
	}
	var shared struct {
		Items []xlsxText `xml:"si"`
	}
	if hasPart(zr, "xl/sharedStrings.xml") {
		if err := readXMLPart(zr, "xl/sharedStrings.xml", &shared); err != nil {
			return nil, err
		}
	}
	texts := make([]string, len(shared.Items)) // joined once, not for every cell
	for i, t := range shared.Items {
		texts[i] = t.String()
	}
	styles, err := readStyles(zr, wb.Props.Date1904)
	if err != nil {
		return nil, err
	}
	return &workbook{zr: zr, wb: wb, rels: rels, texts: texts, styles: styles}, nil
}

func (b *workbook) sheet(sheetName string) ([][]string, error) {
	target, names := "", []string{}
	for _, s := range b.wb.Sheets {
		names = append(names, s.Name)
		if target == "" && (sheetName == "" || s.Name == sheetName) {
			for _, r := range b.rels.Rels {
				if r.ID == s.RID {
					target = r.Target
				}
			}
		}
	}
	if target == "" {
		return nil, fmt.Errorf("sheet %q not found (sheets: %s)", sheetName, strings.Join(names, ", "))
	}
	if after, ok := strings.CutPrefix(target, "/"); ok {
		target = after
	} else {
		target = path.Join("xl", target)
	}
	var sheet xlsxSheet
	if err := readXMLPart(b.zr, target, &sheet); err != nil {
		return nil, err
	}
	var grid [][]string
	cells, width, size := 0, 0, 0
	for i, row := range sheet.Rows {
		r := row.R - 1
		if r < 0 {
			r = i
		}
		for j, c := range row.Cells {
			if cells++; cells > data.MaxCells {
				return nil, fmt.Errorf("sheet has more than %d cells", data.MaxCells)
			}
			col := colIndex(c.Ref, j)
			if r >= data.MaxCells || col >= maxColumns {
				return nil, fmt.Errorf("cell %q is out of range", c.Ref)
			}
			width = max(width, col+1)
			if max(len(grid), r+1)*width > data.MaxCells { // empty cells between far-apart ones count too
				return nil, fmt.Errorf("sheet too large: cell %s makes it more than %d cells", c.Ref, data.MaxCells)
			}
			for len(grid) <= r {
				grid = append(grid, nil)
			}
			for len(grid[r]) <= col {
				grid[r] = append(grid[r], "")
			}
			v := cellValue(c.Type, c.Value, c.Inline, b.texts)
			if c.Type == "" || c.Type == "n" {
				v = b.styles.show(b.styles.kind(c.Style), v)
			}
			if size += len(v); size > maxText {
				return nil, fmt.Errorf("sheet has too much text (limit %d MB)", maxText>>20)
			}
			grid[r][col] = v
		}
	}
	return grid, nil
}

func cellValue(typ, v string, inline xlsxText, shared []string) string {
	switch typ {
	case "s":
		if i, err := strconv.Atoi(v); err == nil && i >= 0 && i < len(shared) {
			return shared[i]
		}
		return ""
	case "inlineStr":
		return inline.String()
	case "b":
		if v == "1" {
			return "TRUE"
		}
		return "FALSE"
	case "str", "e":
		return v
	}
	if f, err := strconv.ParseFloat(v, 64); err == nil {
		return strconv.FormatFloat(f, 'f', -1, 64)
	}
	return v
}

// colIndex turns "C7" into 2; falls back to the cell's position in the row.
func colIndex(ref string, fallback int) int {
	n := 0
	for _, ch := range ref {
		if ch < 'A' || ch > 'Z' || n > maxColumns { // already out of range: more letters would overflow
			break
		}
		n = n*26 + int(ch-'A'+1)
	}
	if n == 0 {
		return fallback
	}
	return n - 1
}

func hasPart(zr *zip.Reader, name string) bool {
	for _, f := range zr.File {
		if f.Name == name {
			return true
		}
	}
	return false
}

func readXMLPart(zr *zip.Reader, name string, v any) error {
	for _, f := range zr.File {
		if f.Name != name {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		defer rc.Close()
		part, err := io.ReadAll(io.LimitReader(rc, maxXMLPart+1))
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		if len(part) > maxXMLPart {
			return fmt.Errorf("%s is too large", name)
		}
		if err := xml.Unmarshal(part, v); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		return nil
	}
	return fmt.Errorf("not an .xlsx file: missing %s", name)
}
