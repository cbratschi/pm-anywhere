//go:build !windows

package desktop

// installMouseNavigation provides a no-op cleanup for Tk hosts that use
// numbered button events directly.
func installMouseNavigation() func() {
    return func() {}
}
