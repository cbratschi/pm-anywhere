package pm

import (
    "image"
    "slices"
    "testing"
)

// checkFrameSize compares the public SWP and RECTL queries. Parent-relative
// origins are immaterial to the size of a local window rectangle.
func checkFrameSize(t *testing.T, m *Machine, hwnd, width, height int) {
    t.Helper()

    const queryRect = "PMWIN.840" // WinQueryWindowRect.

    swp := queryPositionState(t, m, hwnd)
    bounds := image.Rect(0, 0, width, height)

    if swp[4] != width || swp[5] != height {
        t.Fatalf("window %#x, SWP %v, expected %v", hwnd, swp, bounds)
    }

    if callOrdinal(t, m, queryRect, hwnd, positionQuery) != pmTrue ||
        m.gpiRect(positionQuery) != bounds {
        t.Fatalf("window %#x, RECTL %v, expected %v", hwnd, m.gpiRect(positionQuery), bounds)
    }
}

// TestFrameSizeRequest reproduces the two-step sizing of a hidden standard
// frame. The client measures the trim after the first call and asks for its
// actual drawing area before the host has consumed either resize request.
func TestFrameSizeRequest(t *testing.T) {
    const (
        register  = "PMWIN.926" // WinRegisterClass.
        createStd = "PMWIN.908" // WinCreateStdWindow.
        hidden    = 0           // No WS_VISIBLE until the second size request.
        flags     = positionQuery + swpBytes
        name      = flags + dwordBytes
        side      = 300 // A square client makes any asymmetric trim observable.
    )

    for _, duringCreate := range []bool{false, true} {
        m := newCallbackMachine(t, nil)

        var changes []pair

        observe := func(m *Machine, p params) int {
            switch p[1] {
                case create:
                    if duringCreate {
                        requestPosition(t, m, m.frameHWND, unusedParam, unusedParam, side, side, swpSize)
                    }

                case size:
                    next := pair{p[3] & wordMask, p[3] >> wordBits}
                    changes = append(changes, next)

                    checkFrameSize(t, m, p[0], next[0], next[1])
            }

            return unhandledMessage
        }

        m.imports = []boundImport{{flatExport: &flatExport{name: "FrameSizeClient", call: observe}}}

        m.words(flags, fcfSizeBorder | fcfTitleBar)
        m.write(name, []byte("FrameSizeClient\x00"))

        if callOrdinal(t, m, register, pmAnchor, name, trapAddress(positionObserver)) != pmTrue {
            t.Fatal("could not register the client class")
        }

        frame := callOrdinal(t, m, createStd, hwndDesktop, hidden, flags, name)
        client := m.clientHWND

        if frame == nullHandle {
            t.Fatal("could not create the standard frame")
        }

        if !duringCreate {
            requestPosition(t, m, frame, unusedParam, unusedParam, side, side, swpSize)
        }

        trimX := 2 * systemValue(svCxSizeBorder)
        trimY := 2 * systemValue(svCySizeBorder) + systemValue(svCyTitleBar)
        first := pair{side - trimX, side - trimY}

        checkFrameSize(t, m, frame, side, side)
        checkFrameSize(t, m, client, first[0], first[1])
        requestPosition(t, m, frame, unusedParam, unusedParam, side + trimX, side + trimY, swpSize | swpShow)
        checkFrameSize(t, m, client, side, side)

        if !slices.Equal(changes, []pair{first, {side, side}}) {
            t.Fatalf("synchronous WM_SIZE values %v, resized in WM_CREATE = %v", changes, duringCreate)
        }

        for _, msg := range m.queue {
            if msg.event[0] == client && msg.event[1] == size {
                t.Fatalf("stale startup WM_SIZE remained queued: %v", msg.event)
            }
        }

        if width, height := m.TakeClientSize(); width != side || height != side {
            t.Fatalf("host requested %dx%d", width, height)
        }

        requestPosition(t, m, frame, unusedParam, unusedParam, side + trimX, side + trimY, swpSize)

        if width, height := m.TakeClientSize(); (pair{width, height}) != (pair{}) {
            t.Fatalf("identical size requested another host resize to %dx%d", width, height)
        }
    }
}

