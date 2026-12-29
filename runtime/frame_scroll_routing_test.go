package pm

import (
    "slices"
    "testing"
)

// TestFrameScrollOwner checks the destinations of frame arrow commands
// before dispatch, including WinSetOwner changes and an explicit disown.
func TestFrameScrollOwner(t *testing.T) {
    const (
        flags      = fcfVertScroll | fcfHorzScroll
        first      = 0 // Inclusive scroll range.
        last       = 100
        middle     = (first + last) / 2
        receiverID = 0x3012 // Independent owner of a physical frame child.
    )

    m := newAPIMachine(t)
    m.process.mainSuspended = true

    m.words(rasterPage, flags)

    frame := m.winCreateStdWindow(params{hwndDesktop, wsVisible, rasterPage, systemClassPrefix | wcStatic})
    client := m.clientHWND
    receiver := m.winCreateWindow(params{
        client, systemClassPrefix | wcStatic, nullPointer, wsVisible,
        0, 0, apiSurfaceExtent, apiSurfaceExtent, client, hwndTop, receiverID,
    })

    if frame == nullHandle || receiver == nullHandle {
        t.Fatal("frame or receiver unavailable")
    }

    for _, h := range []int{m.verticalControl(), m.horizontalControl()} {
        if h == nullHandle || m.controlOwner(h) != frame ||
            m.send(h, sbmSetScrollbar, middle, first | last << wordBits) != pmTrue {
            t.Fatal("missing scrollbar with default frame owner")
        }

        id, msg := fidVertScroll, wmVScroll
        bar := m.frameBar()
        x, y := bar.left + bar.width / 2, bar.height - bar.arrow / 2

        if h == m.horizontalControl() {
            id, msg = fidHorzScroll, wmHScroll
            bottom := m.horizontalBar()
            x = bottom.bounds.X + bottom.bounds.W - bottom.bar.arrow / 2
            y = bottom.bounds.Y + bottom.bounds.H / 2
        }

        for _, owner := range []int{frame, receiver, nullHandle} {
            if owner != frame && m.winSetOwner(params{h, owner}) != pmTrue {
                t.Fatal("could not change owner", h, owner)
            }

            m.queue = nil

            if err := m.BeginDrag(x, y, noModifiers); err != nil || m.thumbDrag == nil {
                t.Fatal("frame arrow did not capture", h, err)
            }

            if err := m.DragTo(x, y, true); err != nil || m.thumbDrag != nil {
                t.Fatal("frame arrow did not release", h, err)
            }

            var want []event

            if owner != nullHandle {
                want = []event{
                    {owner, msg, id, scrollLineDown << wordBits},
                    {owner, msg, id, scrollEnd << wordBits},
                }
            }

            if got := queuedEvents(m.queue); !slices.Equal(got, want) {
                t.Errorf("scrollbar %#x delivered %v, want %v", h, got, want)
            }
        }
    }
}

// TestFrameScrollDispatch intercepts each orientation in a frame subclass.
// Calling the saved class procedure must synchronously reach that frame's
// own client. WinDefWindowProc does not provide this forwarding.
func TestFrameScrollDispatch(t *testing.T) {
    const (
        flags    = fcfVertScroll | fcfHorzScroll
        position = 11 // Distinct from the control IDs and command code.
        slider   = scrollPosition << wordBits | position
        callback = 0                       // Index of the one guest callback in the test import table.
        message  = rasterPage + dwordBytes // Leave the creation flags intact.
    )

    m := newCallbackMachine(t, nil)

    var delivered []event

    record := func(_ *Machine, p params) int {
        delivered = append(delivered, event{p[0], p[1], p[2], p[3]})

        return p[1]
    }
    m.imports = []boundImport{{flatExport: &flatExport{name: "ScrollReceiver", call: record}}}

    m.words(rasterPage, flags)

    frame := m.winCreateStdWindow(params{hwndDesktop, wsVisible, rasterPage, systemClassPrefix | wcStatic})
    client := m.clientHWND
    proc := trapAddress(callback)
    original := m.winQueryWindowPtr(params{frame, qwpProc})

    if frame == nullHandle || client == nullHandle || original == nullPointer ||
        m.winSubclassWindow(params{client, proc}) == nullPointer {
        t.Fatal("failed to attach the client callback")
    }

    m.queue = nil

    for _, msg := range []int{wmVScroll, wmHScroll} {
        id := fidVertScroll

        if msg == wmHScroll {
            id = fidHorzScroll
        }

        forwarded := []event{{client, msg, id, slider}}
        intercepted := []event{{frame, msg, id, slider}}
        delivered = nil

        m.words(message, frame, msg, id, slider)

        if result := m.winDispatchMsg(params{pmAnchor, message}); result != unhandledMessage ||
            !slices.Equal(delivered, forwarded) || len(m.queue) != 0 {
            t.Errorf("dispatch returned %#x and delivered %v, want %v and zero", result, delivered, forwarded)
        }

        if m.winSubclassWindow(params{frame, proc}) != original {
            t.Fatal("could not subclass WC_FRAME")
        }

        delivered = nil

        if result := m.winSendMsg(params{frame, msg, id, slider}); result != msg || !slices.Equal(delivered, intercepted) {
            t.Fatal("frame subclass was bypassed", result, delivered)
        }

        delivered = nil

        if m.winDefWindowProc(params{frame, msg, id, slider}) != unhandledMessage || len(delivered) != 0 {
            t.Fatal("WinDefWindowProc unexpectedly forwarded a scroll message")
        }

        if result := m.invoke(original, frame, msg, id, slider); result != unhandledMessage ||
            !slices.Equal(delivered, forwarded) || len(m.queue) != 0 {
            t.Errorf("saved procedure returned %#x and delivered %v, want %v and zero", result, delivered, forwarded)
        }

        if m.winSubclassWindow(params{frame, original}) != proc {
            t.Fatal("could not restore original frame procedure")
        }
    }
}
