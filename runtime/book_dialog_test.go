package pm

import "testing"

// The template and synthetic callbacks share the data half of the test
// guest's mapped page. The descending PM callback stack starts at its end.
const (
    bookTestChild      = 711 // Child ID in both static and dynamic DLGTEMPLATEs.
    bookTestTemplate   = bookTestMinor + bookTestCapacity
    bookTestInit       = rasterPage + page / 2
    bookTestVeto       = bookTestInit + 5 * dwordBytes
    bookTestSelected   = bookTestVeto + dwordBytes
    bookTestDialogProc = 0 // First trap slot.
    bookTestOwnerProc  = 1 // Second trap slot.
    bookTestNever      = 0 // No WM_INITDLG callbacks delivered.
    bookTestOnce       = 1
)

// notebookDialogProc records what the guest can observe during WM_INITDLG.
// Inserting a page may move the underlying page slice, so the association
// must already exist and survive a nested BKM_INSERTPAGE.
func notebookDialogProc(m *Machine, p params) int {
    if p[1] != wmInitDlg {
        return pmFalse
    }

    root := p[0]
    book := m.parents[root]
    id := m.word(p[3] + dwordBytes)
    child := m.winWindowFromID(params{root, bookTestChild})
    handle := m.send(book, bkmQueryPageWindowHWND, id, unusedParam)

    m.words(p[3], m.word(p[3]) + 1, id, root, handle, child)
    m.send(book, bkmInsertPage, bookTestNoPage, bkaMinor | bkaLast << wordBits)

    return pmTrue
}

// notebookOwnerProc vetoes a turn when requested and records the handle
// available to the guest when the page selection notification arrives.
func notebookOwnerProc(m *Machine, p params) int {
    const proposedID = 2 * dwordBytes // PAGESELECTNOTIFY.ulPageIdNew.

    if p[1] != wmControl {
        return pmFalse
    }

    switch p[2] >> wordBits {
        case bknPageSelectedPending:
            if m.word(bookTestVeto) != pmFalse {
                m.words(p[3] + proposedID, bookTestNoPage)
            }

        case bknPageSelected:
            book := m.word(p[3])
            id := m.word(p[3] + proposedID)

            m.words(bookTestSelected, m.send(book, bkmQueryPageWindowHWND, id, unusedParam))
    }

    return pmTrue
}

// notebookDialogMachine provides a stock notebook, a page template and
// two guest callbacks without depending on an external test application.
func notebookDialogMachine(t *testing.T) (*Machine, int, []byte) {
    t.Helper()

    m := newCallbackMachine(t, nil)
    m.imports = []boundImport{
        {flatExport: &flatExport{name: "NotebookDialog", call: notebookDialogProc}},
        {flatExport: &flatExport{name: "NotebookOwner", call: notebookOwnerProc}},
    }
    h := testNotebook(t, m, bkaMajor)
    m.procs[m.parents[h]] = trapAddress(bookTestOwnerProc)
    child := dialogItem{ID: bookTestChild, Class: wcEntryField, Style: wsVisible}

    return m, h, registryDialog([]dialogItem{child}, registryHidden)
}

// TestNotebookResourcePage checks immediate resource loading from the
// executable or a linked DLL and the page handle seen during WM_INITDLG.
func TestNotebookResourcePage(t *testing.T) {
    const (
        record = bookTestRecord
        id     = bookTestFirst
        proc   = bookTestDialogProc
        flags  = bfaPageFromDlgRes
    )

    for _, module := range []int{nullHandle, mainModule, firstDLLHandle} {
        m, h, raw := notebookDialogMachine(t)
        image := m.Image

        if module == firstDLLHandle {
            image = &Image{}
            m.Image.libraries = []library{{handle: module, image: image}}
        }

        image.resources = map[resourceID][]byte{{rtDialog, registryDialogID}: raw}

        m.words(bookTestInit, bookTestNever, id)
        m.words(record, bookTestBytes, flags, pmTrue)
        m.words(record + bpiProcedure, trapAddress(proc), registryDialogID, module, bookTestInit)

        if m.send(h, bkmSetPageInfo, id, record) != pmTrue ||
            m.send(h, bkmQueryPageInfo, id, record) != pmTrue {
            t.Fatalf("resource %#x was not accepted in module %d", registryDialogID, module)
        }

        root := m.word(record + bpiWindow)
        child := m.winWindowFromID(params{root, bookTestChild})

        if root == nullHandle || child == nullHandle || m.parents[root] != h || m.owners[root] != h ||
            m.word(bookTestInit) != bookTestOnce || m.word(bookTestInit + 2 * dwordBytes) != root ||
            m.word(bookTestInit + 3 * dwordBytes) != root || m.word(bookTestInit + 4 * dwordBytes) != child {
            t.Fatalf("resource page or child was unavailable during WM_INITDLG in module %d", module)
        }

        //the callback inserted another page, which may share the same dialog
        shared := id + 1

        m.words(record, bookTestBytes, bfaPageFromHWND)
        m.words(record + bpiWindow, root)

        if m.send(h, bkmSetPageInfo, shared, record) != pmTrue {
            t.Fatal("the second page rejected the existing application window")
        }

        m.send(h, bkmTurnToPage, id, unusedParam)
        m.collectBookPages()
        m.send(h, bkmTurnToPage, shared, unusedParam)
        m.collectBookPages()

        if m.word(bookTestInit) != bookTestOnce || m.word(bookTestSelected) != root ||
            len(m.pages[root]) != singleUnit || m.pages[root][0].Handle != child {
            t.Fatal("a page turn recreated the dialog or lost its control list")
        }
    }
}

