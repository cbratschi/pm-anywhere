//go:build !darwin || !cgo

package desktop

// registerDisplayFonts leaves device-pixel rendering to the PM painter.
func registerDisplayFonts() {}

// displayFamily leaves font selection to the toolkit on other platforms.
func displayFamily() string {
    return ""
}
