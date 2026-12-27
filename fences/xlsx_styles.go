package fences

import (
	"archive/zip"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// cellKind is what the number format of an Excel cell says its number is.
type cellKind int

const (
	plainCell cellKind = iota
	dateCell
	dateTimeCell
	timeCell
	percentCell
)

// xlsxStyles tells dates and percents from other numbers: a workbook stores
// all of them as plain numbers.
// shortcut: other number formats (currency, thousands) are ignored, read them here if users need tables to show them.
type xlsxStyles struct {
	kinds []cellKind // by the style number of a cell
	old   bool       // days count from 1904, as in old Mac workbooks
}

func readStyles(zr *zip.Reader, date1904 string) (xlsxStyles, error) {
	st := xlsxStyles{old: date1904 == "1" || date1904 == "true"}
	if !hasPart(zr, "xl/styles.xml") {
		return st, nil
	}
	var doc struct {
		Formats []struct {
			ID   int    `xml:"numFmtId,attr"`
			Code string `xml:"formatCode,attr"`
		} `xml:"numFmts>numFmt"`
		Cells []struct {
			Format int `xml:"numFmtId,attr"`
		} `xml:"cellXfs>xf"`
	}
	if err := readXMLPart(zr, "xl/styles.xml", &doc); err != nil {
		return st, err
	}
	custom := make(map[int]cellKind, len(doc.Formats))
	for _, f := range doc.Formats {
		custom[f.ID] = codeKind(f.Code)
	}
	for _, c := range doc.Cells {
		kind, ok := custom[c.Format]
		if !ok {
			kind = builtinKind(c.Format)
		}
		st.kinds = append(st.kinds, kind)
	}
	return st, nil
}

// builtinKind knows the formats Excel numbers itself and does not write down.
func builtinKind(id int) cellKind {
	switch {
	case id == 9 || id == 10:
		return percentCell
	case id == 22:
		return dateTimeCell
	case id >= 18 && id <= 21, id == 45, id == 47, id >= 32 && id <= 35, id == 55, id == 56:
		return timeCell
	case id >= 14 && id <= 17, id >= 27 && id <= 36, id >= 50 && id <= 58:
		return dateCell
	}
	return plainCell
}

// formatNoise is what is not a placeholder: "text", \x, _x, *x, [Red] and [$-409].
var formatNoise = regexp.MustCompile(`"[^"]*"|[\\_*].|\[[^\]]*\]`)

// elapsedRe finds a duration such as [h]:mm, which is not a time of day.
var elapsedRe = regexp.MustCompile(`\[(h+|m+|s+)\]`)

// codeKind reads a format code such as dd/mm/yyyy, by its part for positive numbers.
func codeKind(code string) cellKind {
	code = strings.ToLower(code)
	if elapsedRe.MatchString(code) {
		return plainCell
	}
	code, _, _ = strings.Cut(formatNoise.ReplaceAllString(code, ""), ";")
	date, clock := strings.ContainsAny(code, "yd"), strings.ContainsAny(code, "hs")
	switch {
	case strings.Contains(code, "general"):
		return plainCell
	case date && clock:
		return dateTimeCell
	case clock:
		return timeCell
	case date || strings.Contains(code, "m"):
		return dateCell
	case strings.Contains(code, "%"):
		return percentCell
	}
	return plainCell
}

func (st xlsxStyles) kind(style int) cellKind {
	if style < 0 || style >= len(st.kinds) {
		return plainCell
	}
	return st.kinds[style]
}

// maxExcelDay is 9999-12-31, the last date Excel has.
const maxExcelDay = 2958465

// show returns the number v as the date, time or percent it stands for.
// Dates are ISO, so they sort and nobody mistakes the day for the month.
func (st xlsxStyles) show(kind cellKind, v string) string {
	n, err := strconv.ParseFloat(v, 64)
	if err != nil || kind == plainCell {
		return v
	}
	if kind == percentCell { // rounded to 12 digits: 0.07*100 is 7.000000000000001
		p, _ := strconv.ParseFloat(strconv.FormatFloat(n*100, 'g', 12, 64), 64)
		return strconv.FormatFloat(p, 'f', -1, 64) + "%"
	}
	if !(n >= 0 && n < maxExcelDay+1) {
		return v
	}
	epoch := time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)
	if st.old {
		epoch = time.Date(1904, 1, 1, 0, 0, 0, 0, time.UTC)
	} else if n < 60 { // Excel has a February 29 in 1900, which did not exist
		epoch = epoch.AddDate(0, 0, 1)
	}
	if kind == dateCell {
		return epoch.AddDate(0, 0, int(n)).Format(time.DateOnly)
	}
	day := math.Floor(n) // added as days: a Duration holds only 292 years
	t := epoch.AddDate(0, 0, int(day)).Add(time.Duration(math.Round((n-day)*24*60*60)) * time.Second)
	layout := "15:04"
	if t.Second() != 0 {
		layout = time.TimeOnly
	}
	if kind == dateTimeCell {
		layout = time.DateOnly + " " + layout
	}
	return t.Format(layout)
}
