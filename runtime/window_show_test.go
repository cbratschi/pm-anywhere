package pm

import (
    "image"
    "slices"
    "testing"
)

// TestWindowShowing checks WM_SHOW after a style transition and the first
// WM_PAINT without a focus change. WS_SYNCPAINT completes the update before
// WinSetWindowPos returns. A duplicate show does nothing.
func TestWindowShowing(t *testing.T) {
    const (
        showWindow    = "PMWIN.883"
        setWindowPos  = "PMWIN.875"
        observer      = 0 // Only class procedure in this test executable.
        left          = 7 // Position and dimensions in PM desktop pels.
        bottom        = 9
        width         = 36
        height        = 18
        initialHidden = 0 // WS_VISIBLE is initially clear.
    )

    for _, style := range []int{initialHidden, wsSyncPaint} {
        m := newCallbackMachine(t, nil)
        h := routingChild(m, hwndDesktop, pair{}, pair{})
        m.values[pair{h, qwlStyle}] = style
        m.focus = m.clientHWND

        var received []event

        observe := func(m *Machine, p params) int {
            switch p[1] {
                case wmShow:
                    if m.winIsWindowVisible(params{h}) != p[2] {
                        t.Fatal("WM_SHOW preceded the style change")
                    }

                    received = append(received, event{p[0], p[1], p[2], p[3]})

                case paint:
                    received = append(received, event{p[0], p[1]})

                    ps := m.winBeginPaint(params{p[0]})

                    m.winEndPaint(params{ps})
            }

            return unhandledMessage
        }

        m.imports = []boundImport{{flatExport: &flatExport{name: "Observe", call: observe}}}
        m.procs[h] = trapAddress(observer)
        flags := swpShow | swpSize | swpMove
        shown := []event{{h, wmShow, pmTrue, unusedParam}}
        painted := append(slices.Clone(shown), event{h, paint})

        if callOrdinal(t, m, setWindowPos, h, hwndTop, left, bottom, width, height, flags) != pmTrue ||
            m.focus != m.clientHWND {
            t.Fatal("showing a desktop layer changed focus or failed")
        }

        if style == wsSyncPaint {
            if !slices.Equal(received, painted) || len(m.updateParts(h)) != 0 {
                t.Fatalf("synchronous WM_PAINT did not finish after WM_SHOW: %v", received)
            }
        } else {
            want := []image.Rectangle{{Max: image.Pt(width, height)}}

            if !slices.Equal(received, shown) || !slices.Equal(m.updateParts(h), want) {
                t.Fatalf("expected one pending paint, got %v and %v", received, m.updateParts(h))
            }
        }

        if m.winUpdateWindow(params{h}) != pmTrue || !slices.Equal(received, painted) {
            t.Fatal("missing or duplicated first paint", received)
        }

        if callOrdinal(t, m, showWindow, h, pmTrue) != pmFalse ||
            callOrdinal(t, m, showWindow, h, pmFalse) != pmTrue ||
            callOrdinal(t, m, showWindow, h, pmFalse) != pmFalse ||
            !slices.Equal(received, append(painted, event{h, wmShow, pmFalse, unusedParam})) {
            t.Fatal("visibility notifications did not match WS_VISIBLE", received)
        }
    }
}

// TestDesktopExposure raises a window clipped by its desktop sibling.
// Only the previously covered rectangle needs a fresh paint.
func TestDesktopExposure(t *testing.T) {
    const (
        left   = 12 // The front window covers the right edge of the rear.
        right  = 22
        height = 10
        bottom = 0 // Both windows have the same lower edge.
    )

    m := newCallbackMachine(t, []byte{nearReturn})
    back := routingChild(m, hwndDesktop, pair{}, pair{right, height})
    front := routingChild(m, hwndDesktop, pair{left, bottom}, pair{right - left, height})

    //both windows receive the normal PM positioning messages
    for _, handle := range []int{back, front} {
        m.procs[handle] = rasterPage
        m.values[pair{handle, qwlStyle}] |= wsClipSiblings
    }

    m.winSetWindowPos(params{back, hwndTop, unusedParam, unusedParam, unusedParam, unusedParam, swpZOrder})

    wanted := []image.Rectangle{image.Rect(left, bottom, right, height)}

    if !slices.Equal(m.updateParts(back), wanted) || len(m.updateParts(front)) != 0 {
        t.Fatalf("desktop exposure changed %v and %v", m.updateParts(back), m.updateParts(front))
    }
}