// TestNotebookTemplateTurn verifies that a veto cannot instantiate a
// deferred template. The successful turn must initialize the dialog only
// once and publish its HWND before BKN_PAGESELECTED.
func TestNotebookTemplateTurn(t *testing.T) {
    const (
        record = bookTestRecord
        first  = bookTestFirst
        second = first + 1
        flags  = bfaPageFromDlgTemplate
    )

    m, h, raw := notebookDialogMachine(t)

    m.send(h, bkmTurnToPage, first, unusedParam)

    if m.send(h, bkmInsertPage, bookTestNoPage, bkaMajor | bkaLast << wordBits) != second {
        t.Fatal("missing second page")
    }

    m.write(bookTestTemplate, raw)
    m.words(bookTestInit, bookTestNever, second)
    m.words(record, bookTestBytes, flags, pmFalse)
    m.words(record + bpiProcedure, trapAddress(bookTestDialogProc))
    m.words(record + bpiCreation, bookTestInit, bookTestTemplate)

    if m.send(h, bkmSetPageInfo, second, record) != pmTrue ||
        m.send(h, bkmQueryPageInfo, second, record) != pmTrue || m.word(record + bpiWindow) != nullHandle ||
        m.word(bookTestInit) != bookTestNever {
        t.Fatal("a pending dialog was loaded before the first successful turn")
    }

    m.words(bookTestVeto, pmTrue)
    m.send(h, bkmTurnToPage, second, unusedParam)

    if m.books[h].active != first || m.word(bookTestInit) != bookTestNever ||
        m.send(h, bkmQueryPageWindowHWND, second, unusedParam) != nullHandle {
        t.Fatal("the vetoed turn loaded a page or changed the current selection")
    }

    m.words(bookTestVeto, pmFalse)
    m.send(h, bkmTurnToPage, second, unusedParam)

    root := m.send(h, bkmQueryPageWindowHWND, second, unusedParam)

    if root == nullHandle || m.word(bookTestSelected) != root || m.word(bookTestInit) != bookTestOnce ||
        m.send(h, bkmQueryPageInfo, second, record) != pmTrue || m.word(record + bpiWindow) != root {
        t.Fatal("the successful turn failed to initialize and announce the child dialog")
    }

    m.send(h, bkmTurnToPage, first, unusedParam)
    m.send(h, bkmTurnToPage, second, unusedParam)

    if m.word(bookTestInit) != bookTestOnce || m.send(h, bkmQueryPageWindowHWND, second, unusedParam) != root {
        t.Fatal("a repeated turn replaced the guest's original dialog")
    }
}

