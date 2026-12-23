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
)

const (
	maxXMLPart = 64 << 20 // bytes per unzipped part, guards against zip bombs
	maxColumns = 16384    // Excel's own limit
)

type xlsxWorkbook struct {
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
	s := t.T
	for _, r := range t.Runs {
		s += r.T
	}
	return s
}

type xlsxSheet struct {
	Rows []struct {
		R     int `xml:"r,attr"`
		Cells []struct {
			Ref    string   `xml:"r,attr"`
			Type   string   `xml:"t,attr"`
			Value  string   `xml:"v"`
			Inline xlsxText `xml:"is"`
		} `xml:"c"`
	} `xml:"sheetData>row"`
}

// readXLSX returns the cell text of one sheet (by name, or the first sheet).
// shortcut: dates show as Excel serial numbers and number formats are ignored, parse styles.xml if users need formatted values.
func readXLSX(data []byte, sheetName string) ([][]string, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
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
	target, names := "", []string{}
	for _, s := range wb.Sheets {
		names = append(names, s.Name)
		if target == "" && (sheetName == "" || s.Name == sheetName) {
			for _, r := range rels.Rels {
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
	var shared struct {
		Items []xlsxText `xml:"si"`
	}
	if hasPart(zr, "xl/sharedStrings.xml") {
		if err := readXMLPart(zr, "xl/sharedStrings.xml", &shared); err != nil {
			return nil, err
		}
	}
	var sheet xlsxSheet
	if err := readXMLPart(zr, target, &sheet); err != nil {
		return nil, err
	}
	var grid [][]string
	cells, width := 0, 0
	for i, row := range sheet.Rows {
		r := row.R - 1
		if r < 0 {
			r = i
		}
		for j, c := range row.Cells {
			if cells++; cells > maxTableCells {
				return nil, fmt.Errorf("sheet has more than %d cells", maxTableCells)
			}
			col := colIndex(c.Ref, j)
			if r >= maxTableCells || col >= maxColumns {
				return nil, fmt.Errorf("cell %q is out of range", c.Ref)
			}
			width = max(width, col+1)
			if max(len(grid), r+1)*width > maxTableCells { // empty cells between far-apart ones count too
				return nil, fmt.Errorf("sheet too large: cell %s makes it more than %d cells", c.Ref, maxTableCells)
			}
			for len(grid) <= r {
				grid = append(grid, nil)
			}
			for len(grid[r]) <= col {
				grid[r] = append(grid[r], "")
			}
			grid[r][col] = cellValue(c.Type, c.Value, c.Inline, shared.Items)
		}
	}
	return grid, nil
}

func cellValue(typ, v string, inline xlsxText, shared []xlsxText) string {
	switch typ {
	case "s":
		if i, err := strconv.Atoi(v); err == nil && i >= 0 && i < len(shared) {
			return shared[i].String()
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
		data, err := io.ReadAll(io.LimitReader(rc, maxXMLPart+1))
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		if len(data) > maxXMLPart {
			return fmt.Errorf("%s is too large", name)
		}
		if err := xml.Unmarshal(data, v); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		return nil
	}
	return fmt.Errorf("not an .xlsx file: missing %s", name)
}
