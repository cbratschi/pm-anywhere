package pm

import (
    "slices"
    "testing"
)

// wheelFrame creates a standard PM frame with a live control on each axis.
// Suspend the client so the tests can inspect the exact messages it receives.
func wheelFrame(t *testing.T) *Machine {
    t.Helper()

    const (
        flags    = fcfVertScroll | fcfHorzScroll
        position = 10 // Both directions are available within the inclusive range.
        last     = 100
    )

    m := newAPIMachine(t)
    m.process.mainSuspended = true

    m.words(rasterPage, flags)

    frame := m.winCreateStdWindow(params{hwndDesktop, wsVisible, rasterPage, systemClassPrefix | wcStatic})

    if frame == nullHandle || !m.attachedFrameClient() {
        t.Fatal("missing standard frame client")
    }

    for _, h := range []int{m.verticalControl(), m.horizontalControl()} {
        if h == nullHandle || m.send(h, sbmSetScrollbar, position, last << wordBits) != pmTrue {
            t.Fatal("missing standard scrollbar")
        }

        m.winShowWindow(params{h, pmTrue})
    }

    return m
}

// checkWheel discards setup messages and checks one page request on the
// selected physical axis, including the absence of spurious notifications.
func checkWheel(t *testing.T, m *Machine, horizontal bool, want ...event) {
    t.Helper()

    m.queue = nil

    if err := m.ScrollAxis(true, true, horizontal); err != nil {
        t.Fatal(err)
    }

    if got := queuedEvents(m.queue); !slices.Equal(got, want) {
        t.Errorf("horizontal=%t, wheel delivered %v, want %v", horizontal, got, want)
    }
}

// TestWheelFrameOwner checks the default frame forwarding on both axes
// and an explicit replacement or removal of the scrollbar's PM owner.
func TestWheelFrameOwner(t *testing.T) {
    const (
        receiverID = 0x2721 // Arbitrary owner independent of the standard client.
        scroll     = scrollPageDown << wordBits
    )

    m := wheelFrame(t)
    client := m.clientHWND
    receiver := m.winCreateWindow(params{
        client, systemClassPrefix | wcStatic, nullPointer, wsVisible,
        0, 0, apiSurfaceExtent, apiSurfaceExtent, client, hwndTop, receiverID,
    })

    for _, horizontal := range []bool{false, true} {
        bar, id, msg := m.verticalControl(), fidVertScroll, wmVScroll

        if horizontal {
            bar, id, msg = m.horizontalControl(), fidHorzScroll, wmHScroll
        }

        checkWheel(t, m, horizontal, event{m.frameHWND, msg, id, scroll})

        if m.winSetOwner(params{bar, receiver}) != pmTrue {
            t.Fatal("failed to change scrollbar owner")
        }

        checkWheel(t, m, horizontal, event{receiver, msg, id, scroll})

        if m.winSetOwner(params{bar, nullHandle}) != pmTrue {
            t.Fatal("failed to remove scrollbar owner")
        }

        checkWheel(t, m, horizontal)
    }
}

// TestWheelFrameAvailability switches to the only remaining axis as a bar
// is hidden or disabled. No motion can reach a disabled or covered frame.
func TestWheelFrameAvailability(t *testing.T) {
    const (
        coverID = 0x2722 // An ordinary sibling that can cover the vertical strip.
        scroll  = scrollPageDown << wordBits
    )

    m := wheelFrame(t)
    side, bottom := m.verticalControl(), m.horizontalControl()
    vertical := event{m.frameHWND, wmVScroll, fidVertScroll, scroll}
    horizontal := event{m.frameHWND, wmHScroll, fidHorzScroll, scroll}

    m.winShowWindow(params{side, pmFalse})
    checkWheel(t, m, false, horizontal)

    m.winShowWindow(params{side, pmTrue})
    m.winEnableWindow(params{bottom, pmFalse})
    checkWheel(t, m, true, vertical)

    m.winEnableWindow(params{side, pmFalse})
    checkWheel(t, m, false)
    checkWheel(t, m, true)

    m.winEnableWindow(params{side, pmTrue})

    area := m.windowRect(side)
    cover := m.winCreateWindow(params{
        m.frameHWND, systemClassPrefix | wcStatic, nullPointer, wsVisible,
        area.Min.X, area.Min.Y, area.Dx(), area.Dy(), m.frameHWND, hwndTop, coverID,
    })

    checkWheel(t, m, false)

    m.winSetWindowPos(params{cover, hwndBottom, unusedParam, unusedParam, unusedParam, unusedParam, swpZOrder})
    checkWheel(t, m, false, vertical)

    m.winEnableWindow(params{m.frameHWND, pmFalse})
    checkWheel(t, m, false)
}

