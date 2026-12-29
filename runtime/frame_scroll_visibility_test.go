package pm

import (
    "slices"
    "testing"
)

// TestFrameScrollVisibility compares the styles returned by PM with the
// frame bars exposed for drawing and input on both host surfaces.
func TestFrameScrollVisibility(t *testing.T) {
    const (
        flags = fcfVertScroll | fcfHorzScroll
        last  = 100 // A nonzero range keeps the arrows available.
    )

    m := newAPIMachine(t)
    m.process.mainSuspended = true

    m.words(rasterPage, flags)

    frame := m.winCreateStdWindow(params{hwndDesktop, wsVisible, rasterPage, systemClassPrefix | wcStatic})

    if frame == nullHandle {
        t.Fatal("standard frame creation failed")
    }

    vertical, horizontal := m.verticalControl(), m.horizontalControl()

    for _, h := range []int{vertical, horizontal} {
        style := m.winQueryWindowULong(params{h, qwlStyle})

        if h == nullHandle || style & wsVisible == 0 || (style & sbsVert != 0) != (h == vertical) ||
            m.winIsWindowVisible(params{h}) != pmTrue {
            t.Errorf("incorrect scroll style %#x for %#x", style, h)
        }

        if m.send(h, sbmSetScrollbar, unusedScrollPosition, last << wordBits) != pmTrue {
            t.Fatal("setting a normal range failed")
        }
    }

    side, bottom := m.frameBar(), m.horizontalBar()
    view := m.Canvas()

    if side.length == 0 || bottom.bar.length == 0 || view.ScrollWidth != side.width ||
        !slices.Contains(view.ScrollControls, bottom.bounds) {
        t.Fatal("visible bars were not available")
    }

    if m.winShowWindow(params{vertical, pmFalse}) != pmTrue ||
        m.winShowWindow(params{vertical, pmFalse}) != pmFalse ||
        m.winIsWindowVisible(params{vertical}) != pmFalse || m.Canvas().ScrollWidth != 0 {
        t.Fatal("first hide did not remove the vertical scrollbar")
    }

    if m.winSetWindowPos(params{horizontal, hwndTop, unusedParam, unusedParam, unusedParam, unusedParam, swpHide}) != pmTrue ||
        m.winIsWindowVisible(params{horizontal}) != pmFalse ||
        slices.Contains(m.Canvas().ScrollControls, bottom.bounds) {
        t.Fatal("SWP_HIDE left the bottom scrollbar on screen")
    }

    m.queue = nil

    if handled, err := m.pressScroll(side.left + side.width / 2, side.height - side.arrow / 2, false); err != nil || handled {
        t.Fatal("hidden vertical bar took a click", err)
    }

    x := bottom.bounds.X + bottom.bounds.W - bottom.bar.arrow / 2
    y := bottom.bounds.Y + bottom.bounds.H / 2

    if handled, err := m.pressScroll(x, y, false); err != nil || handled || len(m.queue) != 0 {
        t.Fatal("hidden horizontal bar took a click", err, queuedEvents(m.queue))
    }

    for _, h := range []int{vertical, horizontal} {
        if m.winShowWindow(params{h, pmTrue}) != pmTrue ||
            m.winEnableWindow(params{h, pmFalse}) != pmTrue || m.winIsWindowVisible(params{h}) != pmTrue ||
            m.winEnableWindow(params{h, pmTrue}) != pmTrue || m.winIsWindowVisible(params{h}) != pmTrue {
            t.Fatal("enabling changed scrollbar visibility")
        }
    }

    if m.frameBar() != side || m.horizontalBar() != bottom {
        t.Fatal("showing did not restore both bars with their existing geometry and state")
    }
}

