package core

import "testing"

// The lead prefilter must never skip a line the fence or ::: regexps match.
func TestLeadPrefilter(t *testing.T) {
	lines := []string{
		"::: box", "  ::: grid 3", "\t:::", ":::", " \f\r::: card", "::::",
		"```", "  ```csv title:x", "~~~", "\t~~~~ math", "``` ",
		"", "   ", "text ::: box", "a ```", ": not", "`code`", "~x", "\v::: box",
	}
	for _, l := range lines {
		c := lead(l)
		if (openRe.MatchString(l) || closeRe.MatchString(l)) && c != ':' {
			t.Errorf("lead(%q) = %q skips a ::: match", l, c)
		}
		if (fenceRe.MatchString(l) || langRe.MatchString(l)) && c != '`' && c != '~' {
			t.Errorf("lead(%q) = %q skips a fence match", l, c)
		}
	}
}
