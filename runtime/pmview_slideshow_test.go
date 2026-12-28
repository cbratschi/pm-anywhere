package pm

import (
    "image"
    "slices"
    "strings"
    "testing"
    "time"
)

// showButtonY and the button centers locate the trial's four controller buttons
// in logical client pixels. The advance interval is PMView's factory setting.
const (
    showButtonY = 20
    showStopX   = 183
    showPauseX  = 238
    showPlayX   = 294
    showAdvance = 5 * time.Second
)

// pmViewAllFiles applies a context command to the two real bitmap files.
func pmViewAllFiles(t *testing.T, m *Machine, command int) {
    t.Helper()

    selectPMViewJulia(t, m, noModifiers)
    pmViewStep(t, m.Key('/', noVirtualKey, kcCtrl))
    pmViewStep(t, m.ContextAt(pmViewJuliaX, pmViewJuliaY))
    pmViewStep(t, m.Command(command))
}

// startPMViewShow asks the guest to attach icons if requested and opens
// the slideshow in its existing main frame. Only the controller floats.
func startPMViewShow(t *testing.T, icons bool) (*Machine, int) {
    t.Helper()

    m := openPMViewPair(t)
    frame := m.FrameHandle()
    bar := m.MenuHandle()

    if icons {
        pmViewAllFiles(t, m, pmViewCreateIcons)
        pmViewStep(t, m.Command(pmViewRefresh))

        for _, path := range []string{"C:\\JULIA.BMP", "C:\\SPIRAL.BMP"} {
            records, bad := unpackAttributes(m.Drive.ea[path], false)

            if bad != eaValid || !slices.ContainsFunc(records, func(entry fileAttribute) bool {
                return entry.key() == ".ICON" && len(entry.value) != 0
            }) {
                t.Fatalf("missing attached thumbnail on %s", path)
            }
        }
    }

    pmViewAllFiles(t, m, pmViewOpenShow)

    tool := m.FloatingWindow()

    if m.Modal() || m.FrameHandle() != frame || m.MenuHandle() == bar ||
        tool == nil || !strings.Contains(m.Title(), ".SHW") ||
        m.clientHWND != m.children[pair{m.frameHWND, fidClient}] {
        t.Fatalf("stale file dialog or document after opening slideshow: %q", m.Title())
    }

    headings := []string{"~File", "~View", "~Help"}

    if len(m.Menu) != len(headings) {
        t.Fatalf("slideshow did not replace the image action bar: %v", m.Menu)
    }

    for i, heading := range headings {
        if m.Menu[i].Label != heading || len(m.Menu[i].Children) == 0 {
            t.Fatalf("missing slideshow menu %s", heading)
        }
    }

    return m, tool.Handle
}

// showButton clicks a controller button with press and release feedback.
func showButton(t *testing.T, m *Machine, handle, x int) {
    t.Helper()

    if _, err := m.PressToolControl(handle, x, showButtonY); err != nil {
        t.Fatal(err)
    }

    pmViewStep(t, m.ClickTool(handle, x, showButtonY))
}

// showGlyphs samples the black ink at the center of each controller
// button. Comparing shapes catches swapped glyphs as well as lost images.
func showGlyphs(t *testing.T, tool *ToolWindow) []bool {
    t.Helper()

    const (
        reverseX = 129 // Rev precedes Stop in the controller.
        radius   = 8   // Interior of the glyph, excluding all button edges.
        centerY  = 22
    )

    if tool == nil {
        t.Fatal("slideshow controller disappeared")
    }

    frame := tool.Image(logicalDPI)

    var result []bool

    for _, x := range []int{reverseX, showStopX, showPauseX, showPlayX} {
        start := len(result)

        for y := centerY - radius; y < centerY + radius; y++ {
            for col := x - radius; col < x + radius; col++ {
                pixel := frame.RGBAAt(col, y)
                result = append(result, pixel.R | pixel.G | pixel.B == 0 && pixel.A != 0)
            }
        }

        if !slices.Contains(result[start:], true) || !slices.Contains(result[start:], false) {
            t.Fatalf("missing or solid controller glyph at x=%d", x)
        }
    }

    return result
}

// showPosition checks the real slider's two adjacent buttons and the
// rectangular grip, then returns the guest's zero-based preload index.
func showPosition(t *testing.T, m *Machine, handle int) int {
    t.Helper()

    items := m.frameItems(handle)

    m.locateItems(handle, items)

    for _, item := range items {
        if item.Class != wcSlider {
            continue
        }

        layout := m.layoutSlider(item)

        if layout.arm.Dy() <= layout.arm.Dx() || layout.decrease.Empty() ||
            layout.decrease.Max.X != layout.increase.Min.X || layout.increase.Max.X > layout.shaft.Min.X {
            t.Fatalf("wrong controller slider: %+v", layout)
        }

        return m.values[pair{item.Handle, sliderArmPos}]
    }

    t.Fatal("missing position slider")

    return 0
}

