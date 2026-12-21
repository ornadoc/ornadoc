package props

import "github.com/ornadoc/ornadoc/core"

func init() {
	core.RegisterPlain("text-align", "font-family", "font-size", "font-weight", "font-style",
		"line-height", "letter-spacing", "text-transform", "text-decoration")
}
