package pm

import (
    "bytes"
    "testing"
)

// adjustMessage identifies WM_ADJUSTWINDOWPOS independently of the handler.
// The proposed rectangle leaves five extra pels below two eleven-pel rows.
const (
    adjustMessage = 0x0008
    adjustControl = 123
    adjustHeight  = 31
    adjustFit     = 26
    adjustPitch   = 11
    adjustOrigin  = 12
    adjustRecord  = rasterPage + dwordBytes
)

// proposeListSize sends an SWP with nonzero guards and independent dimensions.
func proposeListSize(m *Machine, h, flags, height int) {
    const (
        reserved = 0
        guard    = 0x017ccb16
    )

    m.words(
        rasterPage,
        guard,
        flags,
        height,
        registryWidth,
        adjustOrigin,
        adjustOrigin,
        hwndTop,
        h,
        reserved,
        reserved,
        guard,
    )
}

// TestListAdjustment checks direct WM_ADJUSTWINDOWPOS on the list class
// and confirms that WinDefWindowProc does not adjust the same proposal.
func TestListAdjustment(t *testing.T) {
    const (
        normal  = 0 // No class-specific style.
        guarded = swpBytes + 2 * dwordBytes
        short   = rasterPage + page - swpBytes + dwordBytes // Truncated SWP.
        cy      = 2 * dwordBytes                            // Guard word, fl, then cy.
        send    = "PMWIN.920"
    )

    m := newAPIMachine(t)

    for i, style := range []int{normal, lsNoAdjustPos} {
        h := m.addSystemControl(
            adjustControl + i,
            wcListBox,
            style,
            "",
            adjustOrigin,
            adjustOrigin,
            registryWidth,
            registryHeight,
        )
        m.controls[h].port.height = adjustPitch
        before := m.sizes[h]

        for _, flags := range []int{swpSize, swpMove, swpMove | swpSize} {
            proposeListSize(m, h, flags, adjustHeight)

            want := m.read(rasterPage, guarded)
            changed := pmFalse

            if callOrdinal(t, m, "PMWIN.911", h, adjustMessage, adjustRecord, unusedParam) != pmFalse ||
                !bytes.Equal(want, m.read(rasterPage, guarded)) {
                t.Fatal("WinDefWindowProc changed a proposed list rectangle")
            }

            if style == normal && flags & swpSize != 0 {
                changed = pmTrue

                le.PutUint32(want[cy:], adjustFit)
            }

            got := callOrdinal(t, m, send, h, adjustMessage, adjustRecord, unusedParam)

            if got != changed || !bytes.Equal(want, m.read(rasterPage, guarded)) || m.sizes[h] != before {
                t.Errorf(
                    "style %#x flags %#x returned %d, want %d, cy %d",
                    style,
                    flags,
                    got,
                    changed,
                    m.word(rasterPage + cy),
                )
            }

            if callOrdinal(t, m, send, h, adjustMessage, adjustRecord, unusedParam) != pmFalse ||
                !bytes.Equal(want, m.read(rasterPage, guarded)) {
                t.Error("an unchanged list rectangle reported a second adjustment")
            }
        }

        m.words(short, swpSize, adjustHeight)

        if m.send(h, adjustMessage, nullPointer, unusedParam) != pmFalse ||
            m.send(h, adjustMessage, short, unusedParam) != pmFalse || m.word(short + dwordBytes) != adjustHeight {
            t.Fatal("an incomplete SWP was accepted or partly overwritten")
        }
    }
}

// TestListAdjustmentSubclass distinguishes the saved list procedure from
// the subclass and verifies that restoration reactivates the original class.
func TestListAdjustmentSubclass(t *testing.T) {
    const (
        normal   = 0 // No class-specific style.
        override = 0 // First and only import in this callback fixture.
    )

    m := newCallbackMachine(t, nil)
    subclass := trapAddress(override)
    m.imports = []boundImport{{flatExport: &flatExport{name: "ListOverride", call: registryDialogProc}}}
    h := m.addSystemControl(
        adjustControl,
        wcListBox,
        normal,
        "",
        adjustOrigin,
        adjustOrigin,
        registryWidth,
        registryHeight,
    )
    m.controls[h].port.height = adjustPitch

    proposeListSize(m, h, swpSize, adjustHeight)

    original := m.winSubclassWindow(params{h, subclass})

    if original == nullPointer || original == m.defaultProc || m.importAt(original) == nil ||
        m.send(h, adjustMessage, adjustRecord, unusedParam) != adjustMessage ||
        m.word(adjustRecord + dwordBytes) != adjustHeight {
        t.Fatal("the subclass did not receive the proposal first")
    }

    if m.invoke(original, h, adjustMessage, adjustRecord, unusedParam) != pmTrue ||
        m.word(adjustRecord + dwordBytes) != adjustFit {
        t.Fatal("calling the saved procedure failed to adjust SWP.cy")
    }

    proposeListSize(m, h, swpSize, adjustHeight)

    if m.winSubclassWindow(params{h, original}) != subclass || m.procs[h] != nullPointer ||
        m.send(h, adjustMessage, adjustRecord, unusedParam) != pmTrue ||
        m.word(adjustRecord + dwordBytes) != adjustFit {
        t.Fatal("restoring the saved procedure lost WC_LISTBOX behavior")
    }
}
