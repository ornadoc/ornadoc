package main

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// draws is a build that asks for the pages in order and joins what it gets.
func draws(pages ...string) func(pngFunc, *report) ([]byte, error) {
	return func(png pngFunc, r *report) ([]byte, error) {
		draw := pageDrawer(png, r)
		var out []string
		for _, p := range pages {
			data, err := draw("chart", []byte(p))
			if err != nil {
				data = []byte("text")
			}
			out = append(out, string(data))
		}
		return []byte(strings.Join(out, " ")), nil
	}
}

// Pictures stay in their places when later batches are done first, and equal ones are drawn once.
func TestDrawAheadKeepsOrder(t *testing.T) {
	var drawn atomic.Int32
	log := newReport(io.Discard)
	pages, want := []string{"0", "empty", "0"}, []string{"png0", "text", "png0"}
	for i := range 20 {
		pages, want = append(pages, fmt.Sprint(i+1)), append(want, fmt.Sprint("png", i+1))
	}
	got, err := drawAhead(draws(pages...), func(pages [][]byte) ([][]byte, error) {
		time.Sleep(time.Duration(50/(drawn.Add(int32(len(pages))))) * time.Millisecond)
		out := make([][]byte, len(pages))
		for i, p := range pages {
			if string(p) != "empty" {
				out[i] = fmt.Append(nil, "png", string(p))
			}
		}
		return out, nil
	}, log)
	if err != nil || string(got) != strings.Join(want, " ") {
		t.Errorf("got %q, %v, want %q", got, err, want)
	}
	if n := int(drawn.Load()); n != 22 {
		t.Errorf("drew %d pages, want 22", n)
	}
	if len(log.Warnings) != 1 || !strings.Contains(log.Warnings[0], "a chart is exported as text") {
		t.Errorf("want one warning, for the empty chart: %q", log.Warnings)
	}
}

// A Chrome that does not work is not started for every block, and reported once.
func TestDrawAheadStopsWithoutChrome(t *testing.T) {
	var tried atomic.Int32
	log := newReport(io.Discard)
	pages := make([]string, 100)
	for i := range pages {
		pages[i] = fmt.Sprint(i)
	}
	got, err := drawAhead(draws(pages...), func([][]byte) ([][]byte, error) {
		tried.Add(1)
		return nil, errors.New("no Chrome")
	}, log)
	if err != nil || string(got) != strings.Join(slices.Repeat([]string{"text"}, 100), " ") {
		t.Errorf("got %q, %v", got, err)
	}
	if tried.Load() > 8 || len(log.Warnings) != 1 || !strings.Contains(log.Warnings[0], "no Chrome") {
		t.Errorf("tried %d times with warnings %q, want a few and one", tried.Load(), log.Warnings)
	}
}

// Without pictures one build is enough, unless it has something to report.
func TestDrawAheadWithoutPictures(t *testing.T) {
	for _, warning := range []string{"", "no plugin"} {
		builds, log := 0, newReport(io.Discard)
		got, err := drawAhead(func(_ pngFunc, r *report) ([]byte, error) {
			builds++
			if warning != "" {
				r.warn(warning)
			}
			return []byte("file"), nil
		}, nil, log)
		if err != nil || string(got) != "file" || strings.Join(log.Warnings, "") != warning {
			t.Errorf("got %q, %v, warnings %q, want %q", got, err, log.Warnings, warning)
		}
		if warning == "" && builds != 1 {
			t.Errorf("built %d times, want once", builds)
		}
	}
}
