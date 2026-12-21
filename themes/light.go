package themes

import "github.com/ornadoc/ornadoc/core"

var lightVars = map[string]string{
	"page-bg": "#ffffff", "text": "#1f2933", "muted": "#556274", "accent": "#4f46e5", "on-accent": "#ffffff",
	"surface": "#ffffff", "surface-2": "#f1f5f9", "border": "#e2e8f0", "code-bg": "rgba(127,127,127,.14)",
}

func init() { core.RegisterTheme("light", core.Theme{Vars: lightVars, Opposite: darkVars}) }
