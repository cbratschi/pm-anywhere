package pm

// memoryDialog snapshots the packed DLGTEMPLATE without reading past the
// guest's cbTemplate. A notebook can keep this copy for a later page turn.
func (m *Machine) memoryDialog(address int) []byte {
    if !m.guestBuffer(address, wordBytes, readAccess) {
        return nil
    }

    size := int(le.Uint16(m.read(address, wordBytes)))

    if size < templateHeader || !m.guestBuffer(address, size, readAccess) {
        return nil
    }

    return m.read(address, size)
}

// winCreateDlg accepts a dialog template in guest memory. Its final
// parameter is the caller's WM_INITDLG data, one slot earlier than in
// WinLoadDlg because the template replaces both HMODULE and the resource ID.
func (m *Machine) winCreateDlg(p params) int {
    const noResource = 0 // There is no matching RT_DIALOG resource.

    if m.Image == nil || !m.validDialogProcedure(p[2]) {
        return nullHandle
    }

    data := m.memoryDialog(p[3])
    args := params{p[0], p[1], p[2], nullHandle, noResource, p[4]}

    return m.loadDialogTemplate(args, m.Image, data, nil)
}

// templateFocus returns the proposed WM_INITDLG focus. DLGTEMPLATE.iItemFocus
// indexes the packed array including the root. The client slice starts at
// the root's first child. Ignore indices outside the supplied records.
func templateFocus(data []byte, items []dialogItem) int {
    const (
        focusOffset = 5 * wordBytes // After fsTemplateStatus in PMWIN.H.
        firstChild  = 1             // DLGTITEM zero describes the dialog.
    )

    index := int(le.Uint16(data[focusOffset:])) - firstChild

    if index < 0 || index >= len(items) {
        return nullHandle
    }

    return items[index].Handle
}
