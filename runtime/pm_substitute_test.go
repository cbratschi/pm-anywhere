package pm

import (
    "bytes"
    "slices"
    "strings"
    "testing"
)

// The test window reuses a single PSZ for all replies. Reserve separate
// parts of the guest page for the source, output and template data.
const (
    substituteAPI     = "PMWIN.886"
    substituteMessage = 0x003c // WM_SUBSTITUTESTRING in PMWIN.H.
    substituteSource  = rasterPage
    substituteTarget  = rasterPage + page / 8
    substituteReply   = rasterPage + page / 2
    substituteFirst   = 0 // The %0 marker.
    substituteLast    = 9 // The %9 marker.
)

// substitutionWindow records the callback order and the first visible
// entry text, so a post-WM_INITDLG rewrite cannot pass the template test.
type substitutionWindow struct {
    replies     map[int]string
    events      []event
    initialized string
}

// receive handles substitutions and observes the message that follows
// child creation. An unhandled digit requests the default processing.
func (w *substitutionWindow) receive(m *Machine, p params) int {
    switch p[1] {
        case substituteMessage:
            w.events = append(w.events, event{p[0], p[1], p[2], p[3]})
            reply, found := w.replies[p[2]]

            if !found {
                return nullPointer
            }

            m.write(substituteReply, append([]byte(reply), stringTerminator))

            return substituteReply

        case wmInitDlg:
            w.events = append(w.events, event{p[0], p[1]})
            w.initialized = m.titles[m.controlChild(p[0], autoFieldID)]
    }

    return unhandledMessage
}

// install puts the window procedure behind a real x86 callback trap.
func (w *substitutionWindow) install(t *testing.T) *Machine {
    t.Helper()

    m := newCallbackMachine(t, nil)
    m.imports = []boundImport{{flatExport: &flatExport{name: "Substitution", call: w.receive}}}
    m.procs[m.clientHWND] = trapAddress(dialogProcSlot)

    return m
}

// TestSubstituteStrings preserves raw code page bytes and checks the
// numeric index, escapes, repeated callbacks and a nonrecursive reply.
func TestSubstituteStrings(t *testing.T) {
    const (
        text = "\x81 %0%% / %9 %x %0 end%"
        want = "\x81 %2% / \x94 %x %2 end%"
        size = len(want) + singleUnit
    )

    window := substitutionWindow{replies: map[int]string{substituteFirst: "%2", substituteLast: "\x94"}}
    m := window.install(t)
    hwnd := m.clientHWND
    first := event{hwnd, substituteMessage, substituteFirst, unusedParam}
    last := event{hwnd, substituteMessage, substituteLast, unusedParam}

    m.write(substituteSource, []byte(text + "\x00"))

    length := callOrdinal(t, m, substituteAPI, hwnd, substituteSource, size, substituteTarget)
    data := m.read(substituteTarget, size)

    if length != len(want) || string(data) != want + "\x00" ||
        !slices.Equal(window.events, []event{first, last, first}) {
        t.Fatalf("received %q (%d bytes) with messages %v", data, length, window.events)
    }
}