// TestFrameScrollCreation checks WinCreateFrameControls separately. Added
// controls have zero size with WS_VISIBLE off until the application formats
// them. Requesting the same controls again preserves existing windows.
func TestFrameScrollCreation(t *testing.T) {
    const (
        flags = fcfVertScroll | fcfHorzScroll
        data  = rasterPage // Packed FRAMECDATA.
    )

    m := newAPIMachine(t)

    m.words(data, fcfTitleBar)

    frame := m.winCreateStdWindow(params{hwndDesktop, wsVisible, data, systemClassPrefix | wcStatic})

    m.words(data, frameDataSize)
    m.words(data + frameCreateFlags, flags)

    if frame == nullHandle || m.winCreateFrameControls(params{frame, data, nullPointer}) != pmTrue {
        t.Fatal("could not add both bars")
    }

    vertical, horizontal := m.verticalControl(), m.horizontalControl()

    for _, h := range []int{vertical, horizontal} {
        style := m.winQueryWindowULong(params{h, qwlStyle})

        if h == nullHandle || style & wsVisible != 0 || (style & sbsVert != 0) != (h == vertical) ||
            m.winIsWindowVisible(params{h}) != pmFalse || m.sizes[h] != (pair{}) || m.origins[h] != (pair{}) {
            t.Fatal("newly added scrollbar was already formatted", h, style, m.sizes[h], m.origins[h])
        }
    }

    if m.winShowWindow(params{vertical, pmTrue}) != pmTrue ||
        m.winCreateFrameControls(params{frame, data, nullPointer}) != pmTrue ||
        m.verticalControl() != vertical || m.horizontalControl() != horizontal ||
        m.winIsWindowVisible(params{vertical}) != pmTrue || m.winIsWindowVisible(params{horizontal}) != pmFalse {
        t.Fatal("repeated creation changed live scrollbars")
    }
}

// TestFrameScrollDialog prevents an empty WinProcessDlg surface from
// reusing the frame scrollbars in its owner's shared child table.
func TestFrameScrollDialog(t *testing.T) {
    const (
        flags    = fcfVertScroll | fcfHorzScroll
        last     = 100    // Positive travel on both original bars.
        dialogID = 0x3e62 // A program-built frame with no controls.
        extent   = 3 * apiSurfaceExtent
    )

    m := newAPIMachine(t)
    m.process.mainSuspended = true

    m.words(rasterPage, flags)

    frame := m.winCreateStdWindow(params{hwndDesktop, wsVisible, rasterPage, systemClassPrefix | wcStatic})

    for _, h := range []int{m.verticalControl(), m.horizontalControl()} {
        if h == nullHandle || m.send(h, sbmSetScrollbar, unusedScrollPosition, last << wordBits) != pmTrue {
            t.Fatal("missing frame scrollbar")
        }
    }

    side, bottom := m.frameBar(), m.horizontalBar()
    dialog := m.winCreateWindow(params{
        hwndDesktop, systemClassPrefix | wcFrame, nullPointer, wsVisible | fsDlgBorder,
        0, 0, extent, extent, frame, hwndTop, dialogID,
    })

    if dialog == nullHandle || side.length == 0 || bottom.bar.length == 0 {
        t.Fatal("missing dialog or owner scrollbars")
    }

    //match the client switch during WinProcessDlg
    owner := *m.Presentation
    m.modal = &modalDialog{frame: dialog, owner: &owner}
    m.clientHWND, m.focus = dialog, dialog
    m.dialogItems = m.frameItems(dialog)
    m.Labels = []TextRun{{Window: dialog, Text: "Owner-drawn dialog"}}
    m.queue = nil

    view := m.Canvas()

    if view == nil || view.ScrollWidth != 0 || len(view.ScrollControls) != 0 {
        t.Error("the empty dialog drew its owner's bars")
    }

    if handled, err := m.pressScroll(side.left + side.width / 2, side.height - side.arrow / 2, false); err != nil || handled {
        t.Error("the dialog reused the frame's right strip", err)
    }

    x := bottom.bounds.X + bottom.bounds.W - bottom.bar.arrow / 2
    y := bottom.bounds.Y + bottom.bounds.H / 2

    if handled, err := m.pressScroll(x, y, false); err != nil || handled || len(m.queue) != 0 {
        t.Error("the dialog reused the frame's bottom strip", err, queuedEvents(m.queue))
    }

    m.modal = nil
    m.clientHWND, m.focus = owner.clientHWND, owner.focus

    if m.frameBar() != side || m.horizontalBar() != bottom {
        t.Fatal("the dialog changed owner geometry or state")
    }
}
