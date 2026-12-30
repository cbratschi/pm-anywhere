package pm

import (
    "slices"
    "testing"
)

// radioKeyTrace observes a button subclass, its owner and the frame.
// A nonzero intercept consumes WM_CHAR at the indicated procedure.
type radioKeyTrace struct {
    intercept     int
    dialog        bool
    events        []event
    notifiedFocus int
    destroyOnLoss int // Optional control to remove during the losing callback.
}

// procedure records each key and control notification before delegating to
// the original procedure. A dialog handles keys at its own client.
func (trace *radioKeyTrace) procedure(m *Machine, p params) int {
    if p[1] == wmChar || p[1] == wmControl {
        trace.events = append(trace.events, event{p[0], p[1], p[2], p[3]})
    }

    if p[1] == wmChar && p[0] == trace.intercept {
        return pmTrue
    }

    if p[1] == wmFocusChange && p[3] & wordMask == pmFalse && trace.destroyOnLoss != nullHandle {
        target := trace.destroyOnLoss
        trace.destroyOnLoss = nullHandle

        m.destroyWindow(target)
    }

    if p[1] == wmControl {
        trace.notifiedFocus = m.winQueryFocus(params{hwndDesktop})

        return unhandledMessage
    }

    if p[0] == m.frameHWND {
        return m.frameMessage(p)
    }

    if trace.dialog && p[0] == m.clientHWND {
        return m.winDefDlgProc(p)
    }

    return m.winDefWindowProc(p)
}

// group installs the owner callback and builds visible sibling buttons in
// the supplied PM order, with the first one checked and focused.
func (trace *radioKeyTrace) group(t *testing.T, styles ...int) (*Machine, []int) {
    t.Helper()

    const (
        firstID        = 301 // Consecutive identifiers in this synthetic dialog.
        origin         = 0   // Lower-left client corner.
        observer       = 0   // First synthetic window procedure.
        callbackBudget = 64  // Four key dispatches plus nested focus and notification callbacks.
    )

    m := newCallbackMachine(t, nil)
    m.budget = callbackBudget
    m.imports = []boundImport{{flatExport: &flatExport{name: "RadioKeyObserver", call: trace.procedure}}}
    m.procs[m.clientHWND] = trapAddress(observer)
    m.parents[m.clientHWND] = m.frameHWND
    m.systemClasses[m.frameHWND] = wcFrame
    buttons := make([]int, len(styles))

    for i, style := range styles {
        buttons[i] = m.addSystemControl(
            firstID + i,
            wcButton,
            style,
            "",
            origin,
            origin,
            registryWidth,
            registryHeight,
        )
    }

    m.focus = buttons[0]

    m.send(m.focus, bmSetCheck, checked, unusedParam)

    return m, buttons
}

// TestRadioKeyForwarding lets each subclass consume or forward an arrow.
// Only the terminal frame or dialog can move focus.
func TestRadioKeyForwarding(t *testing.T) {
    const (
        flags      = kcVirtualKey | singleKey
        right      = vkRight << wordBits
        groupStart = bsAutoRadioButton | wsGroup
    )

    for _, dialog := range []bool{false, true} {
        trace := radioKeyTrace{dialog: dialog}
        m, group := trace.group(t, groupStart, bsAutoRadioButton | wsDisabled, bsAutoRadioButton, groupStart)
        first, disabled, second, other := group[0], group[1], group[2], group[3]
        owner, frame := m.clientHWND, m.frameHWND

        for _, h := range []int{first, frame, second} {
            m.procs[h] = m.procs[owner]
        }

        var want []event

        for _, h := range []int{first, owner, frame} {
            want = append(want, event{h, wmChar, flags, right})
            trace.intercept = h
            trace.events = nil

            if m.send(first, wmChar, flags, right) != pmTrue || !slices.Equal(trace.events, want) ||
                m.focus != first || m.checks[first] != checked || m.checks[second] != unchecked {
                t.Fatalf("intercept at %#x: focus %#x, events %v, want %v", h, m.focus, trace.events, want)
            }

            if dialog && h == owner {
                break
            }
        }

        trace.intercept = nullHandle
        trace.events = nil
        want = append(want, event{owner, wmControl, m.windowID(second) | bnClicked << wordBits, second})

        result := m.send(first, wmChar, flags, right)

        if result != pmTrue || !slices.Equal(trace.events, want) ||
            m.focus != second || trace.notifiedFocus != second ||
            m.checks[first] != unchecked || m.checks[second] != checked ||
            m.checks[disabled] != unchecked || m.checks[other] != unchecked ||
            m.enumDialogItem(owner, other, ediPrevTabItem) != second {
            t.Fatalf("dialog %t: focus %#x, events %v, want %v", dialog, m.focus, trace.events, want)
        }
    }
}

