package pm

import (
    "fmt"
    "image"
    "strings"
    "testing"
)

// stackProbeA and the other fixture IDs match the WC_BUTTON children in
// PMSTACK.PAS. Radio reports BN_CLICKED separately from the five commands.
const (
    stackProbeA = 111 + iota
    stackProbeB
    stackProbeC
    stackProbeD
    stackProbeE
    stackProbeRadio
)

// stackReading holds only visible guest labels. The Pascal owners update
// their counts from real notifications and read both sibling lists from PM.
type stackReading struct {
    order, last    string
    total          int
    counts         [stackProbeRadio - stackProbeA]int
    checks, clicks int
    labels         map[int]bool
}

// readStack reads the sample after an interaction, including its two
// QW_TOP and QW_NEXT pairs and the actual receiver of the last command.
func readStack(t *testing.T, m *Machine) stackReading {
    t.Helper()

    v := m.Canvas()

    if v == nil || m.Busy() {
        t.Fatal("no idle PMSTACK client")
    }

    const (
        orderLine   = 301 // IdOrder through IdRadioCount in PMSTACK.PAS.
        commandLine = 302
        lastLine    = 303
        radioLine   = 304
    )

    s := stackReading{labels: make(map[int]bool)}

    for _, run := range v.Runs {
        id := m.windowID(run.Window)
        text := strings.Join(strings.Fields(run.Text), " ")

        s.labels[id] = true

        switch id {
            case orderLine:
                s.order = text

            case commandLine:
                _, err := fmt.Sscanf(
                    text,
                    "WM_COMMAND total %d A %d B %d C %d D %d E %d",
                    &s.total,
                    &s.counts[0],
                    &s.counts[1],
                    &s.counts[2],
                    &s.counts[3],
                    &s.counts[4],
                )

                if err != nil {
                    t.Fatalf("invalid PMSTACK counts %q", text)
                }

            case lastLine:
                s.last = text

            case radioLine:
                _, err := fmt.Sscanf(text, "WM_CONTROL Radio BN_CLICKED %d checked %d", &s.clicks, &s.checks)

                if err != nil {
                    t.Fatalf("invalid PMSTACK radio report %q", text)
                }
        }
    }

    if s.order == "" || s.last == "" || !s.labels[commandLine] ||
        !s.labels[radioLine] || !s.labels[stackProbeE] {
        t.Fatalf("missing PMSTACK labels %+v", s)
    }

    return s
}

// stackInput verifies both press tracking and the final owner notification.
// A null handle means no control can accept this point. Space uses the same
// focus left by the preceding pointer click and never posts a test command.
func stackInput(t *testing.T, m *Machine, point image.Point, target int, keyboard bool) {
    t.Helper()

    before := readStack(t, m)
    pointer := pmTrue

    if keyboard {
        pointer = pmFalse

        if err := m.Key(noCharacter, vkSpace, noModifiers); err != nil {
            t.Fatal(err)
        }
    } else {
        y := m.Canvas().Height - 1 - point.Y

        if _, err := m.PressControl(point.X, y, noModifiers); err != nil {
            t.Fatal(err)
        }

        pressed := target

        if target == stackProbeRadio {
            pressed = nullHandle
        }

        if got := m.windowID(m.pressed); got != pressed {
            t.Fatalf("PMSTACK press at %v highlighted %d, expected %d", point, got, pressed)
        }

        if err := m.Click(point.X, y); err != nil {
            t.Fatal(err)
        }
    }

    after := readStack(t, m)
    want := before

    switch target {
        case nullHandle:
            //a covered or disabled button must not activate the button behind it

        case stackProbeRadio:
            want.clicks++

            want.checks = checked

        default:
            const (
                pairOwner   = 101 // IdPair owns both A and B.
                copperOwner = 103 // Lower panels own C and D separately.
                denimOwner  = 104
                edgeOwner   = 105 // IdEdge owns E.
            )

            owners := [...]int{pairOwner, pairOwner, copperOwner, denimOwner, edgeOwner}
            index := target - stackProbeA

            want.total++
            want.counts[index]++

            want.last = fmt.Sprintf(
                "Last command owner %d id %d source %d pointer %d",
                owners[index],
                target,
                cmdSrcPushButton,
                pointer,
            )
    }

    if after.counts != want.counts || after.total != want.total || after.last != want.last ||
        after.clicks != want.clicks || after.checks != want.checks {
        t.Fatalf("PMSTACK input at %v for %d expected %+v, got %+v", point, target, want, after)
    }
}

// checkStackClip checks that E retains its original caption origin. Its left
// edge and some of the six plus signs fall in a gap outside its parent.
func checkStackClip(t *testing.T, m *Machine) {
    t.Helper()

    const (
        left     = 456 // EdgeX in the 612-pel client.
        gapStart = 352 // Right of A/B and left of E's unclipped edge.
        gapLow   = 284 // Include both horizontal bevels around E.
        gapHigh  = 335
        zoom     = logicalDPI * 3 / 2 // 150% display scale.
    )

    v := m.Canvas()
    partial := false

    for _, run := range v.Runs {
        if m.windowID(run.Window) == stackProbeE && strings.HasPrefix(run.Text, "++++++") &&
            run.Left() < left && run.Left() + run.clip.Min.X == left {
            partial = true
        }
    }

    if !partial {
        t.Fatal("PMSTACK lost the original origin of E's clipped caption")
    }

    for _, dpi := range []int{logicalDPI, zoom} {
        layer := image.NewRGBA(v.deviceClient(dpi))
        gap := scaledImage(gapStart, v.Height - gapHigh, left - gapStart, gapHigh - gapLow, dpi)

        v.PaintAtDPI(layer, dpi)

        clear := layer.RGBAAt(gap.Min.X, gap.Min.Y)

        for y := gap.Min.Y; y < gap.Max.Y; y++ {
            for x := gap.Min.X; x < gap.Max.X; x++ {
                if layer.RGBAAt(x, y) != clear {
                    t.Fatalf("PMSTACK painted outside E's parent at (%d,%d), DPI %d", x, y, dpi)
                }
            }
        }
    }
}

