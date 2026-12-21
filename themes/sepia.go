package themes

import "github.com/ornadoc/ornadoc/core"

func init() {
	core.RegisterTheme("sepia", core.Theme{Vars: map[string]string{
		"page-bg": "#f4ecd8", "text": "#3b2f20", "muted": "#7a6a55", "accent": "#a0522d", "on-accent": "#ffffff",
		"surface": "#fbf6ea", "surface-2": "#ece0c6", "border": "#dccfb2", "code-bg": "rgba(122,106,85,.15)",
		"font": `Georgia,"Times New Roman",serif`,
	}, Opposite: map[string]string{ // lamp-lit paper
		"page-bg": "#1c1712", "text": "#eadfc8", "muted": "#ab9a80", "accent": "#d98a5a", "on-accent": "#1c1712",
		"surface": "#26201a", "surface-2": "#322a21", "border": "#463a2c", "code-bg": "rgba(234,223,200,.12)",
	}})
}
