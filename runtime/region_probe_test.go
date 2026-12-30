package pm

import (
    "image"
    "strings"
    "testing"
)

// TestRegionProbe runs the PMRGN Pascal caller through the real PMGPI
// imports. Set PMANYWHERE_TEST_PMRGN to the compiled private PMRGN.EXE.
func TestRegionProbe(t *testing.T) {
    const (
        plotID     = 110 // PMRGN.PAS IdPlot owns the retained memory bitmap.
        plotWidth  = 216 // PictureW and PictureH in logical pels.
        plotHeight = 144
        solid      = "16,32 to 144,128"
        moved      = "64,16 to 192,112"
        solidWorld = "16,32 to 143,127" // Last included world pel under the identity transform.
        movedWorld = "64,16 to 191,111"
    )

    m := runControlSample(t, "PMANYWHERE_TEST_PMRGN")
    plot := m.children[pair{m.clientHWND, plotID}]

    if plot == nullHandle || m.sizes[plot] != (pair{plotWidth, plotHeight}) {
        t.Fatalf("missing or mis-sized PMRGN bitmap %v", m.sizes[plot])
    }

    //the inclusive world cut ends at 111,103. Its device hole is open
    //at 112,104. Repeating Offset must start with a fresh clip
    outer := image.Rect(16, 32, 144, 128)
    hole := image.Rect(48, 56, 112, 104)
    shift := image.Pt(48, -16)
    movedOuter, movedHole := outer.Add(shift), hole.Add(shift)
    trials := []struct {
        action, stage, box, world, equal, points, rectangles string
        bounds, cut                                          image.Rectangle
    }{
        {"", "Solid Run 1", "2 " + solid, "2 " + solidWorld, "1", "2 2 2 2 2 1", "Hole 3 Edge 3 Right 3", outer, image.Rectangle{}},
        {"Exclude", "Exclude Run 2", "3 " + solid, "3 " + solidWorld, "2", "2 1 1 1 2 1", "Hole 1 Edge 2 Right 3", outer, hole},
        {"Offset", "Offset Run 3", "3 " + moved, "3 " + movedWorld, "1", "1 1 2 1 1 2", "Hole 2 Edge 1 Right 2", movedOuter, movedHole},
        {"Repeat", "Offset Run 4", "3 " + moved, "3 " + movedWorld, "1", "1 1 2 1 1 2", "Hole 2 Edge 1 Right 2", movedOuter, movedHole},
    }

    for _, trial := range trials {
        if trial.action != "" {
            clickTrace(t, m, trial.action)
        }

        m.invalidateAll(plot)

        if err := m.Run(); err != nil {
            t.Fatal(err)
        }

        view := m.Canvas()

        if view == nil || m.Busy() || m.Modal() || m.Stopped() {
            t.Fatalf("no idle PMRGN client after %q", trial.stage)
        }

        labels := make(map[string]bool)

        for _, run := range view.Runs {
            labels[strings.Join(strings.Fields(run.Text), " ")] = true
        }

        for _, want := range []string{
            "Ring box 3 " + solid + " Equal to strips 2 Equal to solid 1",
            "PtInRegion Lower left 2 Right 1 Top 1 Hole 1 Above hole 2",
            "RectInRegion Left strip 3 Across hole edge 2 Hole 1",
            "GP43 " + trial.stage,
            "Clip box " + trial.world,
            "PtVisible " + trial.points,
            "RectVisible " + trial.rectangles,
            "GP44 Released box " + trial.box + " Equal to ring " + trial.equal + " PM error 00000000",
        } {
            if !labels[want] {
                t.Fatalf("%s missing %q in %v", trial.stage, want, labels)
            }
        }

        checkRegionPlot(t, m, plot, trial.bounds, trial.cut)
    }

    clickTrace(t, m, "Close")

    if !m.Stopped() || m.ExitCode != rcOK {
        t.Fatalf("PMRGN did not exit cleanly, code %d", m.ExitCode)
    }
}

// checkRegionPlot verifies every pel in the guest's bottom-up memory
// bitmap after an exposure, including the two sides of each boundary.
func checkRegionPlot(t *testing.T, m *Machine, plot int, outer, hole image.Rectangle) {
    t.Helper()

    view := m.Canvas()
    pixels := image.NewRGBA(view.deviceClient(logicalDPI))
    origin, size := m.origins[plot], m.sizes[plot]

    view.PaintAtDPI(pixels, logicalDPI)

    for y := range size[1] {
        for x := range size[0] {
            point := image.Pt(x, y)
            want := pmColor(clrWhite)

            if point.In(outer) && !point.In(hole) {
                want = pmColor(clrDarkBlue)
            }

            if got := packedRGB(pixels.At(origin[0] + x, view.Height - origin[1] - 1 - y)); got != want {
                t.Fatalf("bitmap at %v was %06X, want %06X", point, got, want)
            }
        }
    }
}