// checkStackPanel compares the exposed margin, caption, press target and
// button owner at the same PM points before and after a parent reorder.
func checkStackPanel(t *testing.T, m *Machine, front int) {
    t.Helper()

    s := readStack(t, m)
    c := front == stackProbeC
    order := "panels D C"
    margin := image.Pt(108, 214) // D panel over C, left of D's button.
    fill := pmColor(clrDarkBlue)
    radioTarget := stackProbeD

    if c {
        const darkGreen = 0x008000 // CLR_DARKGREEN in the default PM palette.

        order = "panels C D"
        margin = image.Pt(204, 196) // C panel over D, between C and its radio.
        fill = darkGreen
        radioTarget = stackProbeRadio
    }

    if !strings.Contains(s.order, order) || s.labels[stackProbeC] != c ||
        s.labels[stackProbeRadio] != c || s.labels[stackProbeD] == c {
        t.Fatalf("wrong visible labels for %s in %+v", order, s)
    }

    layer := m.Canvas().ControlLayer(logicalDPI)

    if layer == nil || paneProbeColor(layer, margin) != fill {
        t.Fatalf("missing panel fill at %v for %s", margin, order)
    }

    stackInput(t, m, margin, nullHandle, false)
    stackInput(t, m, image.Pt(175, 214), front, false)
    stackInput(t, m, image.Pt(135, 176), radioTarget, false)
}

// TestStackProbe runs the PMSTACK guest through public host input.
// Set PMANYWHERE_TEST_PMSTACK to the same executable used on eCS.
// Points below use the lower-left client coordinates in PMSTACK.TXT.
func TestStackProbe(t *testing.T) {
    m := runControlSample(t, "PMANYWHERE_TEST_PMSTACK")

    if m.Title() != "PM Stack Probe 1.0" {
        t.Fatalf("unexpected PMSTACK title %q", m.Title())
    }

    overlap := image.Pt(176, 312)
    right := image.Pt(288, 312)
    steps := []struct {
        action string
        front  int
    }{{
        action: "A top",
        front:  stackProbeA,
    }, {
        action: "A low",
        front:  stackProbeB,
    }, {
        action: "B low",
        front:  stackProbeA,
    }, {
        action: "B top",
        front:  stackProbeB,
    }}

    for _, step := range steps {
        clickTrace(t, m, step.action)

        s := readStack(t, m)
        order := "pair B A"
        a := step.front == stackProbeA

        if a {
            order = "pair A B"
        }

        if !strings.Contains(s.order, order) || s.labels[stackProbeA] != a || s.labels[stackProbeB] == a {
            t.Fatalf("unexpected PMSTACK overlap after %s in %+v", step.action, s)
        }

        stackInput(t, m, overlap, step.front, false)
    }

    stackInput(t, m, overlap, stackProbeB, true)
    stackInput(t, m, image.Pt(56, 312), stackProbeA, false)
    stackInput(t, m, right, stackProbeB, false)
    clickTrace(t, m, "Block")

    if s := readStack(t, m); !strings.HasSuffix(s.order, "enabled A B 1 0") || !s.labels[stackProbeB] {
        t.Fatalf("disabled button vanished or stayed active in %+v", s)
    }

    stackInput(t, m, overlap, nullHandle, false)
    clickTrace(t, m, "Enable")
    clickTrace(t, m, "Align")
    stackInput(t, m, right, nullHandle, false)
    stackInput(t, m, overlap, stackProbeB, false)
    clickTrace(t, m, "B low")
    stackInput(t, m, overlap, stackProbeA, false)
    clickTrace(t, m, "Block")
    stackInput(t, m, overlap, nullHandle, false)
    clickTrace(t, m, "Enable")
    clickTrace(t, m, "Align")

    stackInput(t, m, image.Pt(408, 312), nullHandle, false)
    stackInput(t, m, image.Pt(510, 312), stackProbeE, false)
    checkStackClip(t, m)

    //PMApp created D last at HWND_TOP, then Panels moves the lower panel up
    checkStackPanel(t, m, stackProbeD)
    clickTrace(t, m, "Panels")
    checkStackPanel(t, m, stackProbeC)
    clickTrace(t, m, "Panels")
    checkStackPanel(t, m, stackProbeD)
    clickTrace(t, m, "Clear")

    const cleared = 0 // Clear preserves the radio selection and the new orders.

    if s := readStack(t, m); s.total != cleared || s.clicks != cleared ||
        s.checks != checked || s.last != "Last command none" {
        t.Fatalf("PMSTACK Clear changed the radio or kept old counts in %+v", s)
    }

    clickTrace(t, m, "Close")
}
