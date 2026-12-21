package props

import "github.com/ornadoc/ornadoc/core"

func init() {
	core.RegisterPlain("border", "border-color", "border-width", "border-style", "border-radius",
		"border-top", "border-right", "border-bottom", "border-left", "box-shadow")
}
