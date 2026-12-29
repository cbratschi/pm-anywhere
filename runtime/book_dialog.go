package pm

// bookDialog holds the prepared page until its first successful turn.
// The template is a bounded guest snapshot or an immutable RT_DIALOG.
// The application owns the opaque WM_INITDLG creation parameter.
type bookDialog struct {
    source                          *Image
    template                        []byte
    procedure, module, id, creation int
}

// setBookWindow validates exactly one requested source. A direct handle
// replaces any pending resource or dynamic template for the same page.
func (m *Machine) setBookWindow(page *bookPage, book, source int, info bookInfo) bool {
    switch source {
        case noBookFields:
            return true

        case bfaPageFromHWND:
            h := info.value(bpiWindow)

            if h != nullHandle && (!m.liveWindow(h) || h == book || m.isDescendant(book, h)) {
                return false
            }

            page.setWindow(h, nil)

            return true

        case bfaPageFromDlgRes, bfaPageFromDlgTemplate:
            dialog := m.prepareBookDialog(source, info)

            if dialog == nil {
                return false
            }

            page.setWindow(nullHandle, dialog)

            return true
    }

    return false
}

// prepareBookDialog resolves only linked guest modules and copies dynamic
// dialog templates before returning to the caller. No window is created
// until every other requested page attribute has also been validated.
func (m *Machine) prepareBookDialog(source int, info bookInfo) *bookDialog {
    dialog := &bookDialog{
        source:    m.Image,
        procedure: info.value(bpiProcedure),
        creation:  info.value(bpiCreation),
    }

    if dialog.source == nil || !m.validDialogProcedure(dialog.procedure) {
        return nil
    }

    if source == bfaPageFromDlgRes {
        dialog.id = info.value(bpiDialogID)
        dialog.module = info.value(bpiModule)

        dialog.source = m.dialogModule(dialog.module)

        if dialog.source == nil {
            return nil
        }

        dialog.template = dialog.source.Resource(rtDialog, dialog.id)
    } else {
        dialog.template = m.memoryDialog(info.value(bpiTemplate))
    }

    if !validDialogTemplate(dialog.template) {
        return nil
    }

    return dialog
}

// selectInitialPage brings up the first page when the notebook is finalized
// without an explicit BKM_TURNTOPAGE during dialog initialization.
func (m *Machine) selectInitialPage(book *notebook) {
    const (
        noPage    = 0 // No BKM_TURNTOPAGE selection yet.
        firstPage = 1 // Notebook page identifiers are one-based.
    )

    if book.active == noPage && len(book.pages) > 0 {
        book.active = firstPage
    }

    if book.active != noPage {
        m.loadBookPage(book, book.active)
    }
}

// loadBookPage creates the associated dialog once, either immediately or
// after BKN_PAGESELECTEDPENDING has accepted or redirected the turn.
func (m *Machine) loadBookPage(book *notebook, id int) {
    page := &book.pages[id - 1]
    dialog := page.dialog

    if dialog == nil || m.books[book.handle] != book {
        return
    }

    args := params{book.handle, book.handle, dialog.procedure, dialog.module, dialog.id, dialog.creation}

    root := m.loadDialogTemplate(args, dialog.source, dialog.template, page)

    //WM_INITDLG can grow the page slice or replace the new association
    if root != nullHandle && id <= len(book.pages) && book.pages[id - 1].window == root {
        m.associatePage(book, id)
    }
}
