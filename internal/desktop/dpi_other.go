//go:build !windows

package desktop

// enableDPI leaves platform display negotiation to Tk on Unix hosts.
func enableDPI() {}

// monitorDPI applies the selected Mac UI percentage in logical points.
// Cocoa handles Retina backing pixels independently of this setting.
func monitorDPI() int {
    if call("tk", "windowingsystem") == "aqua" {
        const whole = 100 // Percent for an unscaled logical display.

        updateMacMonitor()

        return logicalDPI * number(call("set", "::pmPercent")) / whole
    }

    return toolkitDPI()
}
