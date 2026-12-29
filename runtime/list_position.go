package pm

// listWindowProc is the callable WC_LISTBOX class procedure. A subclass
// can delegate WM_ADJUSTWINDOWPOS here or bypass it with WinDefWindowProc.
var listWindowProc = &flatExport{
    key:  "PMWIN.WC_LISTBOX",
    name: "ListBoxWndProc",
    call: (*Machine).listWindowMessage,
}

// listWindowMessage handles a message delegated to WC_LISTBOX.
func (m *Machine) listWindowMessage(p params) int {
    if p[1] == wmAdjustWindowPos {
        return m.adjustListPosition(p[0], p[2])
    }

    return m.defaultMessage(p, false)
}

// adjustListPosition updates only the proposed SWP.cy for a fixed-height
// list. WM_ADJUSTWINDOWPOS does not itself move the window or resize it.
// The list class returns TRUE only when it changes the proposed rectangle.
func (m *Machine) adjustListPosition(h, address int) int {
    const cy = dwordBytes // SWP.cy follows SWP.fl in PMWIN.H.

    view := m.messageFrame(h)
    c := view.controls[h]

    if c == nil || c.Class != wcListBox || !m.guestBuffer(address, swpBytes, dataPermissions) ||
        m.word(address) & swpSize == 0 {
        return pmFalse
    }

    proposed := int(int32(m.word(address + cy)))
    adjusted := view.listBoxHeight(h, c.Style, proposed)

    if adjusted == proposed {
        return pmFalse
    }

    m.words(address + cy, adjusted)

    return pmTrue
}