// TestFrameSizePlacement requests an outer size equal to the old host
// surface. Visible-region tracking must not change the units. Scrollbars
// consume space in the surface after the outer trim has been removed.
func TestFrameSizePlacement(t *testing.T) {
    const (
        createStd   = "PMWIN.908"  // WinCreateStdWindow.
        subscribe   = "PMWIN.1001" // WinSetVisibleRegionNotify.
        store       = "PMWP.207"   // WinStoreWindowPos.
        restore     = "PMWP.208"   // WinRestoreWindowPos.
        flags       = positionQuery + swpBytes
        application = flags + dwordBytes
        key         = application + len("Frame") + singleUnit
        outerWidth  = defaultClientWidth
        outerHeight = defaultClientHeight
        delta       = 27 // Logical pels to move both dimensions off the saved size.
    )

    m := newAPIMachine(t)
    m.workerFrame = false

    m.words(flags, fcfSizeBorder | fcfTitleBar | fcfMenu | fcfVertScroll | fcfHorzScroll)
    m.write(application, []byte("Frame\x00"))
    m.write(key, []byte("Main\x00"))

    frame := callOrdinal(t, m, createStd, hwndDesktop, wsVisible, flags, systemClassPrefix | wcStatic)
    client := m.clientHWND

    if frame == nullHandle || callOrdinal(t, m, subscribe, client, pmTrue) != pmTrue {
        t.Fatal("could not subscribe to the visible client")
    }

    width := outerWidth - 2 * systemValue(svCxSizeBorder)
    height := outerHeight - 2 * systemValue(svCySizeBorder) - systemValue(svCyTitleBar) -
        systemValue(svCyMenu) - systemValue(svCyBorder)

    requestPosition(t, m, frame, unusedParam, unusedParam, outerWidth, outerHeight, swpSize)
    checkFrameSize(t, m, frame, outerWidth, outerHeight)
    checkFrameSize(t, m, client, width - systemValue(svCxVScroll), height - systemValue(svCyHScroll))

    if w, h := m.TakeClientSize(); w != width || h != height {
        t.Fatalf("host surface %dx%d, expected %dx%d including frame scrollbars", w, h, width, height)
    }

    if callOrdinal(t, m, store, application, key, frame) != pmTrue {
        t.Fatal("failed to store the frame placement")
    }

    requestPosition(t, m, frame, unusedParam, unusedParam, outerWidth + delta, outerHeight + delta, swpSize)

    if callOrdinal(t, m, restore, application, key, frame) != pmTrue {
        t.Fatal("failed to restore the frame placement")
    }

    checkFrameSize(t, m, frame, outerWidth, outerHeight)

    if w, h := m.TakeClientSize(); w != width || h != height {
        t.Fatalf("profile restore applied the frame trim twice, host surface %dx%d", w, h)
    }
}

// TestFrameSizeQueue keeps untrusted requests within the raster bounds and
// retires the host's startup WM_SIZE without discarding guest messages.
func TestFrameSizeQueue(t *testing.T) {
    const (
        createStd = "PMWIN.908" // WinCreateStdWindow.
        flags     = positionQuery + swpBytes
        width     = 279 // Valid nonsquare dimensions in logical PM pels.
        height    = 171
    )

    m := newAPIMachine(t)
    m.workerFrame = false

    m.words(flags, fcfSizeBorder | fcfTitleBar)

    frame := callOrdinal(t, m, createStd, hwndDesktop, wsVisible, flags, systemClassPrefix | wcStatic)
    client := m.clientHWND
    before := queryPositionState(t, m, frame)
    borderOnly := 2 * systemValue(svCxSizeBorder)

    requestPosition(t, m, frame, unusedParam, unusedParam, borderOnly, height, swpSize)
    requestPosition(t, m, frame, unusedParam, unusedParam, maxRasterWidth + 1, height, swpSize)
    requestPosition(t, m, frame, unusedParam, unusedParam, width, maxRasterHeight + 1, swpSize)
    checkFrameSize(t, m, frame, before[4], before[5])

    if w, h := m.TakeClientSize(); (pair{w, h}) != (pair{}) {
        t.Fatalf("unsupported dimensions reached the host as %dx%d", w, h)
    }

    //a guest can post an identical WM_SIZE of its own
    packed := defaultClientWidth | defaultClientHeight << wordBits
    guest := event{client, size, packed, packed}

    m.post(guest)

    serial := m.queueSerial

    requestPosition(t, m, frame, unusedParam, unusedParam, width, height, swpSize)
    checkFrameSize(t, m, frame, width, height)

    found := false

    for _, msg := range m.queue {
        if msg.event[0] != client || msg.event[1] != size {
            continue
        }

        if found || msg.event != guest || msg.serial != serial {
            t.Fatal("the resize replaced a guest message or retained a stale size")
        }

        found = true
    }

    if !found {
        t.Fatal("the guest's WM_SIZE was lost")
    }
}

// TestManualFrameMove keeps separate PM size and move messages together.
// Polling a second time or resizing must not undo a host-side drag.
func TestManualFrameMove(t *testing.T) {
    const (
        side    = 300 // A square drawing area smaller than the virtual screen.
        center  = 0.5 // Fraction of free space on each axis.
        farEdge = 1.0 // Right and bottom in top-down host coordinates.
    )

    m := newCallbackMachine(t, nil)
    frame := m.frameHWND
    m.manualFrame = true
    m.parents[frame] = hwndDesktop
    m.systemClasses[frame] = wcFrame
    x := (systemValue(svCxScreen) - side) / 2
    y := (systemValue(svCyScreen) - side) / 2

    requestPosition(t, m, frame, unusedParam, unusedParam, side, side, swpSize)
    requestPosition(t, m, frame, x, y, unusedParam, unusedParam, swpMove)

    if left, top, pending := m.TakeFramePosition(); !pending || left != center || top != center {
        t.Fatalf("missing center request: %g, %g, pending=%v", left, top, pending)
    }

    if _, _, pending := m.TakeFramePosition(); pending {
        t.Fatal("position was replayed on refresh")
    }

    requestPosition(t, m, frame, unusedParam, unusedParam, side / 2, side, swpSize)

    if _, _, pending := m.TakeFramePosition(); pending {
        t.Fatal("size without SWP_MOVE reset the frame origin")
    }

    requestPosition(t, m, frame, systemValue(svCxScreen) - side, 0, side, side, swpMove | swpSize)

    if left, top, pending := m.TakeFramePosition(); !pending || left != farEdge || top != farEdge {
        t.Fatal("bottom-right placement did not follow the final frame size")
    }
}
