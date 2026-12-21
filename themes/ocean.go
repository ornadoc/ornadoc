package themes

import "github.com/ornadoc/ornadoc/core"

func init() {
	core.RegisterTheme("ocean", core.Theme{Vars: map[string]string{
		"page-bg": "#f0f7fb", "text": "#0f2a3d", "muted": "#4d6b80", "accent": "#0369a1", "on-accent": "#ffffff",
		"surface": "#ffffff", "surface-2": "#e0f0f8", "border": "#c8e1ee", "code-bg": "rgba(2,132,199,.10)",
	}, Opposite: map[string]string{ // deep water
		"page-bg": "#06182a", "text": "#dbeaf5", "muted": "#8fb0c7", "accent": "#38bdf8", "on-accent": "#06182a",
		"surface": "#0b2236", "surface-2": "#11304a", "border": "#1c405f", "code-bg": "rgba(56,189,248,.14)",
	}})
}
