package desktop

import "testing"

// TestDisplayDPI exercises monitor changes and absolute menu percentages.
// A high-density monitor must not multiply an explicit choice a second time.
func TestDisplayDPI(t *testing.T) {
    const (
        automatic = "auto" // Tk menu value for following the current monitor.
        standard  = 96     // PM logical DPI.
        enlarged  = 120    // 125 percent.
        large     = 144    // 150 percent.
        double    = 192    // 200 percent.
    )

    cases := []struct {
        monitor   int
        selection string
        want      int
    }{
        {standard, automatic, standard},
        {double, automatic, double},
        {standard, "125", enlarged},
        {double, "150", large},
        {large, "100", standard},
        {double, "200", double},
        {large, "invalid", large},
    }

    for _, sample := range cases {
        if got := displayDPI(sample.monitor, sample.selection); got != sample.want {
            t.Errorf("monitor %d with %s: got %d, want %d", sample.monitor, sample.selection, got, sample.want)
        }
    }
}
