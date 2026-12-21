package props

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/ornadoc/ornadoc/core"
)

// animate:<effect> on any block (entrances such as fade or bounce, pulse and shake to draw the eye),
// timed with animate-duration:2s, animate-delay:500ms and animate-repeat:infinite|3.
// The keyframes are in core/animation.go, added to pages that use them.
var effects = []string{"fade", "slide-up", "slide-down", "slide-left", "slide-right", "zoom", "pop", "flip", "rotate", "blur", "bounce",
	"wipe-right", "wipe-left", "wipe-up", "wipe-down", "unfold", "expand", "drop", "roll", "skew", "swing",
	"pulse", "shake", "wobble", "tada", "jello", "heartbeat", "float", "flash", "spin", "draw"}

var (
	timeRe  = regexp.MustCompile(`^(\d+(\.\d+)?|\.\d+)(s|ms)$`)
	countRe = regexp.MustCompile(`^[1-9]\d{0,2}$`)
)

func init() {
	core.RegisterProperty("animate", func(v string) (string, error) {
		v = strings.ToLower(strings.TrimSpace(v))
		if v == "none" {
			return "animation:none", nil
		}
		for _, e := range effects {
			if v == e {
				ease := "ease-out"
				if v == "draw" || v == "spin" {
					ease = "linear" // charts reveal one point per equal slice of time; spins turn evenly
				}
				return "animation:orna-" + v + " var(--orna-dur,.8s) " + ease + " var(--orna-delay,0s) var(--orna-repeat,1) both", nil
			}
		}
		return "", fmt.Errorf("unknown effect %q (%s or none)", v, strings.Join(effects, ", "))
	})
	core.RegisterProperty("animate-duration", animTime("--orna-dur"))
	core.RegisterProperty("animate-delay", animTime("--orna-delay"))
	core.RegisterProperty("animate-repeat", func(v string) (string, error) {
		v = strings.ToLower(strings.TrimSpace(v))
		switch {
		case v == "infinite" || v == "true" || v == "yes":
			return "--orna-repeat:infinite", nil
		case v == "false" || v == "no":
			return "--orna-repeat:1", nil
		case countRe.MatchString(v):
			return "--orna-repeat:" + v, nil
		}
		return "", fmt.Errorf("animate-repeat is infinite, true, false or a count like 3, not %q", v)
	})
}

func animTime(name string) core.Property {
	return func(v string) (string, error) {
		v = strings.ToLower(strings.TrimSpace(v))
		if !timeRe.MatchString(v) {
			return "", fmt.Errorf("expected a time like 2s or 500ms, not %q", v)
		}
		return name + ":" + v, nil
	}
}
