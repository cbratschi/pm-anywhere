package desktop

import (
    "math"
    "strconv"
)

// logicalDPI is the PM display density before host scaling.
const logicalDPI = 96

// toolkitDPI reads the display density reported by Tk on hosts without a
// per-window query. Round small physical calibration errors to standard DPI.
func toolkitDPI() int {
    value, err := strconv.ParseFloat(call("winfo", "fpixels", ".", "1i"), 64)

    if err != nil || math.IsNaN(value) || value < 100 {
        return logicalDPI
    }

    return int(math.Round(value))
}

// pixels converts signed OS/2 coordinates into device pixels at 96 logical DPI.
func pixels(value, dpi int) int {
    return int(math.Round(float64(value) * float64(dpi) / logicalDPI))
}

// maxDPI matches the upper bound of the shared control rasterizer.
const maxDPI = 4 * logicalDPI

// updateScale changes only the host presentation. Guest dimensions and input
// stay in logical pixels so resources keep their original relative positions.
func (w *window) updateScale() bool {
    dpi := min(maxDPI, max(logicalDPI, monitorDPI()))

    if placement, ok := w.guest.Placement(); ok && placement.Visible {
        dpi = number(call("desktopDensity", num(dpi), num(logicalDPI), num(placement.Width), num(placement.Height)))
    }

    if dpi == w.dpi {
        return false
    }

    w.dpi = dpi

    call("setDensity", num(dpi))

    return true
}
