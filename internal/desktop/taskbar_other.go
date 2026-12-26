//go:build !windows

package desktop

// LaunchWindow leaves startup and activation to the platform launcher.
func LaunchWindow() bool {
    return false
}

// prepareTaskbar leaves task switching to the platform's window manager.
func prepareTaskbar() {}

// activateWindow leaves initial focus to Tk on non-Windows hosts.
func activateWindow() {}

// attachTool leaves palette ownership and stacking to Tk's transient window.
func attachTool(string) {}
