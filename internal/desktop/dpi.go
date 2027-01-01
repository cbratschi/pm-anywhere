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

// displayDPI resolves an absolute PM percentage independently of the
// monitor's current scaling. Automatic mode follows the host display.
func displayDPI(monitor int, selection string) int {
    const (
        whole = 100 // Percent of PM's unscaled 96 DPI display.
        limit = maxDPI * whole / logicalDPI
    )

    percent, err := strconv.Atoi(selection)

    if err != nil || percent < whole || percent > limit {
        return min(maxDPI, max(logicalDPI, monitor))
    }

    return logicalDPI * percent / whole
}

// applyScale keeps the visible logical client size stable when a menu
// selection changes the window density or returns to automatic scaling.
func (w *window) applyScale() {
    call("beginScale")

    if w.updateScale() {
        w.controls()
    }

    call("finishScale")
}

// restoreScale carries a dialog's selection back to its suspended owner.
// Each window has its own Tk interpreter and menu variables.
func (w *window) restoreScale(percent string) {
    if call("set", "::pmPercent") != percent {
        call("set", "::pmPercent", percent)
        w.applyScale()
    }
}

// updateScale changes only the host presentation. Guest dimensions and input
// stay in logical pixels so resources keep their original relative positions.
func (w *window) updateScale() bool {
    dpi := displayDPI(monitorDPI(), call("set", "::pmPercent"))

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
