package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/ornadoc/ornadoc"
	"github.com/ornadoc/ornadoc/site"
)

// report is what a build did, as `orna build -json` prints it.
type report struct {
	Success  bool     `json:"success"`
	Files    int      `json:"files"` // pages and copied files written
	Warnings []string `json:"warnings"`
	Errors   []string `json:"errors"`
	log      io.Writer
}

// newReport starts a report that also logs its warnings, for people.
func newReport(log io.Writer) *report {
	return &report{Warnings: []string{}, Errors: []string{}, log: log} // lists, never null, in the JSON
}

func (r *report) warn(msgs ...string) {
	r.Warnings = append(r.Warnings, msgs...)
	for _, msg := range msgs {
		fmt.Fprintln(r.log, "warn", msg)
	}
}

// lint adds a page's warnings to the report and returns its errors, one by one.
func (r *report) lint(name string, page *ornadoc.Result) error {
	found := site.Lint(name, page)
	r.warn(found.Warnings...)
	var errs []error
	for _, msg := range found.Errors {
		errs = append(errs, errors.New(msg))
	}
	return errors.Join(errs...)
}

// strict fails a build with -strict that has warnings; call it before writing.
func (r *report) strict(on bool) error {
	if on && len(r.Warnings) > 0 {
		return site.StrictError(len(r.Warnings))
	}
	return nil
}

// write prints the report of a build that ended with err.
func (r *report) write(w io.Writer, err error) error {
	r.Success = err == nil
	if joined, ok := err.(interface{ Unwrap() []error }); ok { // each page or broken link has its own error
		for _, e := range joined.Unwrap() {
			r.Errors = append(r.Errors, e.Error())
		}
	} else if err != nil {
		r.Errors = append(r.Errors, err.Error())
	}
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	return enc.Encode(r)
}
