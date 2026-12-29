package pm

import (
    "slices"
    "testing"
)

// observeOwnerControls logs the WM_CONTROL parameters synchronously while
// letting the frame deliver WM_SETFOCUS through the normal default procedure.
func observeOwnerControls(log *[]event) func(*Machine, params) int {
    return func(m *Machine, p params) int {
        if p[1] == wmControl {
            *log = append(*log, event{p[0], p[1], p[2], p[3]})

            return unhandledMessage
        }

        return m.winDefWindowProc(p)
    }
}

// observeControlOwner binds an independent PM client procedure to the test
// machine. Assertions can compare all four parameters in delivery order.
func observeControlOwner(t *testing.T, log *[]event) *Machine {
    t.Helper()

    const observer = 0 // First bound guest import.

    m := newCallbackMachine(t, nil)
    m.imports = []boundImport{{flatExport: &flatExport{
        name: "ObserveControl",
        call: observeOwnerControls(log),
    }}}
    m.procs[m.clientHWND] = trapAddress(observer)

    return m
}

// TestFocusNotifications exercises the native class pair and mp2 layout
// through the same frame and owner for every supported control. The MLE
// reserves mp2. A spin field losing focus has no selected field.
func TestFocusNotifications(t *testing.T) {
    const (
        fieldID  = 102 // Shared ID so only the class determines the notification.
        origin   = 0   // Lower-left client corner.
        width    = 129
        height   = 28
        noStyle  = 0 // Default class behavior.
        reserved = 0 // MLN_SETFOCUS and MLN_KILLFOCUS reserve mp2.
    )

    for _, tc := range []struct {
        class, gain, lose int
    }{
        {wcEntryField, enSetFocus, enKillFocus},
        {wcListBox, lnSetFocus, lnKillFocus},
        {wcMLE, mlnSetFocus, mlnKillFocus},
        {wcSpinButton, spbnSetFocus, spbnKillFocus},
        {wcContainer, cnSetFocus, cnKillFocus},
        {wcSlider, slnSetFocus, slnKillFocus},
        {wcValueSet, vnSetFocus, vnKillFocus},
    } {
        var log []event

        m := observeControlOwner(t, &log)
        owner := m.clientHWND
        h := m.addSystemControl(fieldID, tc.class, noStyle, "", origin, origin, width, height)
        gain, lose := h, h

        switch tc.class {
            case wcMLE:
                gain, lose = reserved, reserved

            case wcSpinButton:
                lose = nullHandle
        }

        want := []event{
            {owner, wmControl, fieldID | tc.gain << wordBits, gain},
            {owner, wmControl, fieldID | tc.lose << wordBits, lose},
        }

        m.transferFocus(h, fcDefault)
        m.transferFocus(h, fcDefault)
        m.transferFocus(owner, fcDefault)

        if !slices.Equal(log, want) {
            t.Fatalf("class %#x received %v, want %v", tc.class, log, want)
        }

        log = nil

        m.transferFocus(h, fcNoSetFocus)
        m.transferFocus(owner, fcNoLoseFocus)

        if len(log) != 0 {
            t.Fatalf("class %#x received suppressed notifications %v", tc.class, log)
        }
    }
}

// TestEntryOrigin exercises the SHORT offset of a CP850 string through
// both control handles. It checks the same text, caret and click geometry
// before and after a refresh at normal, fractional and Retina densities.
func TestEntryOrigin(t *testing.T) {
    const (
        id       = 173
        text     = "ÄBéZed"
        offset   = 3 // Z follows three CP850 bytes, five UTF-8 bytes.
        suffix   = "Zed"
        highWord = 0xa55a // Unused second SHORT of mp1 must not affect the index.
        origin   = 0      // Lower-left client corner.
        width    = 120
        height   = 22
        only     = 1 // Exactly one visible control with one text run.
        scaled   = logicalDPI * 3 / 2
        retina   = 2 * scaled
        noStyle  = 0  // A plain entry has no horizontal scroll capability.
        invalid  = -1 // Negative SHORT offsets are outside the text.
        end      = 6  // First offset beyond the last CP850 character.
    )

    for _, tc := range []struct {
        class, style, code int
    }{
        {wcEntryField, entryAutoScroll, enScroll},
        {wcComboBox, cbsDropdown, cbnEFScroll},
    } {
        var log []event

        m := observeControlOwner(t, &log)
        h := m.addSystemControl(id, tc.class, tc.style, text, origin, origin, width, height)
        editor := h

        if tc.class == wcComboBox {
            editor = m.controlChild(h, comboEditID)
        }

        if m.send(h, emSetFirstChar, offset | highWord << wordBits, nullPointer) != pmTrue ||
            m.send(editor, emSetFirstChar, offset, nullPointer) != pmTrue ||
            m.send(editor, emSetFirstChar, invalid, nullPointer) != pmFalse ||
            m.send(h, emSetFirstChar, end, nullPointer) != pmFalse ||
            m.send(editor, emQueryFirstChar, nullPointer, nullPointer) != offset {
            t.Fatal("invalid, repeated or child offset changed the first character")
        }

        want := event{m.clientHWND, wmControl, id | tc.code << wordBits, h}

        if !slices.Equal(log, []event{want}) {
            t.Fatalf("scroll sent %v, want one %v", log, want)
        }

        item := m.controls[h].dialogItem
        view := ClientView{Width: width, Height: height}

        m.drawItem(&view, item)
        m.addField(&view, item)

        if len(view.Runs) != only || len(view.Fields) != only ||
            view.Runs[0].Text != suffix || view.Fields[0].Text != text {
            t.Fatalf("visible suffix or backing text changed for class %#x", tc.class)
        }

        for _, dpi := range []int{logicalDPI, scaled, retina} {
            var layout EditorLayout

            field := view.Fields[0]
            draft := EditorDraft{Text: text, Anchor: offset, Cursor: offset, Action: "focus"}
            x := textPixel(view.Runs[0].X, dpi)

            if !layout.Update(m.Presentation, field, draft, dpi) ||
                !layout.SharesText(field) || layout.Caret().Min.X != x {
                t.Fatalf("entry origin changed on focus for class %#x at %d dpi", tc.class, dpi)
            }

            draft.Action = "pointer"
            draft.Point.X = x

            if !layout.Update(m.Presentation, field, draft, dpi) || layout.Cursor != offset {
                t.Fatalf("click at first visible character returned %d", layout.Cursor)
            }

            draft.Action = "refresh"

            if !layout.Update(m.Presentation, field, draft, dpi) || !layout.SharesText(field) {
                t.Fatal("guest repaint reset the horizontal offset")
            }
        }

        if m.send(editor, emSetFirstChar, entryStart, nullPointer) != pmTrue ||
            m.send(h, emQueryFirstChar, nullPointer, nullPointer) != entryStart ||
            !slices.Equal(log, []event{want, want}) {
            t.Fatal("reset did not restore the first character")
        }
    }

    for _, style := range []int{noStyle, entryCenter | entryAutoScroll, entryRight | entryAutoScroll} {
        m := &Machine{Presentation: newPresentation()}
        h := m.addSystemControl(id, wcEntryField, style, text, origin, origin, width, height)

        if m.send(h, emSetFirstChar, offset, nullPointer) != pmFalse ||
            m.send(h, emQueryFirstChar, nullPointer, nullPointer) != entryStart {
            t.Fatalf("scrolled an ineligible entry style %#x", style)
        }
    }
}
