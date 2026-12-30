package pm

import (
    "slices"
    "testing"
)

// The PMWIN ordinals and WM_DRAWCLIPBOARD come from BSEORD.H and PMWIN.H.
// Keep the message identifier independent of the implementation under test.
const (
    queryViewerAPI       = "PMWIN.809"
    setViewerAPI         = "PMWIN.856"
    drawClipboardMessage = 0x0067
    viewerBitmap         = 2      // CF_BITMAP in PMWIN.H.
    viewerBitmapHandle   = 0x3344 // Opaque fixture handle, never dereferenced.
    viewerWorker         = 2      // First worker after the PM thread.
)

// clipboardObserver records synchronous viewer and owner callbacks. A viewer
// can reopen the clipboard once and request a delayed CF_TEXT payload.
type clipboardObserver struct {
    text         string
    blockedWrite int
    messages     []event
    read         bool
    data         int
    renderResult int
    renderThread int
}

// procedure services only PM clipboard messages. The viewer reads once so
// a duplicate notification remains visible without recursing indefinitely.
func (observer *clipboardObserver) procedure(m *Machine, p params) int {
    switch p[1] {
        case drawClipboardMessage, wmRenderFmt, wmDestroyClipboard:
            observer.messages = append(observer.messages, event{p[0], p[1], p[2], p[3]})

        default:
            return unhandledMessage
    }

    switch p[1] {
        case drawClipboardMessage:
            if observer.read {
                observer.read = false

                if m.winOpenClipbrd(params{pmAnchor}) == pmTrue {
                    observer.data = m.winQueryClipbrdData(params{pmAnchor, cfText})

                    if observer.data != nullPointer {
                        observer.text = m.text(observer.data)
                    }

                    m.winCloseClipbrd(params{pmAnchor})
                }
            }

        case wmRenderFmt:
            observer.renderThread = m.workerID

            if m.workerID != m.clipboard.thread {
                observer.blockedWrite = m.winSetClipbrdData(params{pmAnchor, viewerBitmapHandle, viewerBitmap, cfiHandle})
            }

            observer.renderResult = m.winSetClipbrdData(params{pmAnchor, rasterPage, cfText, cfiPointer | cfiOwnerFree})
    }

    return unusedParam
}

// machine registers the current client as the viewer and closes the
// unchanged clipboard. The real guest trampoline runs every callback.
func (observer *clipboardObserver) machine(t *testing.T) *Machine {
    t.Helper()

    const slot = 0 // The sole imported window procedure in this fixture.

    m := newCallbackMachine(t, nil)
    m.imports = []boundImport{{flatExport: &flatExport{name: "ClipboardObserver", call: observer.procedure}}}
    m.procs[m.clientHWND] = trapAddress(slot)

    if m.winOpenClipbrd(params{pmAnchor}) != pmTrue ||
        callOrdinal(t, m, setViewerAPI, pmAnchor, m.clientHWND) != pmTrue ||
        m.winCloseClipbrd(params{pmAnchor}) != pmTrue || len(observer.messages) != 0 {
        t.Fatal("registration failed or notified the viewer without a change")
    }

    return m
}

// TestClipboardViewerRegistration checks the open-thread rule, one viewer
// per guest, failed replacement, and release without creating a new viewer.
func TestClipboardViewerRegistration(t *testing.T) {
    m, other := newAPIMachine(t), newAPIMachine(t)
    first, second, invalid := m.clientHWND, m.frameHWND, m.next()

    if callOrdinal(t, m, queryViewerAPI, pmAnchor) != nullHandle ||
        callOrdinal(t, m, setViewerAPI, pmAnchor, first) != pmFalse ||
        m.winOpenClipbrd(params{pmAnchor}) != pmTrue ||
        callOrdinal(t, m, "PMWIN.Win32SetClipbrdViewer", pmAnchor, first) != pmTrue ||
        callOrdinal(t, m, setViewerAPI, pmAnchor, invalid) != pmFalse ||
        m.takePMError(false) & wordMask != pmerrInvalidHWND ||
        callOrdinal(t, m, queryViewerAPI, pmAnchor) != first {
        t.Fatal("invalid viewer changed registration or did not report PMERR_INVALID_HWND")
    }

    m.workerID = viewerWorker

    if callOrdinal(t, m, setViewerAPI, pmAnchor, second) != pmFalse ||
        m.winCloseClipbrd(params{pmAnchor}) != pmFalse ||
        callOrdinal(t, m, queryViewerAPI, pmAnchor) != first {
        t.Fatal("another thread altered the open clipboard")
    }

    m.workerID = mainThreadID

    if callOrdinal(t, m, setViewerAPI, pmAnchor, second) != pmTrue ||
        m.winCloseClipbrd(params{pmAnchor}) != pmTrue ||
        callOrdinal(t, m, "PMWIN.Win32QueryClipbrdViewer", pmAnchor) != second ||
        callOrdinal(t, other, queryViewerAPI, pmAnchor) != nullHandle {
        t.Fatal("viewer replacement or machine isolation failed")
    }

    if m.winOpenClipbrd(params{pmAnchor}) != pmTrue ||
        callOrdinal(t, m, setViewerAPI, pmAnchor, nullHandle) != pmFalse ||
        m.winCloseClipbrd(params{pmAnchor}) != pmTrue ||
        callOrdinal(t, m, queryViewerAPI, pmAnchor) != nullHandle {
        t.Fatal("NULLHANDLE must release the viewer without establishing another")
    }
}

