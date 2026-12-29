package pm

import "testing"

// TestScrollPress checks both control-press and direct-click dispatch on
// a horizontal scrollbar with a distinct owner. Crossing the shaft before
// release must cancel the original arrow without activating the other one.
func TestScrollPress(t *testing.T) {
    const (
        id       = 0xd811 // Arbitrary guest control ID with the high bit set.
        left     = 7      // Logical PM pels.
        top      = 13
        width    = 166
        height   = 16
        first    = 0 // Inclusive PM scrollbar range.
        last     = 60
        middle   = (first + last) / 2
        messages = 2 // One action and SB_ENDSCROLL per completed click.
    )

    m := newCallbackMachine(t, nil)
    m.process.mainSuspended = true
    parent, owner := m.clientHWND, m.frameHWND
    bottom := m.sizes[parent][1] - top - height
    handle := m.winCreateWindow(params{
        parent, systemClassPrefix | wcScrollbar, nullPointer, wsVisible,
        left, bottom, width, height, owner, hwndTop, id,
    })

    m.send(handle, sbmSetScrollbar, middle, first | last << wordBits)

    m.queue = nil
    x, y := left + width - height / 2, top + height / 2
    opposite := left + height / 2

    if !m.PressButton(x, y) || m.wheelBar(true).bar.pressed != scrollLineDown ||
        !m.TrackButton(opposite, y) || m.wheelBar(true).bar.pressed != noScrollCommand {
        t.Fatal("arrow bevel did not follow the original part")
    }

    if err := m.Click(opposite, y); err != nil || len(m.queue) != 0 {
        t.Fatal("release on the opposite arrow posted a command", err, m.queue)
    }

    check := func(code int, err error) {
        t.Helper()

        want := event{owner, wmHScroll, id, code << wordBits}
        end := event{owner, wmHScroll, id, scrollEnd << wordBits}

        if err != nil || len(m.queue) != messages || m.queue[0].event != want || m.queue[1].event != end {
            t.Fatal("unexpected scroll notification or owner", err, m.queue)
        }

        m.queue = nil
    }

    m.PressButton(x, y)
    check(scrollLineDown, m.Click(x, y))
    check(scrollLineUp, m.Click(opposite, y))

    const initialMessage = 1 // Only the arrow command precedes a captured release.

    if err := m.BeginDrag(x, y, noModifiers); err != nil || len(m.queue) != initialMessage {
        t.Fatal("captured arrow did not act on button down", err, m.queue)
    }

    check(scrollLineDown, m.DragTo(x, y, true))

    m.Disabled[parent] = true

    if m.PressButton(x, y) {
        t.Fatal("a disabled parent left the arrow active")
    }

    if err := m.Click(x, y); err != nil || len(m.queue) != 0 {
        t.Fatal("release reached a disabled scrollbar", err, m.queue)
    }

    if err := m.Click(x, y); err != nil || len(m.queue) != 0 {
        t.Fatal("direct click reached a disabled scrollbar", err, m.queue)
    }
}