// TestWheelDialogOwner reproduces a WinProcessDlg loop that temporarily
// replaces the frame client while keeping the owner's children and IDs.
// The dialog's WC_SCROLLBAR controls notify a separate HWND on both axes.
func TestWheelDialogOwner(t *testing.T) {
    const (
        dialogID     = 0x2723 // Arbitrary program-built dialog and child IDs.
        ownerID      = 0x2724
        verticalID   = 0x2725
        horizontalID = 0x2726
        size         = 3 * apiSurfaceExtent // Logical PM pels, enough for a thumb and arrows.
        last         = 100                  // Positive travel on the child scrollbar.
    )

    m := wheelFrame(t)
    frame := m.frameHWND
    dialog := m.winCreateWindow(params{
        hwndDesktop, systemClassPrefix | wcFrame, nullPointer, wsVisible | fsDlgBorder,
        0, 0, size, size, frame, hwndTop, dialogID,
    })

    if dialog == nullHandle {
        t.Fatal("failed to create an owned frame")
    }

    //an empty program-built dialog has no template or controls
    m.modal = &modalDialog{frame: dialog}
    m.clientHWND, m.focus = dialog, dialog

    checkWheel(t, m, false)
    checkWheel(t, m, true)

    owner := m.winCreateWindow(params{
        dialog, systemClassPrefix | wcStatic, nullPointer, wsVisible,
        0, 0, size, size, dialog, hwndTop, ownerID,
    })
    side, bottom := systemValue(svCxVScroll), systemValue(svCyHScroll)
    vertical := m.winCreateWindow(params{
        dialog, systemClassPrefix | wcScrollbar, nullPointer, wsVisible | sbsVert,
        size - side, bottom, side, size - bottom, owner, hwndTop, verticalID,
    })
    horizontal := m.winCreateWindow(params{
        dialog, systemClassPrefix | wcScrollbar, nullPointer, wsVisible,
        0, 0, size - side, bottom, owner, hwndTop, horizontalID,
    })

    for _, h := range []int{vertical, horizontal} {
        if h == nullHandle || m.send(h, sbmSetScrollbar, unusedScrollPosition, last << wordBits) != pmTrue {
            t.Fatal("failed to create a child scrollbar")
        }
    }

    //match the active child list and positions established by processFrame
    m.dialogItems = m.frameItems(dialog)

    m.positionDialogItems(dialog)

    if owner == nullHandle || m.wheelBar(false).handle != vertical || m.wheelBar(true).handle != horizontal ||
        m.children[pair{frame, fidVertScroll}] == nullHandle || m.children[pair{frame, fidHorzScroll}] == nullHandle {
        t.Fatal("missing dialog or owner frame scrollbar")
    }

    checkWheel(t, m, false, event{owner, wmVScroll, verticalID, scrollPageDown << wordBits})
    checkWheel(t, m, true, event{owner, wmHScroll, horizontalID, scrollPageDown << wordBits})

    m.winEnableWindow(params{dialog, pmFalse})
    checkWheel(t, m, false)
    checkWheel(t, m, true)
}

// TestWheelControlClass checks a WC_STATIC that took over a former frame bar ID.
// The FCF flag alone does not make a control an input target.
func TestWheelControlClass(t *testing.T) {
    m := wheelFrame(t)
    side := m.verticalControl()
    area := m.windowRect(side)

    m.winShowWindow(params{m.horizontalControl(), pmFalse})

    if m.winDestroyWindow(params{side}) != pmTrue {
        t.Fatal("could not destroy the vertical scrollbar")
    }

    replacement := m.winCreateWindow(params{
        m.frameHWND, systemClassPrefix | wcStatic, nullPointer, wsVisible,
        area.Min.X, area.Min.Y, area.Dx(), area.Dy(), m.frameHWND, hwndTop, fidVertScroll,
    })

    if replacement == nullHandle || m.children[pair{m.frameHWND, fidVertScroll}] != replacement {
        t.Fatal("the new control did not replace the scrollbar ID")
    }

    checkWheel(t, m, false)
}

// TestWheelInputLock applies the same PM desktop input lock to the wheel
// as to pointer presses and keyboard events, then releases both axes.
func TestWheelInputLock(t *testing.T) {
    const scroll = scrollPageDown << wordBits

    m := wheelFrame(t)

    m.winEnablePhysInput(params{hwndDesktop, pmFalse})
    checkWheel(t, m, false)
    checkWheel(t, m, true)

    m.winEnablePhysInput(params{hwndDesktop, pmTrue})
    checkWheel(t, m, false, event{m.frameHWND, wmVScroll, fidVertScroll, scroll})
    checkWheel(t, m, true, event{m.frameHWND, wmHScroll, fidHorzScroll, scroll})
}
