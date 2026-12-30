package core

import (
	"strings"
	"testing"
)

// Links in a head hook's tags are rewritten; text that looks like one inside its script is code.
func TestHeadHookScriptStaysAsIs(t *testing.T) {
	t.Setenv("ORNA_CONFIG", "")
	const js = `<script>x='<a href="'+u+'">'+'<img src="/i.png">'</script>`
	RegisterHeadHook("script-test", func(string, string) (string, error) {
		return js + `<script src="/a.js"></script><link href="b.css?x=1&copy=2">`, nil
	})
	defer delete(headHooks, "script-test")
	for name, tt := range map[string]struct{ url, want string }{
		"same place": {"docs/p.html", `<script src="../a.js"></script><link href="b.css?x=1&copy=2">`},
		"moved":      {"docs/p/", `<script src="../../a.js"></script>`},
	} {
		got, err := hookHead(Options{Site: true, Page: "docs/p.md", SiteRoot: strings.Repeat("../", strings.Count(tt.url, "/")), Pages: map[string]string{"docs/p.md": tt.url}}, &Deps{})
		if err != nil || !strings.HasPrefix(got, js) || !strings.Contains(got, tt.want) {
			t.Errorf("%s: %v\n%s", name, err, got)
		}
	}
}
