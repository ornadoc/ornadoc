package props

import "github.com/ornadoc/ornadoc/core"

func init() {
	core.RegisterPlain("background", "background-color", "background-size", "background-position", "background-repeat")
	core.RegisterProperty("background-image", func(v string) (string, error) {
		u, err := core.ImageURL(v)
		return "background-image:" + u, err
	})
}
