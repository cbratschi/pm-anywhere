package pm

import (
    "image"
    "slices"
    "testing"
)

// The front sibling sits off center to expose two unequal wings in PM pels.
// It deliberately shares the back control's command, but has another owner.
const (
    cutLeft    = 12
    cutWidth   = 10
    cutCenter  = cutLeft + cutWidth / 2
    cutMiddle  = clipButtonHeight / 2
    stripStart = 0 // Lower left of the holder.
)

// overlappingToolbar moves a complete face into its second holder. A new
// sibling can cover the middle of that face without resizing either parent.
func overlappingToolbar(t *testing.T, kind int) (*Machine, int, int) {
    t.Helper()

    m, back, _, holder := clippedToolbar(t, kind)

    m.winSetParent(params{back, holder, pmTrue})
    m.winSetWindowPos(params{back, hwndTop, stripStart, stripStart, unusedParam, unusedParam, swpMove})

    front := m.winCreateWindow(params{
        holder, systemClassPrefix | wcButton, nullPointer, wsVisible | bsPushButton,
        cutLeft, stripStart, cutWidth, clipButtonHeight, holder, hwndTop, clipButtonID,
    })

    return m, back, front
}

// TestToolbarSiblingClip checks the projected button against an independent
// PM region query and WinWindowFromPoint at every pel, including both seams.
func TestToolbarSiblingClip(t *testing.T) {
    const (
        both       = 2 // One narrow and one wide push button.
        single     = 1 // The wide button obscures the entire narrow face.
        rightStart = cutLeft + cutWidth
    )

    for _, kind := range []int{bsPushButton, bsUserButton} {
        m, back, front := overlappingToolbar(t, kind)
        holder := m.parents[back]
        region := m.next()
        m.regions[region] = image.Rectangle{}
        want := []image.Rectangle{
            image.Rect(stripStart, stripStart, cutLeft, clipButtonHeight),
            image.Rect(rightStart, stripStart, clipButtonWidth, clipButtonHeight),
        }

        if len(m.Buttons) != both || m.winQueryVisibleRegion(params{back, region}) != regionComplex ||
            !slices.Equal(m.regionParts(region), want) {
            t.Fatal("invalid PM sibling order or region", m.Buttons, m.regionParts(region))
        }

        wide := m.Buttons[0]
        parts := wide.VisibleParts()

        if wide.Handle != back || !wide.Clipped() || !slices.Equal(parts, want) || wide.OwnerDraw && wide.surface == nil {
            t.Fatal("the covered button lost its disjoint region or owner art", wide, parts)
        }

        for y := range wide.H {
            for x := range wide.W {
                target := m.windowAt(holder, image.Pt(x, wide.H - 1 - y), true)

                if wide.contains(image.Pt(x, y)) != (target == back) {
                    t.Fatalf("button hit at (%d,%d) disagrees with PM target %#x", x, y, target)
                }
            }
        }

        parts[0] = image.Rectangle{}

        m.layoutToolbar()

        if m.Buttons[0] != wide || !slices.Equal(wide.VisibleParts(), want) {
            t.Fatal("an unchanged layout replaced or mutated a cached button region")
        }

        start := len(m.queue)

        for _, phase := range []string{"enter", "down", "context"} {
            if err := m.ToolbarPointer(back, phase, cutCenter, cutMiddle); err != nil {
                t.Fatal(err)
            }
        }

        if m.hotWindow == back || len(m.queue) != start {
            t.Fatal("a covered pel received pointer input", queuedEvents(m.queue[start:]))
        }

        m.winSetWindowPos(params{back, hwndTop, unusedParam, unusedParam, unusedParam, unusedParam, swpZOrder})

        if m.winQueryVisibleRegion(params{front, region}) != regionEmpty ||
            len(m.Buttons) != single || m.Buttons[0].Handle != back || m.Buttons[0].Clipped() ||
            m.Buttons[0].surface != wide.surface {
            t.Fatal("raising the back button lost its art or left a hidden sibling", m.Buttons)
        }

        start = len(m.queue)

        if err := m.ToolbarPointer(front, "down", cutCenter - cutLeft, cutMiddle); err != nil || len(m.queue) != start {
            t.Fatal("a stale handle intercepted input after SWP_ZORDER", err)
        }

        m.winSetWindowPos(params{front, hwndTop, unusedParam, unusedParam, unusedParam, unusedParam, swpZOrder})

        if len(m.Buttons) != both || !slices.Equal(m.Buttons[0].VisibleParts(), want) {
            t.Fatal("restacking the front button lost its cutout")
        }

        m.destroyWindow(front)

        if len(m.Buttons) != single || m.Buttons[0].Clipped() {
            t.Fatal("the destroyed sibling left a hole")
        }
    }
}

