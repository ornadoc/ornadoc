package themes

import "github.com/ornadoc/ornadoc/core"

var darkVars = map[string]string{
	"page-bg": "#0b1120", "text": "#e2e8f0", "muted": "#94a3b8", "accent": "#818cf8", "on-accent": "#0b1120",
	"surface": "#111a2e", "surface-2": "#1a2540", "border": "#26324d", "code-bg": "rgba(148,163,184,.16)",
}

func init() { core.RegisterTheme("dark", core.Theme{Dark: true, Vars: darkVars, Opposite: lightVars}) }
