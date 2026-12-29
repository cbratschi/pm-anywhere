package pm

import (
    "image"
    "maps"
    "slices"
    "strings"
    "testing"
    "time"
)

// showButtonY and the button centers locate the trial's four controller buttons
// in logical client pixels. The trial starts separate timers to animate the
// Play button and advance the slide at the factory interval.
const (
    showButtonY = 20
    showStopX   = 183
    showPauseX  = 238
    showPlayX   = 294
    showAnimate = 250 * time.Millisecond
    showAdvance = 5 * time.Second
)

// pmViewAllFiles applies a context command to the two real bitmap files.
// It returns the timers already running in File Open before the command.
func pmViewAllFiles(t *testing.T, m *Machine, command int) map[pair]windowTimer {
    t.Helper()

    selectPMViewJulia(t, m, noModifiers)
    pmViewStep(t, m.Key('/', noVirtualKey, kcCtrl))
    pmViewStep(t, m.ContextAt(pmViewJuliaX, pmViewJuliaY))

    pending := maps.Clone(m.windowTimers)

    finishPMViewStep(t, m, m.Command(command))

    return pending
}

// finishPMViewHover lets the trial cancel its thumbnail hover timer after
// leaving File Open. Advance each unchanged deadline once. Timers created
// or restarted by the slideshow keep their real deadlines.
func finishPMViewHover(t *testing.T, m *Machine, pending map[pair]windowTimer) {
    t.Helper()

    for key, timer := range pending {
        if m.windowTimers[key] != timer {
            continue
        }

        timer.next = time.Now()
        m.windowTimers[key] = timer

        finishPMViewStep(t, m, m.Run())

        if _, running := m.windowTimers[key]; running {
            t.Fatalf("File Open hover timer %v survived its callback after closing", key)
        }
    }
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
        finishPMViewStep(t, m, m.Command(pmViewRefresh))

        for _, path := range []string{"C:\\JULIA.BMP", "C:\\SPIRAL.BMP"} {
            records, bad := unpackAttributes(m.Drive.ea[path], false)

            if bad != eaValid || !slices.ContainsFunc(records, func(entry fileAttribute) bool {
                return entry.key() == ".ICON" && len(entry.value) != 0
            }) {
                t.Fatalf("missing attached thumbnail on %s", path)
            }
        }
    }

    pending := pmViewAllFiles(t, m, pmViewOpenShow)

    finishPMViewHover(t, m, pending)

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

    finishPMViewStep(t, m, m.ClickTool(handle, x, showButtonY))
}

// showGlyphRadius measures the sampled square from each glyph's center,
// excluding the controller's frame and button bevels.
const showGlyphRadius = 8

// showGlyphs samples the black ink at the center of each controller
// button. Comparing shapes catches swapped glyphs as well as lost images.
func showGlyphs(t *testing.T, tool *ToolWindow) []bool {
    t.Helper()

    const (
        reverseX = 129 // Rev precedes Stop in the controller.
        centerY  = 22
    )

    if tool == nil {
        t.Fatal("slideshow controller disappeared")
    }

    frame := tool.Image(logicalDPI)

    var result []bool

    for _, x := range []int{reverseX, showStopX, showPauseX, showPlayX} {
        start := len(result)

        for y := centerY - showGlyphRadius; y < centerY + showGlyphRadius; y++ {
            for col := x - showGlyphRadius; col < x + showGlyphRadius; col++ {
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

// playingGlyphs checks the three stationary buttons and every pel of the
// animated Play glyph. Slower hosts may finish the first image several
// animation frames later. The returned sample can be checked for motion.
func playingGlyphs(t *testing.T, tool *ToolWindow, idle []bool) []bool {
    t.Helper()

    const (
        side = 2 * showGlyphRadius
        span = 15 // The trial wraps the triangle within the first 15 columns.
    )

    actual := showGlyphs(t, tool)
    expected := slices.Clone(idle)
    play := len(idle) - side * side

    //the five horizontal offsets were measured over full cycles of the original trial
    for _, offset := range [...]int{0, 4, 6, 9, 11} {
        for row := play; row < len(idle); row += side {
            for x := range span {
                expected[row + (x + offset) % span] = idle[row + x]
            }
        }

        if slices.Equal(actual, expected) {
            return actual
        }
    }

    t.Fatal("playback changed a stationary glyph or corrupted the moving Play triangle")

    return nil
}

// fireShowTimer makes one existing guest timer due and drains its callbacks.
// The animation and slide timers keep their own handles and intervals.
func fireShowTimer(t *testing.T, m *Machine, interval time.Duration) {
    t.Helper()

    for key, timer := range m.windowTimers {
        if timer.interval != interval {
            continue
        }

        timer.next = time.Now().Add(-interval)
        m.windowTimers[key] = timer

        finishPMViewStep(t, m, m.Run())

        return
    }

    t.Fatalf("missing controller timer with interval %v", interval)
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
// playback. Once File Open is idle, exercise the animation and slide
// deadlines separately without sleeping or synthesizing a command.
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

    if m.trackingButton || m.pressed != nullHandle || m.Drawing != nil || m.WakeDelay() != noWake {
        t.Fatal("canceling Play started playback or retained the pressed control")
    }

    showButton(t, m, handle, showPlayX)

    tool := m.FloatingWindow()
    playing := playingGlyphs(t, tool, before)

    if m.Drawing == nil || showPosition(t, m, handle) != secondSlide || m.WakeDelay() <= noWake {
        t.Fatal("Play lost the main image, the playback timer or the preload position")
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

    fireShowTimer(t, m, showAnimate)

    if slices.Equal(playingGlyphs(t, m.FloatingWindow(), before), playing) ||
        showPosition(t, m, handle) != secondSlide {
        t.Fatal("the Play animation stalled or changed the slide")
    }

    fireShowTimer(t, m, showAdvance)
    playingGlyphs(t, m.FloatingWindow(), before)

    if showPosition(t, m, handle) != firstSlide {
        t.Fatal("advancing to the second image left a stale slider position")
    }

    showButton(t, m, handle, showPauseX)

    for _, timer := range m.windowTimers {
        if timer.interval == showAdvance {
            t.Fatal("Pause did not cancel the slide advance timer")
        }
    }

    showButton(t, m, handle, showStopX)

    if !slices.Equal(showGlyphs(t, m.FloatingWindow()), before) {
        t.Fatal("Stop changed the controller button glyphs")
    }

    if delay := m.WakeDelay(); delay != noWake {
        t.Fatalf("Stop left a wakeup in %d ms with timers %v", delay, m.windowTimers)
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

    finishPMViewStep(t, m, m.Command(pmViewFileOpen))

    if !m.Modal() || m.Title() != "File Open" {
        t.Fatal("main window did not accept File Open after the controller closed")
    }
}
