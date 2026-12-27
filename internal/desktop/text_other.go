//go:build !darwin || !cgo

package desktop

// registerDisplayFonts leaves device-pixel rendering to the PM painter.
func registerDisplayFonts() {}
