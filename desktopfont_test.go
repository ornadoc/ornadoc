package ornadoc

import (
	"strings"
	"testing"
)

func TestNameSystemFont(t *testing.T) {
	t.Setenv("ORNA_CONFIG", "")
	page, err := Render([]byte("---\nlayout: slides\n---\n# Hi\n"))
	if err != nil {
		t.Fatal(err)
	}
	for setting, want := range map[string]string{
		"'Ubuntu 11'\n":        `--font:"Ubuntu",system-ui,`,
		"'Noto Sans CJK 10.5'": `--font:"Noto Sans CJK",system-ui,`,
		"":                     "--font:system-ui,",
		"'x\";}</style> 11'":   "--font:system-ui,",
	} {
		if got := string(nameSystemFont(page, []byte(setting))); !strings.Contains(got, want) || strings.Contains(got, `x";}`) {
			t.Errorf("%q: page has no %s", setting, want)
		}
	}
}
