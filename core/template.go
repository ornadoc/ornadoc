package core

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"text/template"
	"text/template/parse"
)

// Templates: Go template actions (as in Helm) over the document text, before
// it is rendered. The data is vars: (from the front matter and .ornarc) and .title:
//
//	{{ if eq .env "prod" }}Live{{ else }}Draft{{ end }}
//	{{ range split "," .regions }}- {{ . }}
//	{{ end }}
//
// The output is Ornadoc source, rendered (and escaped) like any other text.
// Code (fences and `spans`) and plain {{name}} variables are left as they are.

// Limits, so a hostile document cannot make a build run for long: every
// function call pays for the bytes it reads, loops share one item budget, and
// range bodies are small. Builtins that cannot be counted are turned off.
const (
	maxTemplateOutput = 10 << 20  // bytes written
	maxTemplateWork   = 100 << 20 // bytes read by functions, per page
	maxRangeItems     = 1000      // per split
	maxRangeTotal     = 10000     // items over all ranges on a page
	maxRangeBody      = 10000     // characters inside all range bodies on a page
	maxRangeDepth     = 2
)

// templateRe spots template logic; documents without it skip the template pass,
// so prose like "{{ x }}" in a Vue guide keeps rendering as before.
var templateRe = regexp.MustCompile(`\{\{-?\s*(if|range|with|\.|\$)`)

// bareVarRe is a plain {{name}} variable, rendered later by the inline variable syntax.
var bareVarRe = regexp.MustCompile(`\{\{-?\s*([A-Za-z][\w-]*)\s*-?\}\}`)

// fieldRe matches a variable in a template action, such as .wonN.
var fieldRe = regexp.MustCompile(`\.([A-Za-z_]\w*)`)

// shortcut: inline code is found with a simple `x` / “x“ match; spans with longer backtick runs are not masked.
var codeSpanRe = regexp.MustCompile("``[^`]*``|`[^`\n]*`")

var templateKeywords = map[string]bool{"else": true, "end": true, "break": true, "continue": true}

var (
	errTooLarge = fmt.Errorf("result larger than %d MB", maxTemplateOutput>>20)
	errTooMuch  = errors.New("too much work (templates and variables are limited so a document can't slow a build down)")
)

const maskOpen = "\x00{" // stands in for "{{" the template must not see

const (
	noValue     = "<no value>"     // what text/template prints for a missing value
	maskNoValue = "<\x00no value>" // the same words written by the author, which stay
)

// work is what one page's templates, variables and tables of contents have spent, includes counted in,
// and the files it has read.
type work struct {
	bytes, items, rangeBody int
	deps                    Deps // files that calc: read, before the page has a Context
	files                   *Files
}

func (w *work) spend(strs ...string) error {
	for _, s := range strs {
		w.bytes += len(s) + 64 // a call costs something even on empty strings
	}
	if w.bytes > maxTemplateWork {
		return errTooMuch
	}
	return nil
}

