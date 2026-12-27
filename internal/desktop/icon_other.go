//go:build !darwin || !cgo

package desktop

// installDockIcon leaves the native task icon under Tk's control.
func installDockIcon() bool {
    return false
}
