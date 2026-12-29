package pm

import "testing"

// TestPointerCaptureRelease posts the additional WM_MOUSEMOVE required by
// WinSetCapture even for a stationary pointer. The topmost nested window
// receives local coordinates while QMSG.ptl remains in desktop coordinates.
func TestPointerCaptureRelease(t *testing.T) {
    const (
        setCapture = "PMWIN.852"
        side       = apiSurfaceExtent / 4 // Logical extent of the two child controls.
        localX     = 4
        localY     = 5
    )

    m := newAPIMachine(t)
    source, panel, target := m.next(), m.next(), m.next()
    m.parents[m.clientHWND] = m.frameHWND
    m.parents[source], m.parents[panel], m.parents[target] = m.clientHWND, m.clientHWND, panel
    m.sizes[source], m.sizes[target] = pair{side, side}, pair{side, side}
    m.sizes[panel] = pair{side * 2, side * 2}
    m.origins[m.frameHWND] = pair{83, 114}
    m.origins[m.clientHWND] = pair{3, 8}
    m.origins[panel] = pair{side, side}
    m.origins[target] = pair{6, 9}
    m.pointer = pair{83 + 3 + side + 6 + localX, 114 + 8 + side + 9 + localY}
    m.dragModifiers = kcCtrl
    m.hotWindow = source

    if callOrdinal(t, m, setCapture, hwndDesktop, source) != pmTrue {
        t.Fatal("could not capture the pointer")
    }

    m.post(event{source, wmButton1Up})

    if callOrdinal(t, m, setCapture, hwndDesktop, nullHandle) != pmTrue {
        t.Fatal("could not release the pointer")
    }

    want := event{target, wmMouseMove, localX | localY << wordBits, kcCtrl << wordBits}
    pending := m.pointer
    m.pointer = pair{}

    if len(m.queue) != 2 || m.retrieveMessage(true) != (event{source, wmButton1Up}) ||
        m.retrieveMessage(true) != want || m.lastMessage.at != pending ||
        m.hotWindow != target || m.capture != nullHandle {
        t.Fatal("capture release changed message order, receiver or position")
    }

    m.pointer = pending

    for _, state := range []string{"idle", "hidden", "detached", "destroying", "disabled"} {
        m.capture = source
        m.parents[source] = m.clientHWND
        m.values[pair{source, qwlStyle}] = wsVisible
        m.destroying[source] = false

        switch state {
            case "idle":
                m.capture = nullHandle

            case "hidden":
                m.values[pair{source, qwlStyle}] &^= wsVisible

            case "detached":
                m.parents[source] = hwndObject

            case "destroying":
                m.destroying[source] = true

            case "disabled":
                m.Disabled[panel] = true
        }

        m.winSetCapture(params{hwndDesktop, nullHandle})

        if len(m.queue) != 0 || m.capture != nullHandle {
            t.Fatalf("release in state %s left stale input", state)
        }
    }
}

// TestPointerCaptureDestroy removes a pending move and releases capture
// if the receiver goes away before WinGetMsg. Another window's input stays.
func TestPointerCaptureDestroy(t *testing.T) {
    m := newAPIMachine(t)
    target := m.next()
    m.parents[target] = m.clientHWND
    m.sizes[target] = pair{apiSurfaceExtent, apiSurfaceExtent}
    m.pointer = pair{11, 9}
    m.capture = m.clientHWND
    m.dragTarget = target
    other := event{m.clientHWND, wmMouseMove}

    m.post(other)
    m.winSetCapture(params{hwndDesktop, nullHandle})

    if len(m.queue) != 2 || m.hotWindow != target {
        t.Fatal("the capture-release motion was not queued")
    }

    m.winSetCapture(params{hwndDesktop, target})
    m.destroyWindow(target)

    if m.capture != nullHandle || m.hotWindow != nullHandle || m.dragTarget != nullHandle ||
        len(m.queue) != 1 || m.retrieveMessage(true) != other {
        t.Fatal("destroying a target left stale input or discarded a sibling's motion")
    }
}
