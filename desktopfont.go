package ornadoc

import (
	"bytes"
	"os/exec"
	"regexp"
)

// fontSettingRe matches a GNOME font setting, 'Ubuntu 11', and catches the family.
var fontSettingRe = regexp.MustCompile(`^'([\pL\pN][\pL\pN ._-]*) [0-9.]+'\s*$`)

// withDesktopFont makes a page in the default font look as it does in a normal
// browser window. On Linux, system-ui is the desktop's font there, but headless
// Chrome does not read that setting and takes another one.
// shortcut: only desktops with GNOME's settings (gsettings), add others when someone asks.
func withDesktopFont(page []byte) []byte {
	setting, err := exec.Command("gsettings", "get", "org.gnome.desktop.interface", "font-name").Output()
	if err != nil {
		return page // not such a desktop: macOS, Windows, a server
	}
	return nameSystemFont(page, setting)
}

func nameSystemFont(page, setting []byte) []byte {
	m := fontSettingRe.FindSubmatch(setting)
	if m == nil {
		return page
	}
	return bytes.Replace(page, []byte("--font:system-ui,"), []byte(`--font:"`+string(m[1])+`",system-ui,`), 1)
}