// TestControlGalleryRadioKeys verifies keyboard focus, the automatic check,
// and the status text produced by the actual PMApp owner after an arrow.
func TestControlGalleryRadioKeys(t *testing.T) {
    const (
        check  = 101 // IdCheck through IdPush in CONTROLS.PAS.
        three  = 102
        radioA = 103
        radioB = 104
        push   = 105
        status = "Radio button B: checked"
    )

    m := runControlSample(t, "PMANYWHERE_TEST_CONTROLS")

    for _, id := range []int{check, three, radioA, radioB, push} {
        key := vkTab

        if id == radioB {
            key = vkRight
        }

        if err := m.Key(noCharacter, key, noModifiers); err != nil {
            t.Fatal(err)
        }

        view := m.Canvas()

        if m.windowID(m.focus) != id || view.Focus != m.focus {
            t.Fatalf("virtual key %#x focused #%d, expected #%d", key, m.windowID(m.focus), id)
        }

        if id == radioB {
            first := m.winWindowFromID(params{m.clientHWND, radioA})

            if m.checks[first] != unchecked || m.checks[m.focus] != checked ||
                !slices.ContainsFunc(view.Runs, func(run TextRun) bool { return run.Text == status }) {
                t.Fatal("radio selection did not reach the PMApp owner")
            }
        }
    }

    if err := m.Key(noCharacter, vkTab, kcShift); err != nil {
        t.Fatal(err)
    }

    if m.windowID(m.focus) != radioB || m.checks[m.focus] != checked {
        t.Fatal("Shift+Tab did not return to the checked radio")
    }
}

// TestRadioArrowPolicy checks message flags and the separate semantics of
// a manual button and an automatic button with BS_NOCURSORSELECT.
func TestRadioArrowPolicy(t *testing.T) {
    const (
        flags = kcVirtualKey | singleKey
        next  = vkDown << wordBits
    )

    trace := radioKeyTrace{dialog: true}
    m, group := trace.group(t, bsAutoRadioButton | wsGroup, bsAutoRadioButton | bsNoCursorSelect, bsRadioButton)
    first, cursor, manual := group[0], group[1], group[2]
    owner := m.clientHWND

    for _, ignored := range []int{singleKey, flags | kcKeyUp, flags | kcCtrl, flags | kcAlt} {
        if m.winDefDlgProc(params{owner, wmChar, ignored, next}) != unhandledMessage || m.focus != first {
            t.Fatalf("flags %#x moved radio focus", ignored)
        }
    }

    if m.send(cursor, wmChar, flags, next) != unhandledMessage || m.focus != first {
        t.Fatal("a stale arrow for an unfocused sibling moved focus")
    }

    if m.winDefDlgProc(params{owner, wmChar, flags, next}) != pmTrue || m.focus != cursor ||
        m.checks[first] != checked || m.checks[cursor] != unchecked || len(trace.events) != 0 {
        t.Fatal("BS_NOCURSORSELECT must move focus without changing the check or notifying its owner")
    }

    want := []event{{owner, wmControl, m.windowID(manual) | bnClicked << wordBits, manual}}

    if m.winDefDlgProc(params{owner, wmChar, flags, next}) != pmTrue || m.focus != manual ||
        m.checks[first] != checked || m.checks[manual] != unchecked || !slices.Equal(trace.events, want) {
        t.Fatalf("manual radio did not leave selection to owner: %v", trace.events)
    }
}

// TestRadioOwnerKey checks the ordinary button's route to a guest owner.
// Destroying the target during the transfer must not generate a stale click.
func TestRadioOwnerKey(t *testing.T) {
    const (
        oneKey = 1 // Only WM_CHAR, before the guest resumes.
        flags  = kcVirtualKey | singleKey
        right  = vkRight << wordBits
    )

    trace := radioKeyTrace{dialog: true}
    m, group := trace.group(t, bsAutoRadioButton | wsGroup, bsAutoRadioButton)
    first, second := group[0], group[1]
    trace.destroyOnLoss = second
    m.process.mainSuspended = true
    m.queue = nil

    if err := m.Key(noCharacter, vkRight, noModifiers); err != nil {
        t.Fatal(err)
    }

    key := event{first, wmChar, flags, right}

    if len(m.queue) != oneKey || m.queue[0].event != key || m.focus != first {
        t.Fatalf("owner lost WM_CHAR before the guest turn: %v", m.queue)
    }

    m.queue = nil

    if m.send(first, wmChar, flags, right) != pmTrue || m.focus != first || m.liveWindow(second) ||
        m.checks[first] != checked || trace.notifiedFocus != nullHandle {
        t.Fatalf("discarded radio received a click or focus: %#x %v", m.focus, trace.events)
    }
}