// TestSubstituteBounds checks truncation inside a replacement, the last
// writable byte, invalid arguments and unchanged output on failure.
func TestSubstituteBounds(t *testing.T) {
    const (
        prefix = "Fir"
        short  = len(prefix) + singleUnit
        noRoom = 0    // Invalid lDestMax.
        noText = 0    // Empty result or error.
        guard  = 0xa5 // A nonzero byte past the end of the allowed output.
    )

    window := substitutionWindow{replies: map[int]string{substituteFirst: "First"}}
    m := window.install(t)
    hwnd := m.clientHWND

    m.write(substituteSource, []byte("%0 next\x00"))
    m.write(substituteTarget, bytes.Repeat([]byte{guard}, short + singleUnit))

    if callOrdinal(t, m, substituteAPI, hwnd, substituteSource, short, substituteTarget) != len(prefix) ||
        !bytes.Equal(m.read(substituteTarget, short + singleUnit), append([]byte(prefix + "\x00"), guard)) {
        t.Fatal("truncation must end with a NUL inside the supplied buffer")
    }

    if callOrdinal(t, m, substituteAPI, hwnd, substituteSource, singleUnit, substituteTarget) != noText ||
        m.read(substituteTarget, singleUnit)[0] != stringTerminator {
        t.Fatal("the smallest valid destination must contain only a NUL")
    }

    before := bytes.Clone(m.read(substituteTarget, short))
    previous := len(window.events)

    if callOrdinal(t, m, substituteAPI, hwnd, substituteSource, noRoom, substituteTarget) != noText ||
        callOrdinal(t, m, substituteAPI, hwnd, substituteSource, dwordMask, substituteTarget) != noText ||
        callOrdinal(t, m, substituteAPI, hwnd, substituteSource, short, substituteSource + singleUnit) != noText ||
        callOrdinal(t, m, substituteAPI, hwnd, nullPointer, short, substituteTarget) != noText ||
        callOrdinal(t, m, substituteAPI, nullHandle, substituteSource, short, substituteTarget) != noText ||
        m.takePMError(false) & wordMask != pmerrInvalidHWND || previous != len(window.events) ||
        !bytes.Equal(before, m.read(substituteTarget, short)) {
        t.Fatal("invalid arguments changed the destination or called the window")
    }
}

// TestSubstituteDialog checks both WinLoadDlg and WinCreateDlg with an
// ES_AUTOSIZE field, using the processed text when computing its width.
func TestSubstituteDialog(t *testing.T) {
    const (
        original = "%% %9"
        title    = "% projects.xls"
        style    = autoFieldStyle | wsVisible
    )

    for _, resource := range []bool{true, false} {
        window := substitutionWindow{replies: map[int]string{substituteLast: autoFieldText}}
        m := window.install(t)
        proc := m.procs[m.clientHWND]
        raw := autoFieldDialog(original, autoFieldAxis, autoFieldAxis, style)

        var root int

        if resource {
            m.Image.resources = map[resourceID][]byte{{rtDialog, registryDialogID}: raw}
            root = m.winLoadDlg(params{hwndDesktop, m.clientHWND, proc, nullHandle, registryDialogID})
        } else {
            m.write(dialogData, raw)

            root = callOrdinal(t, m, createDialogAPI, hwndDesktop, m.clientHWND, proc, dialogData, nullPointer)
        }

        want := []event{{root, substituteMessage, substituteLast, unusedParam}, {root, wmInitDlg}}
        entry := m.controlChild(root, autoFieldID)
        width, _ := entryTextSize(title, autoFieldAxis, autoFieldAxis, pixelsPerDialogUnit)

        if root == nullHandle || entry == nullHandle || window.initialized != title ||
            m.sizes[entry][0] != width || !slices.Equal(window.events, want) {
            t.Fatalf("resource %t: %q, size %v, callbacks %v", resource, window.initialized, m.sizes[entry], window.events)
        }
    }
}

// TestSubstituteDialogLimit applies the documented 256-character limit
// only to child labels containing a percent sign.
func TestSubstituteDialogLimit(t *testing.T) {
    const maxText = 256 // IBM PM2, WinLoadDlg remarks.

    label := strings.Repeat("L", maxText + 1)

    for _, text := range []string{"%0", label} {
        window := substitutionWindow{replies: map[int]string{substituteFirst: label}}
        m := window.install(t)
        raw := autoFieldDialog(text, autoFieldWidth, autoFieldHeight, wsVisible)
        m.Image.resources = map[resourceID][]byte{{rtDialog, registryDialogID}: raw}
        expected := label

        if text != label {
            expected = label[:maxText]
        }

        m.winLoadDlg(params{hwndDesktop, m.clientHWND, m.procs[m.clientHWND], nullHandle, registryDialogID})

        if window.initialized != expected {
            t.Fatalf("source length %d produced %d characters", len(text), len(window.initialized))
        }
    }
}