// TestClipboardViewerClose checks coalescing and a nested read between two
// document frames. Only the owner renders, and only the viewer redraws.
func TestClipboardViewerClose(t *testing.T) {
    observer := clipboardObserver{read: true}
    m := observer.machine(t)
    viewer := m.clientHWND
    proc := m.procs[viewer]

    m.pushFrame()

    owner := m.clientHWND
    m.procs[owner] = proc

    if m.winOpenClipbrd(params{pmAnchor}) != pmTrue ||
        m.winSetClipbrdOwner(params{pmAnchor, owner}) != pmTrue ||
        m.winSetClipbrdData(params{pmAnchor, nullHandle, cfText, cfiPointer}) != pmFalse ||
        m.winQueryClipbrdFmtInfo(params{pmAnchor, cfText, nullPointer}) != pmTrue ||
        m.winSetClipbrdData(params{pmAnchor, viewerBitmapHandle, viewerBitmap, cfiHandle}) != pmTrue ||
        len(observer.messages) != 0 {
        t.Fatal("publication failed or called the viewer before close")
    }

    want := []event{
        {viewer, drawClipboardMessage, unusedParam, unusedParam},
        {owner, wmRenderFmt, cfText, unusedParam},
    }

    if m.winCloseClipbrd(params{pmAnchor}) != pmTrue || !slices.Equal(observer.messages, want) ||
        observer.data != rasterPage || observer.renderResult != pmTrue || m.clipboard.opened ||
        m.clientHWND != owner {
        t.Fatalf("viewer could not read once across frames: %+v", observer)
    }

    if m.winOpenClipbrd(params{pmAnchor}) != pmTrue ||
        m.winQueryClipbrdData(params{pmAnchor, cfText}) != rasterPage ||
        m.winCloseClipbrd(params{pmAnchor}) != pmTrue || !slices.Equal(observer.messages, want) {
        t.Fatal("a read rendered or notified twice")
    }

    want = append(want, event{owner, wmDestroyClipboard, unusedParam, unusedParam})

    if m.winOpenClipbrd(params{pmAnchor}) != pmTrue || m.winEmptyClipbrd(params{pmAnchor}) != pmTrue ||
        !slices.Equal(observer.messages, want) || m.winQueryClipbrdOwner(params{pmAnchor}) != nullHandle {
        t.Fatalf("emptying did not notify only the previous owner: %v", observer.messages)
    }

    want = append(want, event{viewer, drawClipboardMessage, unusedParam, unusedParam})

    if m.winCloseClipbrd(params{pmAnchor}) != pmTrue || !slices.Equal(observer.messages, want) {
        t.Fatal("the viewer did not see the cleared clipboard on close")
    }
}

// TestClipboardViewerRejected ensures invalid writes, a missing delayed
// owner and an already empty clipboard never schedule a redraw.
func TestClipboardViewerRejected(t *testing.T) {
    observer := clipboardObserver{}
    m := observer.machine(t)

    if m.winOpenClipbrd(params{pmAnchor}) != pmTrue ||
        m.winSetClipbrdData(params{pmAnchor, rasterPage, noClipFormat, cfiPointer}) != pmFalse ||
        m.takePMError(false) & wordMask != pmerrInvalidIntegerAtom ||
        m.winSetClipbrdData(params{pmAnchor, rasterPage, cfText, cfiHandle | cfiPointer}) != pmFalse ||
        m.takePMError(false) & wordMask != pmerrInvalidFlag ||
        m.winSetClipbrdData(params{pmAnchor, nullHandle, cfText, cfiPointer}) != pmFalse ||
        m.winQueryClipbrdFmtInfo(params{pmAnchor, cfText, nullPointer}) != pmFalse ||
        m.winEmptyClipbrd(params{pmAnchor}) != pmTrue || m.winCloseClipbrd(params{pmAnchor}) != pmTrue ||
        len(observer.messages) != 0 {
        t.Fatal("unsupported publication disturbed the viewer")
    }
}