func templateFuncs(w *work) template.FuncMap {
	str1 := func(f func(string) string) func(string) (string, error) {
		return func(s string) (string, error) { return f(s), w.spend(s) }
	}
	test := func(f func(s, x string) bool) func(x, s string) (bool, error) {
		return func(x, s string) (bool, error) { return f(s, x), w.spend(s, x) }
	}
	off := func(name string) func(...any) (string, error) {
		return func(...any) (string, error) { return "", fmt.Errorf("%s is not available in templates", name) }
	}
	fm := template.FuncMap{
		"default": func(def, v any) any {
			if empty(v) {
				return def
			}
			return v
		},
		"empty":     empty,
		"gt":        order(func(a, b float64) bool { return a > b }),
		"ge":        order(func(a, b float64) bool { return a >= b }),
		"lt":        order(func(a, b float64) bool { return a < b }),
		"le":        order(func(a, b float64) bool { return a <= b }),
		"upper":     str1(strings.ToUpper),
		"lower":     str1(strings.ToLower),
		"trim":      str1(strings.TrimSpace),
		"contains":  test(strings.Contains),
		"hasPrefix": test(strings.HasPrefix),
		"hasSuffix": test(strings.HasSuffix),
		"eq":        func(a any, bs ...any) (bool, error) { return compare(w, a, bs) },
		"ne": func(a, b any) (bool, error) {
			eq, err := compare(w, a, []any{b})
			return !eq, err
		},
		"replace": func(old, repl, s string) (string, error) {
			if len(s)+strings.Count(s, old)*(len(repl)-len(old)) > maxTemplateOutput {
				return "", errTooLarge
			}
			r := strings.ReplaceAll(s, old, repl)
			return r, w.spend(s, r)
		},
		"join": func(sep string, l []string) (string, error) {
			n := len(sep) * len(l)
			for _, x := range l {
				n += len(x)
			}
			if n > maxTemplateOutput {
				return "", errTooLarge
			}
			r := strings.Join(l, sep)
			return r, w.spend(r)
		},
		"split": func(sep, s string) ([]string, error) {
			if s == "" {
				return nil, nil
			}
			l := strings.Split(s, sep)
			if len(l) > maxRangeItems {
				return nil, fmt.Errorf("split: more than %d items", maxRangeItems)
			}
			if w.items += len(l); w.items > maxRangeTotal {
				return nil, errTooMuch
			}
			for i := range l {
				l[i] = strings.TrimSpace(l[i])
			}
			return l, w.spend(s)
		},
	}
	// printf with a huge width ("%999999999d") allocates without limit; the
	// others build strings or compare without paying for it.
	for _, name := range []string{"printf", "print", "println", "html", "js", "urlquery", "call", "slice"} {
		fm[name] = off(name)
	}
	return fm
}

// compare is eq for the values templates see (strings, booleans, numbers).
func compare(w *work, a any, bs []any) (bool, error) {
	for _, b := range bs {
		as, aok := a.(string)
		bstr, bok := b.(string)
		if aok && bok {
			if err := w.spend(as, bstr); err != nil {
				return false, err
			}
		}
		if a == b {
			return true, nil
		}
		if x, ok := a.(Calculated); ok { // {{ if eq .lost 0 }}
			if n, err := number(b); err == nil && n == x.Value {
				return true, nil
			}
		}
	}
	return false, nil
}

func empty(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case string:
		return x == ""
	case bool:
		return !x
	case []string:
		return len(x) == 0
	}
	return false
}

// applyTemplate runs the template actions in body. line is body's first line.
// shortcut: lines removed by a false branch shift later "line N" errors; map output lines back if users hit it.
func applyTemplate(body string, meta map[string]string, line int, w *work) (string, error) {
	if !strings.Contains(body, "{{") {
		return body, nil // no actions: skip masking and parsing
	}
	masked := strings.ReplaceAll(maskCode(body), noValue, maskNoValue)
	if !templateRe.MatchString(masked) {
		return body, nil
	}
	t, err := template.New("orna").Funcs(templateFuncs(w)).Option("missingkey=zero").Parse(masked)
	if err != nil {
		return "", templateErr(err, line)
	}
	if len(t.Templates()) > 1 {
		return "", errors.New("templates: define and block are not supported")
	}
	if err := checkTemplate(t.Root, 0, line, &w.rangeBody); err != nil {
		return "", err
	}
	// The data is the vars: group, plus .title.
	data := map[string]any{"title": meta["title"]}
	for k, v := range meta {
		name, ok := strings.CutPrefix(k, "vars.")
		if !ok {
			continue
		}
		data[name] = v
		if v == "true" || v == "false" {
			data[name] = v == "true" // draft: false is false in {{ if .draft }}
		}
		if r, ok := calculated(meta, name); ok && (!math.IsNaN(r.Value) || r.Text == noNumber) {
			data[name] = r // text from a file stays a string
		}
	}
	// Front matter keys are lowercased, so .wonN must find wonN: too.
	for _, m := range fieldRe.FindAllStringSubmatch(masked, -1) {
		if v, ok := data[strings.ToLower(m[1])]; ok {
			data[m[1]] = v
		}
	}
	var out limitWriter
	if err := t.Execute(&out, data); err != nil {
		return "", templateErr(err, line)
	}
	// Helm does the same: a missing value prints nothing.
	s := strings.ReplaceAll(out.String(), noValue, "")
	return unmask.Replace(s), nil
}

