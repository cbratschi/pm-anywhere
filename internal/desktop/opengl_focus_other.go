//go:build !darwin || !cgo

package desktop

// focusNativeGLWindow leaves keyboard activation to the native Tk host.
func (*window) focusNativeGLWindow() {}

// installNativeGLKeys uses normal Tk key delivery on other hosts.
func (*window) installNativeGLKeys() {}

// releaseNativeGLKeys has no extra event handler to remove on other hosts.
func (*window) releaseNativeGLKeys() {}
