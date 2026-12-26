//go:build !windows

package desktop

// enableDPI leaves platform display negotiation to Tk on Unix hosts.
func enableDPI() {}

// monitorDPI uses logical Tk pixels. Cocoa provides its own backing scale.
func monitorDPI() int {
    if call("tk", "windowingsystem") == "aqua" {
        return 96
    }

    return toolkitDPI()
}