// unmask undoes maskCode and the maskNoValue swap.
var unmask = strings.NewReplacer(maskOpen, "{{", maskNoValue, noValue)

// maskCode hides "{{" inside code and plain {{name}} variables from the template.
func maskCode(body string) string {
	lines := strings.Split(body, "\n")
	inFence := ""
	for i, l := range lines {
		was := inFence
		inFence = Fence(l, inFence)
		if !strings.Contains(l, "{{") {
			continue
		}
		if was != "" || inFence != "" {
			lines[i] = strings.ReplaceAll(l, "{{", maskOpen)
			continue
		}
		l = codeSpanRe.ReplaceAllStringFunc(l, func(s string) string { return strings.ReplaceAll(s, "{{", maskOpen) })
		lines[i] = bareVarRe.ReplaceAllStringFunc(l, func(s string) string {
			if templateKeywords[bareVarRe.FindStringSubmatch(s)[1]] {
				return s
			}
			return maskOpen + s[2:]
		})
	}
	return strings.Join(lines, "\n")
}

// checkTemplate refuses what could run for a very long time: ranges over
// anything but split (a number, len ...), deeply nested ranges and long range bodies.
func checkTemplate(n parse.Node, depth, line int, size *int) error {
	switch x := n.(type) {
	case *parse.ListNode:
		if x == nil {
			return nil
		}
		for _, c := range x.Nodes {
			if err := checkTemplate(c, depth, line, size); err != nil {
				return err
			}
		}
	case *parse.IfNode:
		return checkBranch(&x.BranchNode, depth, line, size)
	case *parse.WithNode:
		return checkBranch(&x.BranchNode, depth, line, size)
	case *parse.RangeNode:
		cmds := x.Pipe.Cmds
		if len(cmds) != 1 || len(cmds[0].Args) == 0 || cmds[0].Args[0].String() != "split" {
			return fmt.Errorf("line %d: templates: range works only over split, e.g. {{ range split \",\" .items }}", x.Line+line-1)
		}
		if depth+1 > maxRangeDepth {
			return fmt.Errorf("line %d: templates: ranges nested deeper than %d", x.Line+line-1, maxRangeDepth)
		}
		if depth == 0 { // each run of the body costs about its length
			if *size += len(x.List.String()); *size > maxRangeBody {
				return fmt.Errorf("line %d: templates: range bodies longer than %d characters in all", x.Line+line-1, maxRangeBody)
			}
		}
		return checkBranch(&x.BranchNode, depth+1, line, size)
	case *parse.TemplateNode:
		return errors.New("templates: {{ template }} is not supported")
	}
	return nil
}

func checkBranch(b *parse.BranchNode, depth, line int, size *int) error {
	if err := checkTemplate(b.List, depth, line, size); err != nil {
		return err
	}
	return checkTemplate(b.ElseList, depth, line, size)
}

var templateErrRe = regexp.MustCompile(`^template: orna:(\d+)(:\d+)?: (?:executing "orna" at <[^>]*>: )?`)

// templateErr turns "template: orna:3:5: ..." into "line N: templates: ...".
func templateErr(err error, line int) error {
	msg := err.Error()
	if m := templateErrRe.FindStringSubmatch(msg); m != nil {
		n, _ := strconv.Atoi(m[1])
		return fmt.Errorf("line %d: templates: %s", n+line-1, strings.ReplaceAll(msg[len(m[0]):], maskOpen, "{{"))
	}
	return fmt.Errorf("templates: %s", msg)
}

// limitWriter caps template output; Execute stops at the first write error.
type limitWriter struct{ strings.Builder }

func (w *limitWriter) Write(p []byte) (int, error) {
	if w.Len()+len(p) > maxTemplateOutput {
		return 0, errTooLarge
	}
	return w.Builder.Write(p)
}
