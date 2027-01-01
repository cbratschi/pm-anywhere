//go:build !windows

package desktop

// enableDPI leaves platform display negotiation to Tk on Unix hosts.
func enableDPI() {}

// monitorDPI refreshes the Mac work area and uses logical points before
// applying the selected scale. Cocoa handles Retina pixels separately.
// X11 uses the toolkit density when the user selects automatic scaling.
func monitorDPI() int {
    if call("tk", "windowingsystem") == "aqua" {
        updateMacMonitor()

        return logicalDPI
    }

    return toolkitDPI()
}
