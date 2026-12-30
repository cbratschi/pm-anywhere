package pm

import (
    "fmt"
    "image"
    "strings"
    "testing"
)

// TestEraseProbe compares the original Pascal caller's GpiQueryPel readouts
// with the repainted client. Set PMANYWHERE_TEST_PMERASE to PMERASE.EXE.
func TestEraseProbe(t *testing.T) {
    const (
        heading   = 111       // PMERASE.PAS IdHeading.
        plateID   = 114       // Child window that draws the paired stripes.
        controls  = 115       // Drawing controls and covered pel result.
        values    = 129       // First value in the right panel.
        cellStep  = 2         // A caption and a value for each sample.
        panelStep = 292       // Distance between panel origins in logical pels.
        middle    = 65        // PM y coordinate in the center of the red stripe.
        white     = 0xffffff  // Default table entry CLR_WHITE.
        indexed   = "2 0 2 0" // CLR_RED and CLR_WHITE in alternating columns.
        unchanged = "2 2 2 2"
        firstRun  = 0 // Reset restores the initial plate.
    )

    m := runControlSample(t, "PMANYWHERE_TEST_PMERASE")
    plate := m.children[pair{m.clientHWND, plateID}]

    if plate == nullHandle {
        t.Fatal("missing PMERASE comparison window")
    }

    //the second sample is in the ring and the fourth also receives the retained box
    trials := []struct {
        action, operation, readings string
        ring, box                   int
    }{
        {"", "Reset", unchanged, bitmapTestRed, bitmapTestRed},
        {"Erase", "GpiErase", indexed, white, white},
        {"RGB", "GpiErase RGB", "FF0000 000000 FF0000 000000", bitmapTestBlack, bitmapTestBlack},
        {"Replay", "GpiDrawSegment", "2 0 2 4", white, bitmapTestGreen},
        {"Repeat", "GpiDrawSegment", "2 0 2 4", white, bitmapTestGreen},
        {"Window", "WinGetPS GpiErase", indexed, white, white},
        {"Paint", "WinBeginPaint GpiErase", indexed, white, white},
        {"Reset", "Reset", unchanged, bitmapTestRed, bitmapTestRed},
    }

    for count, trial := range trials {
        if trial.action != "" {
            clickTrace(t, m, trial.action)
        }

        m.invalidateAll(plate)

        if err := m.Run(); err != nil {
            t.Fatal(err)
        }

        view := m.Canvas()

        if view == nil || m.Busy() || m.Modal() || m.Stopped() {
            t.Fatalf("no idle PMERASE client after %q", trial.action)
        }

        labels := make(map[int]string)

        for _, run := range view.Runs {
            labels[m.windowID(run.Window)] = strings.Join(strings.Fields(run.Text), " ")
        }

        if trial.operation == "Reset" {
            count = firstRun
        }

        title := fmt.Sprintf("GP13 Run %d %s", count, trial.operation)

        if count != firstRun {
            title += " Result 1 PM error 00000000"
        }

        if !strings.HasPrefix(labels[heading], title) {
            t.Fatalf("expected %q after %q, got %q", title, trial.action, labels[heading])
        }

        if trial.action == "Window" || trial.action == "Paint" {
            if !strings.Contains(labels[controls], "Child -1 / 000220EF") {
                t.Fatalf("%s read through a visible child, got %q", trial.action, labels[controls])
            }
        }

        pixels := image.NewRGBA(view.deviceClient(logicalDPI))
        origin := m.origins[plate]
        y := view.Height - origin[1] - 1 - middle
        expected := [...]int{bitmapTestRed, trial.ring, bitmapTestRed, trial.box}
        readings := strings.Fields(trial.readings)

        view.PaintAtDPI(pixels, logicalDPI)

        //sample Edge, Ring, Island and Box at PMERASE.PAS SampleX positions
        for i, offset := range [...]int{9, 32, 138, 244} {
            x := origin[0] + offset
            before := packedRGB(pixels.At(x, y))
            after := packedRGB(pixels.At(x + panelStep, y))
            value := labels[values + cellStep * i]

            if before != bitmapTestRed || after != expected[i] || value != readings[i] {
                t.Fatalf("%s sample %d got %06X to %06X and GpiQueryPel %q", title, i, before, after, value)
            }
        }
    }

    clickTrace(t, m, "Close")

    if !m.Stopped() || m.ExitCode != rcOK {
        t.Fatalf("PMERASE did not exit cleanly, code %d", m.ExitCode)
    }
}
