package fences

import "testing"

func TestExcelStyles(t *testing.T) {
	for code, want := range map[string]cellKind{
		"General": plainCell, "#,##0.00": plainCell, `[Red]#,##0;[Blue]-0`: plainCell, `0 "days"`: plainCell, `0\d`: plainCell,
		`_($* #,##0_)`: plainCell, "[h]:mm": plainCell, "0.0%": percentCell, "yyyy-mm-dd": dateCell, "[$-409]mmm": dateCell,
		"DD.MM.YYYY hh:mm": dateTimeCell, "h:mm AM/PM": timeCell, "0;yyyy": plainCell,
	} {
		if got := codeKind(code); got != want {
			t.Errorf("%q: got %d, want %d", code, got, want)
		}
	}
	for _, tc := range []struct {
		kind cellKind
		v    string
		old  bool // counts from 1904
		want string
	}{
		{dateCell, "46378", false, "2026-12-22"}, {dateCell, "46378.9", false, "2026-12-22"}, {dateCell, "1", false, "1900-01-01"},
		{dateCell, "61", false, "1900-03-01"}, {dateCell, "0", true, "1904-01-01"}, {dateCell, "-1", false, "-1"}, {dateCell, "1e300", false, "1e300"},
		{dateTimeCell, "2958465", false, "9999-12-31 00:00"}, {dateTimeCell, "2958465.75", false, "9999-12-31 18:00"},
		{dateTimeCell, "46378.75", false, "2026-12-22 18:00"}, {timeCell, "0.5", false, "12:00"}, {timeCell, "0.500011574", false, "12:00:01"},
		{percentCell, "0.07", false, "7%"}, {percentCell, "0.4567", false, "45.67%"}, {plainCell, "0.07", false, "0.07"}, {dateCell, "", false, ""},
	} {
		if got := (xlsxStyles{old: tc.old}).show(tc.kind, tc.v); got != tc.want {
			t.Errorf("kind %d of %q: got %q, want %q", tc.kind, tc.v, got, tc.want)
		}
	}
}