// TestNotebookFirstPage covers the initial automatic selection and direct
// replacement of a pending dialog by either HWND setter.
func TestNotebookFirstPage(t *testing.T) {
    const (
        id     = bookTestFirst
        record = bookTestRecord
        keep   = 0 // Keep the pending dialog for first display.
    )

    for _, replacement := range []int{keep, bkmSetPageWindowHWND, bkmSetPageInfo} {
        m, h, raw := notebookDialogMachine(t)

        m.write(bookTestTemplate, raw)
        m.words(bookTestInit, bookTestNever, id)
        m.words(record, bookTestBytes, bfaPageFromDlgTemplate, pmFalse)
        m.words(record + bpiProcedure, trapAddress(bookTestDialogProc))
        m.words(record + bpiCreation, bookTestInit, bookTestTemplate)

        if m.send(h, bkmSetPageInfo, id, record) != pmTrue {
            t.Fatal("template was rejected")
        }

        switch replacement {
            case bkmSetPageWindowHWND:
                m.send(h, replacement, id, nullHandle)

            case bkmSetPageInfo:
                m.words(record, bookTestBytes, bfaPageFromHWND)
                m.words(record + bpiWindow, nullHandle)
                m.send(h, replacement, id, record)
        }

        m.collectBookPages()
        m.collectBookPages()

        if replacement == keep {
            if m.word(bookTestInit) != bookTestOnce || m.send(h, bkmQueryPageWindowHWND, id, unusedParam) == nullHandle {
                t.Fatal("initial display failed to initialize the first page exactly once")
            }
        } else if m.word(bookTestInit) != bookTestNever || len(m.pages) != 0 {
            t.Fatalf("pending dialog survived replacement by message %#x", replacement)
        }
    }
}

// TestNotebookInvalidDialog rejects malformed records before any window
// allocation or page data update, including a bad label following a valid
// resource and a destination that ends past the mapped guest page.
func TestNotebookInvalidDialog(t *testing.T) {
    const (
        record          = bookTestRecord
        id              = bookTestFirst
        old             = 852 // Application value that must survive each rejected update.
        next            = 853
        invalid         = virtualAddressLimit - singleUnit
        origin          = bookTestTemplate
        overrun         = rasterPage + page - wordBytes
        noProcedure     = nullPointer
        dynamic         = bfaPageData | bfaPageFromDlgTemplate
        resource        = bfaPageData | bfaPageFromDlgRes
        rootItemsOffset = templateHeader + wordBytes // First DLGTITEM.cChildren.
        rootTextLength  = templateHeader + 4 * wordBytes
        missingClass    = templateHeader + 2 * wordBytes
        rootWidth       = templateHeader + 10 * wordBytes
        noWidth         = 0
    )

    m, h, raw := notebookDialogMachine(t)
    m.Image.resources = map[resourceID][]byte{{rtDialog, registryDialogID}: raw}

    m.send(h, bkmSetPageData, id, old)
    m.write(origin, raw)
    m.write(overrun, raw[:wordBytes])

    type invalidPage struct {
        name                          string
        flags, template, module, proc int
    }

    cases := []invalidPage{
        {"unmapped", dynamic, invalid, nullHandle, noProcedure},
        {"overrun", dynamic, overrun, nullHandle, noProcedure},
        {"unknown module", resource, origin, firstDLLHandle, noProcedure},
        {"bad procedure", dynamic, origin, nullHandle, invalid},
        {"unbound trap", dynamic, origin, nullHandle, trapAddress(len(m.imports))},
        {"two dialog sources", dynamic | resource, origin, nullHandle, noProcedure},
        {"also a window", dynamic | bfaPageFromHWND, origin, nullHandle, noProcedure},
        {"invalid text", resource | bfaMajorTabText, origin, nullHandle, noProcedure},
    }

    for _, test := range cases {
        m.words(record, bookTestBytes, test.flags, pmTrue, next, nullHandle, test.proc,
            registryDialogID, test.module, nullPointer, test.template)
        m.words(record + bpiMajorSize, bookTestCapacity, invalid)

        if m.send(h, bkmSetPageInfo, id, record) != pmFalse ||
            m.send(h, bkmQueryPageData, id, unusedParam) != old || len(m.pages) != 0 {
            t.Fatalf("%s left a partial page association", test.name)
        }
    }

    m.words(record, bookTestBytes, dynamic, pmTrue, next, nullHandle, noProcedure,
        registryDialogID, nullHandle, nullPointer, origin)

    for _, bad := range []struct{ offset, value int }{
        {itemsOffset, len(raw)},
        {rootItemsOffset, maxDialogChildren + 1},
        {rootItemsOffset, 2}, // The template contains only one child.
        {rootTextLength, wordMask},
        {missingClass, singleUnit},
        {rootWidth, noWidth},
    } {
        corrupt := append([]byte(nil), raw...)

        le.PutUint16(corrupt[bad.offset:], uint16(bad.value))
        m.write(origin, corrupt)

        if m.send(h, bkmSetPageInfo, id, record) != pmFalse ||
            m.send(h, bkmQueryPageData, id, unusedParam) != old || len(m.pages) != 0 {
            t.Fatalf("malformed DLGTEMPLATE field at %d was accepted", bad.offset)
        }
    }
}
