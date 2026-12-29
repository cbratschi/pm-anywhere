package pm

import (
    "fmt"
    "slices"
    "strings"
    "testing"
)

// bitmapProbeReadings inspects the guest's displayed results after one
// paint. Both headers must describe the same bitmap, even though the guest
// deletes its first copy before querying the second one.
func bitmapProbeReadings(t *testing.T, m *Machine) []pair {
    t.Helper()

    const (
        resources  = 4 // PMSBMP requests the atlas, two signs and the combo arrow.
        monochrome = 3 // The two signs and the arrow have readable raster contents.
        signs      = 2
    )

    view := m.Canvas()

    if m.Busy() || view == nil || m.Title() != "PM System Bitmaps 1.0" {
        t.Fatal("PMSBMP did not return to its client")
    }

    if len(m.services.bitmapCopies) != 0 || len(m.bitmaps) != 0 ||
        len(m.devices) != 0 || len(m.spaces) != 0 {
        t.Fatal("a temporary bitmap, device or presentation space outlived the paint")
    }

    counts := make(map[string]int)

    var handles []pair
    var contrasts int

    for _, run := range view.Runs {
        text := strings.Join(strings.Fields(run.Text), " ")

        counts[text]++

        if strings.HasPrefix(text, "A=") {
            var a, b int

            _, err := fmt.Sscanf(text, "A=%d B=%d", &a, &b)

            if err != nil || a == nullHandle || b == nullHandle || a == b {
                t.Fatalf("invalid simultaneous copies %q", text)
            }

            handles = append(handles, pair{a, b})
        }

        if strings.HasPrefix(text, "Pels ") {
            var origin, other, x, y int

            _, err := fmt.Sscanf(text, "Pels %d / %d at %d,%d", &origin, &other, &x, &y)

            if err == nil && origin != other && x >= 0 && y >= 0 {
                contrasts++
            }
        }
    }

    //the expected readings are independent of the drawing implementation
    for _, name := range []string{"SBMP_CHECKBOXES", "SBMP_TREEPLUS", "SBMP_TREEMINUS", "SBMP_COMBODOWN"} {
        if counts[name] != 1 {
            t.Fatalf("missing or repeated bitmap row %q", name)
        }
    }

    for _, copyName := range []string{"A ", "B "} {
        if counts[copyName + "52x39 1x4"] != 1 || counts[copyName + "16x16 1x1"] != signs ||
            counts[copyName + "8x8 1x1"] != 1 {
            t.Fatalf("wrong size or depth for copy %s in %v", copyName, counts)
        }
    }

    if len(handles) != resources || counts["Delete A=1 Delete B=1"] != resources ||
        counts["Draw 1/1/1/1/1"] < monochrome || contrasts < monochrome ||
        counts["Both colors 0 draw=1"] != 1 {
        t.Fatalf("incomplete PMSBMP results %v", counts)
    }

    return handles
}

// TestSystemBitmapProbe runs the private PMSBMP.EXE comparison guest and
// presses its Refresh button. No OS/2 bitmap pixels leave the guest.
func TestSystemBitmapProbe(t *testing.T) {
    m := runControlSample(t, "PMANYWHERE_TEST_PMSBMP")
    before := bitmapProbeReadings(t, m)

    clickTrace(t, m, "Refresh")

    if slices.Equal(bitmapProbeReadings(t, m), before) {
        t.Fatal("Refresh did not issue a new group of system bitmap requests")
    }
}
