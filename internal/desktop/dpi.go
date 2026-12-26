package desktop

import (
    "math"
    "strconv"
)

// toolkitDPI reads the display density reported by Tk on hosts without a
// per-window query. Round small physical calibration errors to standard DPI.
func toolkitDPI() int {
    value, err := strconv.ParseFloat(call("winfo", "fpixels", ".", "1i"), 64)

    if err != nil || math.IsNaN(value) || value < 100 {
        return 96
    }

    return int(math.Round(value))
}

// pixels converts signed OS/2 coordinates into device pixels at 96 logical DPI.
func pixels(value, dpi int) int {
    return int(math.Round(float64(value) * float64(dpi) / 96))
}

// updateScale changes only the host presentation. Guest dimensions and input
// stay in logical pixels so resources keep their original relative positions.
func (w *window) updateScale() bool {
    dpi := min(384, max(96, monitorDPI()))

    if dpi == w.dpi {
        return false
    }

    w.dpi = dpi

    call("setDensity", num(dpi))

    return true
}
