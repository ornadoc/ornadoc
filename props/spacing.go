package props

import "github.com/ornadoc/ornadoc/core"

func init() {
	core.RegisterPlain("padding", "margin", "margin-top", "margin-right", "margin-bottom", "margin-left", "gap")
}