// TestPMViewPreload checks a real attached thumbnail and accelerated
// playback. Only the guest's slide deadline is made due, without sleeping
// through the full interval or synthesizing a guest command.
func TestPMViewPreload(t *testing.T) {
    const (
        firstSlide  = 0
        secondSlide = 1
        outside     = -1 // Release outside the controller client.
    )

    m, handle := startPMViewShow(t, true)
    before := showGlyphs(t, m.FloatingWindow())

    if _, err := m.PressToolControl(handle, showPlayX, showButtonY); err != nil {
        t.Fatal(err)
    }

    pmViewStep(t, m.ClickTool(handle, outside, outside))

    if m.trackingButton || m.pressed != nullHandle || m.Drawing != nil {
        t.Fatal("canceling Play started playback or retained the pressed control")
    }

    showButton(t, m, handle, showPlayX)

    tool := m.FloatingWindow()

    if !slices.Equal(showGlyphs(t, tool), before) || m.Drawing == nil ||
        showPosition(t, m, handle) != secondSlide || m.WakeDelay() <= noWake {
        t.Fatal("Play lost a button, the main image, the playback timer or the preload position")
    }

    //the two sample fractals both have saturated pixels inside the preview
    preview := image.Rect(14, 28, 90, 73)
    frame := tool.Image(logicalDPI)
    colored := false

    for y := preview.Min.Y; y < preview.Max.Y && !colored; y++ {
        for x := preview.Min.X; x < preview.Max.X; x++ {
            c := frame.RGBAAt(x, y)

            if c.R != c.G || c.G != c.B {
                colored = true

                break
            }
        }
    }

    if !colored {
        t.Fatal("attached icon did not reach the controller preview")
    }

    for key, timer := range m.objectTimers {
        if timer.interval == showAdvance {
            timer.next = time.Now().Add(-showAdvance)
            m.objectTimers[key] = timer

            break
        }
    }

    pmViewStep(t, m.Run())

    if showPosition(t, m, handle) != firstSlide ||
        !slices.Equal(showGlyphs(t, m.FloatingWindow()), before) {
        t.Fatal("advancing to the second image left stale controls")
    }

    showButton(t, m, handle, showPauseX)

    for _, timer := range m.objectTimers {
        if timer.interval == showAdvance {
            t.Fatal("Pause did not cancel the slide advance timer")
        }
    }

    showButton(t, m, handle, showStopX)

    if !slices.Equal(showGlyphs(t, m.FloatingWindow()), before) || m.WakeDelay() != noWake {
        t.Fatal("Stop lost a button or left a timer active")
    }
}

// TestPMViewControllerClose exercises the first click after closing the
// controller. A borderless image client has no file pane or status bar.
func TestPMViewControllerClose(t *testing.T) {
    for _, phase := range []string{"ready", "playing", "paused", "stopped", "escaped"} {
        t.Run(phase, func(t *testing.T) {
            checkPMViewControllerClose(t, phase)
        })
    }
}

// checkPMViewControllerClose checks interaction with the main image after
// dismissing the controller from the specified playback phase.
func checkPMViewControllerClose(t *testing.T, phase string) {
    t.Helper()

    const (
        imageX = 230 // Inside the main picture, away from the controller.
        imageY = 100
    )

    m, handle := startPMViewShow(t, false)

    if phase != "ready" {
        showButton(t, m, handle, showPlayX)
    }

    switch phase {
        case "paused":
            showButton(t, m, handle, showPauseX)

        case "stopped":
            showButton(t, m, handle, showStopX)

        case "escaped":
            pmViewStep(t, m.Key(noCharacter, vkEsc, noModifiers))
    }

    pmViewStep(t, m.CloseTool(handle))
    pmViewStep(t, m.CloseTool(handle))

    if m.FloatingWindow() != nil || m.Stopped() || m.Modal() || m.Context != nil {
        t.Fatal("controller close left the application unavailable")
    }

    pmViewStep(t, m.Click(imageX, imageY))

    if m.FullScreen() {
        pmViewStep(t, m.Key(noCharacter, vkEsc, noModifiers))
    }

    pmViewStep(t, m.Command(pmViewFileOpen))

    if !m.Modal() || m.Title() != "File Open" {
        t.Fatal("main window did not accept File Open after the controller closed")
    }
}
