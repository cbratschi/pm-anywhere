//go:build !darwin || !cgo

package desktop

// SetApplicationName leaves window titles to the host on systems without AppKit.
func SetApplicationName(_ string) {}

// prepareApplicationMenu is unnecessary outside AppKit.
func prepareApplicationMenu() {}

// installDockIcon leaves the native task icon under Tk's control.
func installDockIcon(_ []byte) bool {
    return false
}