// TestClipboardViewerLifetime keeps viewer and owner teardown independent.
// A surviving immediate format remains readable after its owner goes away.
func TestClipboardViewerLifetime(t *testing.T) {
    observer := clipboardObserver{}
    m := observer.machine(t)
    owner, viewer := m.next(), m.next()

    for _, hwnd := range []int{owner, viewer} {
        m.parents[hwnd] = m.clientHWND
        m.procs[hwnd] = m.procs[m.clientHWND]
    }

    if m.winOpenClipbrd(params{pmAnchor}) != pmTrue ||
        callOrdinal(t, m, setViewerAPI, pmAnchor, viewer) != pmTrue ||
        m.winSetClipbrdOwner(params{pmAnchor, owner}) != pmTrue ||
        m.winSetClipbrdData(params{pmAnchor, viewerBitmapHandle, viewerBitmap, cfiHandle}) != pmTrue ||
        m.winSetClipbrdData(params{pmAnchor, nullHandle, cfText, cfiPointer}) != pmFalse ||
        m.winQueryClipbrdFmtInfo(params{pmAnchor, cfText, nullPointer}) != pmTrue ||
        m.winDestroyWindow(params{owner}) != pmTrue ||
        m.winQueryClipbrdOwner(params{pmAnchor}) != nullHandle ||
        callOrdinal(t, m, queryViewerAPI, pmAnchor) != viewer ||
        m.winQueryClipbrdData(params{pmAnchor, viewerBitmap}) != viewerBitmapHandle ||
        m.winQueryClipbrdData(params{pmAnchor, cfText}) != nullHandle {
        t.Fatal("owner teardown lost data, the viewer or the delayed-render guard")
    }

    if m.winDestroyWindow(params{viewer}) != pmTrue ||
        callOrdinal(t, m, queryViewerAPI, pmAnchor) != nullHandle ||
        m.winCloseClipbrd(params{pmAnchor}) != pmTrue || len(observer.messages) != 0 {
        t.Fatal("destroying a viewer restored its predecessor or delivered a stale message")
    }
}

// TestClipboardViewerWorker opens on a worker and asks the PM owner for
// delayed data. The response must not lead to a second viewer notification.
func TestClipboardViewerWorker(t *testing.T) {
    observer := clipboardObserver{}
    m := observer.machine(t)
    owner := m.clientHWND

    if m.winOpenClipbrd(params{pmAnchor}) != pmTrue ||
        m.winSetClipbrdOwner(params{pmAnchor, owner}) != pmTrue ||
        m.winSetClipbrdData(params{pmAnchor, nullHandle, cfText, cfiPointer}) != pmFalse ||
        m.winQueryClipbrdFmtInfo(params{pmAnchor, cfText, nullPointer}) != pmTrue ||
        m.winCloseClipbrd(params{pmAnchor}) != pmTrue {
        t.Fatal("could not advertise delayed text")
    }

    m.workerTIB = workerBase
    m.mainSP = m.reg(sp)
    m.workerID = viewerWorker
    want := []event{
        {owner, drawClipboardMessage, unusedParam, unusedParam},
        {owner, wmRenderFmt, cfText, unusedParam},
    }

    if m.winOpenClipbrd(params{pmAnchor}) != pmTrue ||
        m.winQueryClipbrdData(params{pmAnchor, cfText}) != rasterPage ||
        m.winCloseClipbrd(params{pmAnchor}) != pmTrue ||
        m.workerID != viewerWorker || observer.renderThread != mainThreadID || observer.blockedWrite != pmFalse ||
        !slices.Equal(observer.messages, want) {
        t.Fatalf("delayed rendering did not return to the worker: %+v", observer)
    }
}

// TestClipboardViewerEditor keeps the host draft separate. Only the guest
// MLE's copy operation publishes the selected text and redraws the viewer.
func TestClipboardViewerEditor(t *testing.T) {
    const (
        editorID  = 19 // A synthetic WC_MLE child of the viewer.
        origin    = 0  // Lower-left corner of the PM client.
        selection = "copied"
        document  = "A " + selection
        start     = len(document) - len(selection)
    )

    observer := clipboardObserver{read: true}
    m := observer.machine(t)
    editor := m.addSystemControl(editorID, wcMLE, wsVisible, "", origin, origin, apiSurfaceExtent, apiSurfaceExtent)

    m.putText(rasterPage, document, page)

    if m.winSetWindowText(params{editor, rasterPage}) != pmTrue {
        t.Fatal("could not initialize the guest editor")
    }

    var layout EditorLayout

    field := m.Canvas().Fields[0]
    draft := EditorDraft{Text: "a host-side edit"}

    if !layout.Update(m.Presentation, field, draft, logicalDPI) ||
        m.winQueryClipbrdFmtInfo(params{pmAnchor, cfText, nullPointer}) != pmFalse || len(observer.messages) != 0 {
        t.Fatal("the host draft modified the guest clipboard")
    }

    m.send(editor, mlmSetSel, len(document), start)

    want := []event{{m.clientHWND, drawClipboardMessage, unusedParam, unusedParam}}

    if m.send(editor, mlmCopy, unusedParam, unusedParam) != len(selection) ||
        !slices.Equal(observer.messages, want) || observer.text != selection {
        t.Fatalf("the guest viewer did not see one copy: %+v", observer)
    }
}