// sendToolbarPoint sends the local sample to the PM class procedure. The
// test owner remains suspended so notifications can be checked in order.
func sendToolbarPoint(m *Machine, h, msg, x int) {
    point := m.surfacePoint(h, x, cutMiddle)

    m.winDefWindowProc(params{h, msg, point})
}

// TestToolbarRegionPress moves another button beneath a stationary pointer.
// A temporary obstruction retains the original HWND through release without
// pressing the control underneath it or changing its command owner.
func TestToolbarRegionPress(t *testing.T) {
    const (
        exposed      = cutLeft - 1
        pointerClick = cmdSrcPushButton | pmTrue << wordBits
    )

    for _, kind := range []int{bsPushButton, bsUserButton} {
        m, back, front := overlappingToolbar(t, kind)
        owner := m.toolbarHandle()
        start := len(m.queue)

        m.showWindow(front, false)
        sendToolbarPoint(m, back, wmButton1Down, cutCenter)
        m.showWindow(front, true)

        if m.buttonOrigin != back || m.pressed != nullHandle || m.Buttons[0].Highlighted {
            t.Fatal("a newly covered pel remained pressed or broke tracking")
        }

        m.winSetWindowPos(params{front, hwndTop, stripStart, stripStart, unusedParam, unusedParam, swpMove})

        if m.pressed != back || !m.Buttons[0].Highlighted {
            t.Fatal("uncovering the press did not restore the held state")
        }

        sendToolbarPoint(m, back, wmButton1Up, cutCenter)
        m.winSetWindowPos(params{front, hwndTop, cutLeft, stripStart, unusedParam, unusedParam, swpMove})
        sendToolbarPoint(m, back, wmButton1Down, exposed)
        sendToolbarPoint(m, back, wmMouseMove, cutCenter)
        sendToolbarPoint(m, back, wmButton1Up, cutCenter)

        if m.trackingButton || m.pressed != nullHandle || m.buttonOrigin != nullHandle {
            t.Fatal("release over an obstruction retained the previous press")
        }

        events := queuedEvents(m.queue[start:])
        messages := slices.DeleteFunc(events, func(e event) bool { return e[1] == paint })
        expected := event{owner, command, clipButtonID, pointerClick}

        if !slices.Equal(messages, []event{expected}) {
            t.Fatal("only the exposed release should notify the original owner", messages)
        }
    }
}

// TestToolbarCoveredRelease keeps a temporarily covered button attached
// for pointer capture. A hidden holder cancels tracking immediately.
func TestToolbarCoveredRelease(t *testing.T) {
    const single = 1 // Only one visible button after the covered release.

    m, back, front := overlappingToolbar(t, bsPushButton)
    sample := cutCenter - cutLeft

    sendToolbarPoint(m, front, wmButton1Down, sample)
    m.winSetWindowPos(params{back, hwndTop, unusedParam, unusedParam, unusedParam, unusedParam, swpZOrder})

    covered, ok := m.toolbarControl(front)
    parts := covered.VisibleParts()

    if !ok || !m.trackingButton || m.pressed != nullHandle || m.buttonOrigin != front ||
        !covered.Clipped() || parts == nil || len(parts) != 0 {
        t.Fatal("the covered press needs a retained empty region", covered, parts)
    }

    start := len(m.queue)

    if err := m.ToolbarKey(front); err != nil || len(m.queue) != start {
        t.Fatal("a covered control accepted a keyboard action", err)
    }

    sendToolbarPoint(m, front, wmButton1Up, sample)

    if len(m.Buttons) != single || m.Buttons[0].Handle != back || m.trackingButton ||
        m.buttonOrigin != nullHandle || len(m.queue) != start {
        t.Fatal("covered release did not retire the hidden capture", m.Buttons, queuedEvents(m.queue[start:]))
    }

    sendToolbarPoint(m, back, wmButton1Down, cutCenter)
    m.showWindow(m.parents[back], false)
    sendToolbarPoint(m, back, wmButton1Up, cutCenter)

    if m.trackingButton || len(m.Buttons) != 0 || m.buttonOrigin != nullHandle {
        t.Fatal("hiding the holder left a stale grab")
    }

    for _, message := range queuedEvents(m.queue[start:]) {
        if message[1] == command {
            t.Fatal("a hidden button notified its owner", message)
        }
    }
}
