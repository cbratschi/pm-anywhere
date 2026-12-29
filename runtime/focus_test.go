package pm

import (
    "slices"
    "testing"
)

// focusObservation records both PM message parameters and the independently
// queried focus HWND during a subclass or owner callback.
type focusObservation struct {
    message event
    current int
}

// observeFocus is a synthetic subclass that logs the synchronous notifications
// before forwarding each one through WinDefWindowProc.
func observeFocus(log *[]focusObservation) func(*Machine, params) int {
    return func(m *Machine, p params) int {
        if p[1] == wmFocusChange || p[1] == wmSetFocus {
            *log = append(*log, focusObservation{
                message: event{p[0], p[1], p[2], p[3]},
                current: m.winQueryFocus(params{hwndDesktop}),
            })
        }

        return m.winDefWindowProc(p)
    }
}

// TestFocusTransfer checks the order and parameters at both subclasses
// and their owner. Suppressing either WM_SETFOCUS leaves both transfers
// visible to WM_FOCUSCHANGE, including the FC_* flags in the high word.
func TestFocusTransfer(t *testing.T) {
    const (
        radioID  = 101 // Adjacent stock controls with a shared owner.
        pushID   = 102
        width    = 81
        height   = 22
        origin   = 0 // Lower-left client corner.
        observer = 0 // First synthetic window procedure import.
    )

    for _, flags := range []int{fcDefault, fcNoSetFocus, fcNoLoseFocus, fcNoSetFocus | fcNoLoseFocus} {
        var trace []focusObservation

        m := newCallbackMachine(t, nil)
        m.imports = []boundImport{{flatExport: &flatExport{name: "FocusObserver", call: observeFocus(&trace)}}}
        source := m.addSystemControl(radioID, wcButton, bsRadioButton, "Alpha", origin, origin, width, height)
        target := m.addSystemControl(pushID, wcButton, bsPushButton, "Target", width, origin, width, height)
        owner := m.clientHWND
        m.focus = source

        for _, handle := range []int{source, target, owner} {
            m.procs[handle] = trapAddress(observer)
        }

        state := flags << wordBits
        want := []focusObservation{
            {event{source, wmFocusChange, target, state | pmFalse}, source},
            {event{owner, wmFocusChange, target, state | pmFalse}, source},
        }

        if flags & fcNoLoseFocus == 0 {
            want = append(want, focusObservation{event{source, wmSetFocus, target, pmFalse}, source})
        }

        want = append(want,
            focusObservation{event{target, wmFocusChange, source, state | pmTrue}, target},
            focusObservation{event{owner, wmFocusChange, source, state | pmTrue}, target},
        )

        if flags & fcNoSetFocus == 0 {
            want = append(want, focusObservation{event{target, wmSetFocus, source, pmTrue}, target})
        }

        request := params{hwndDesktop, target, flags}

        if m.winFocusChange(request) != pmTrue || m.focus != target || !slices.Equal(trace, want) {
            t.Fatalf("FC flags %#x gave focus %#x and %v, want %v", flags, m.focus, trace, want)
        }

        if m.winFocusChange(request) != pmTrue || !slices.Equal(trace, want) {
            t.Fatal("the same target received a second transfer")
        }

        for _, pending := range m.queue {
            if pending.event[1] == wmFocusChange || pending.event[1] == wmSetFocus {
                t.Fatal("an application could retrieve a synchronous focus event with WinGetMsg")
            }
        }
    }
}

// TestFocusPointer verifies the stationary mouse move required by WinSetFocus.
// Capture can keep a signed local coordinate outside the receiving control.
func TestFocusPointer(t *testing.T) {
    const (
        setFocus = "PMWIN.860"
        x        = 17 // Desktop point inside the client.
        y        = 29
        side     = 40 // The captured control starts to the right of the point.
        single   = 1
    )

    m := newAPIMachine(t)
    panel := m.next()
    m.parents[m.clientHWND] = m.frameHWND
    m.parents[panel] = m.clientHWND
    m.sizes[panel] = pair{side, side}
    m.origins[panel] = pair{side, y}
    m.pointer = pair{x, y}
    m.capture = panel
    m.focus = m.clientHWND

    if callOrdinal(t, m, setFocus, hwndDesktop, m.clientHWND) != pmTrue {
        t.Fatal("same-window focus failed")
    }

    expected := event{panel, wmMouseMove, (x - side) & wordMask, htNormal}

    if len(m.queue) != single || m.queue[0].event != expected || m.queue[0].at != m.pointer {
        t.Fatalf("stationary move lost capture or coordinates, got %v", m.queue)
    }

    if callOrdinal(t, m, setFocus, hwndDesktop, hwndDesktop) != pmTrue || m.focus != nullHandle {
        t.Fatal("desktop did not clear the focus")
    }

    m.destroying[panel] = true

    if callOrdinal(t, m, setFocus, hwndDesktop, panel) != pmFalse ||
        m.winQueryFocus(params{hwndDesktop}) != nullHandle {
        t.Fatal("a destroyed target took keyboard focus")
    }
}
