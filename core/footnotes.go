package core

import (
	"regexp"
	"strings"
)

var (
	noteDefRe = regexp.MustCompile(`^ {0,3}\[\^([^\]\n]+)\]:`)
	noteRefRe = regexp.MustCompile(`\[\^([^\]\n]+)\]`)
	// blockStartRe matches lines that end a paragraph without a blank line before them.
	blockStartRe = regexp.MustCompile("^\\s*(:{3}|`{3}|~{3}|#{1,6}\\s|[-*+]\\s|>|\\d+[.)]\\s|\\[\\^)")
)

// noteDefs returns the source of each footnote defined in lines, by label:
// not those in code or in ::: blocks, which are rendered on their own.
func noteDefs(lines []string) map[string]string {
	defs := map[string]string{}
	depth, inFence := 0, ""
	for i := 0; i < len(lines); i++ {
		if inFence = Fence(lines[i], inFence); inFence != "" {
			continue
		}
		if m := openRe.FindStringSubmatch(lines[i]); m != nil && !directives[m[1]].Void {
			depth++
		} else if closeRe.MatchString(lines[i]) {
			depth--
		}
		m := noteDefRe.FindStringSubmatch(lines[i])
		if m == nil || depth > 0 {
			continue
		}
		end := noteEnd(lines, i)
		if _, ok := defs[m[1]]; !ok {
			defs[m[1]] = strings.Join(lines[i:end], "\n")
		}
		i = end - 1
	}
	return defs
}

// noteEnd returns the index after the footnote that starts at lines[start]:
// it goes on with indented lines, and with the rest of its paragraph.
func noteEnd(lines []string, start int) int {
	end := start + 1
	for j := end; j < len(lines); j++ {
		l := lines[j]
		if strings.TrimSpace(l) == "" {
			continue
		}
		indented := strings.HasPrefix(l, "    ") || strings.HasPrefix(l, "\t")
		if lead(l) == ':' && (openRe.MatchString(l) || closeRe.MatchString(l)) ||
			!indented && (j > end || blockStartRe.MatchString(l)) {
			break
		}
		end = j + 1
	}
	return end
}

// addNotes appends the footnotes src refers to but does not define itself, as
// Markdown is rendered in parts, split at blocks and data fences. The Markdown
// renderer drops the ones that turn out not to be used, as in `[^1]` in code.
// shortcut: a note that only another note refers to can show twice, and an error inside an added note gives a line after its real one;
// take the definitions out of the text and keep their lines if that confuses people.
func addNotes(src string, notes map[string]string) string {
	refs := noteRefRe.FindAllStringSubmatch(src, -1)
	if refs == nil {
		return src
	}
	seen := map[string]bool{}
	for label := range noteDefs(strings.Split(src, "\n")) {
		seen[label] = true
	}
	for i := 0; i < len(refs); i++ { // refs grows: a note can refer to another note
		label := refs[i][1]
		if def, ok := notes[label]; ok && !seen[label] {
			src += "\n\n" + def + "\n"
			refs = append(refs, noteRefRe.FindAllStringSubmatch(def, -1)...)
		}
		seen[label] = true
	}
	return src
}
