package pm

import (
    "slices"
    "testing"
)

// The test procedure and its dialog data share one mapped guest page.
// Keep the template, creation record and callback stack disjoint.
const (
    createDialogAPI  = "PMWIN.922"        // WinCreateDlg.
    processDialogAPI = "PMWIN.796"        // WinProcessDlg.
    dialogProcSlot   = 0                  // First test callback.
    ownerProcSlot    = dialogProcSlot + 1 // Default PM handling for the dialog owner.
    dialogData       = rasterPage + page / 4
    dialogRecord     = rasterPage + page / 2
    recordedWindow   = dialogRecord + dwordBytes // WM_INITDLG HWND and its two packed arguments.
    recordedFocus    = recordedWindow + dwordBytes
    recordedData     = recordedFocus + dwordBytes
    dialogBuffer     = recordedData + dwordBytes
    createArgs       = 5                            // WinCreateDlg arguments in PMWIN.H.
    initReply        = 0x1234abcd                   // WinDismissDlg accepts the full ULONG.
    untouchedReply   = 0                            // No early dismissal in WM_INITDLG.
    fieldOrdinal     = 1                            // First packed child, following the root.
    focusIndex       = 5 * wordBytes                // DLGTEMPLATE.iItemFocus.
    rootStyle        = templateHeader + 6 * wordBytes // DLGTITEM.flStyle on the first record.
)

// recordDialogInit records the focus proposal and the unmodified caller
// pointer. A nonzero reply exercises dismissal inside WM_INITDLG.
func recordDialogInit(m *Machine, p params) int {
    if p[1] != wmInitDlg {
        return m.winDefDlgProc(p)
    }

    m.words(recordedWindow, p[0], p[2], p[3])

    if early := m.word(dialogRecord); early != untouchedReply {
        m.winDismissDlg(params{p[0], early})
    }

    return pmFalse
}

// templateMachine supplies an ordinary parent, a callable dialog procedure
// and an initially hidden entry dialog with one explicit focus target.
func templateMachine(t *testing.T, early int) (*Machine, params) {
    t.Helper()

    const plain = 0 // Explicit dimensions without ES_AUTOSIZE.

    m := newCallbackMachine(t, []byte{nearReturn})
    m.budget = interactiveCallLimit // Includes default processing of repeated owner messages.
    m.imports = []boundImport{
        {flatExport: &flatExport{name: "TemplateInit", call: recordDialogInit}},
        {flatExport: &flatExport{name: "TemplateOwner", call: (*Machine).winDefWindowProc}},
    }
    m.procs[m.clientHWND] = trapAddress(ownerProcSlot)
    entry := autoFieldDialog(autoFieldText, autoFieldWidth, autoFieldHeight, plain | wsVisible | wsTabStop)

    le.PutUint16(entry[focusIndex:], fieldOrdinal)
    le.PutUint32(entry[rootStyle:], registryHidden)
    m.write(dialogData, entry)
    m.words(dialogRecord, early)

    return m, params{hwndDesktop, m.clientHWND, trapAddress(dialogProcSlot), dialogData, dialogRecord}
}

// TestClientDialogTree verifies that modeless dialogs belong to their
// parent's client tree. Closing the outer one must leave the frame intact.
func TestClientDialogTree(t *testing.T) {
    m, args := templateMachine(t, untouchedReply)
    frame := m.Presentation
    client := m.clientHWND
    parent := client
    outer := nullHandle

    const depth = 2 // Direct client child and a second template nested inside it.

    for range depth {
        args[0], args[1] = parent, parent
        root := callOrdinal(t, m, createDialogAPI, args[:createArgs]...)
        field := m.winWindowFromID(params{root, autoFieldID})

        if root == nullHandle || m.Presentation != frame || m.templateWindow ||
            m.windowParent(root) != parent || m.word(recordedWindow) != root ||
            field == nullHandle || m.windowParent(field) != root || !m.isDescendant(field, client) {
            t.Fatalf("dialog %#x or entry %#x escaped client %#x", root, field, client)
        }

        if parent == client {
            outer = root
        }

        parent = root
    }

    m.destroyWindow(outer)

    if m.liveWindow(parent) || m.liveWindow(outer) || !m.liveWindow(client) || m.Presentation != frame {
        t.Fatal("destroying a child dialog left a detached window or destroyed its frame")
    }
}

// TestWorkerDialogBox checks that a worker's template and its modal wait
// share a frame and return to the original owner after one dismissal.
func TestWorkerDialogBox(t *testing.T) {
    const dialogWorker = mainThreadID + 1 // First secondary thread in this test.

    m, args := templateMachine(t, untouchedReply)
    owner := m.Presentation
    template := autoFieldDialog(autoFieldText, autoFieldWidth, autoFieldHeight, wsVisible)
    m.Image.resources = map[resourceID][]byte{{rtDialog, registryDialogID}: template}
    m.workerID = dialogWorker
    visited := false
    m.yieldUI = func(error) bool {
        if visited || !m.Modal() || !m.templateWindow || m.previous != owner {
            t.Fatal("worker dialog lost its modal frame")
        }

        visited = true

        m.post(event{m.clientHWND, command, didOK, cmdSrcPushButton})

        return true
    }

    reply := m.winDlgBox(params{hwndDesktop, owner.clientHWND, args[2], nullHandle, registryDialogID})

    if !visited || reply != didOK || m.Presentation != owner || m.Modal() ||
        m.winIsWindowEnabled(params{owner.clientHWND}) != pmTrue {
        t.Fatal("worker dialog did not restore its owner and return the button result")
    }
}

// TestCreateDialogParameters verifies the packed ABI, early dismissal
// and the owner chosen from the caller's ancestry across presentations.
func TestCreateDialogParameters(t *testing.T) {
    m, args := templateMachine(t, initReply)
    owner := m.Presentation
    root := callOrdinal(t, m, createDialogAPI, args[:createArgs]...)
    child := m.winWindowFromID(params{root, autoFieldID})

    if root == nullHandle || root != m.clientHWND || child == nullHandle ||
        m.word(recordedWindow) != root || m.word(recordedFocus) != child ||
        m.word(recordedData) != dialogRecord || m.focus == child ||
        m.winQueryWindow(params{root, qwOwner}) != owner.frameHWND ||
        m.winQueryWindow(params{root, qwParent}) != hwndDesktop ||
        m.winQueryWindowUShort(params{root, qwsID}) != registryDialogID {
        t.Fatal("the caller's template, owner or initialization record was lost")
    }

    m.words(dialogData, unusedParam)

    m.yieldUI = func(error) bool {
        t.Fatal("a dismissed dialog requested more user input")

        return false
    }

    if callOrdinal(t, m, processDialogAPI, root) != initReply ||
        m.Presentation != owner || m.winIsWindowVisible(params{root}) != pmFalse ||
        m.winQueryWindowUShort(params{root, qwsFlags}) & ffDlgDismissed == 0 ||
        m.winQueryWindowUShort(params{root, qwsResult}) != initReply & wordMask ||
        m.winWindowFromID(params{root, autoFieldID}) != child ||
        m.winQueryWindowTextLength(params{child}) != len(autoFieldText) {
        t.Fatal("early dismissal destroyed the window or truncated the reply")
    }
}

// TestProcessDialogAgain keeps a hidden template alive across two modal
// calls. Both the parent and its hidden child remain addressable.
func TestProcessDialogAgain(t *testing.T) {
    const (
        updated     = "edited while hidden"
        capacity    = 64 // Bytes in the caller's query buffer, including NUL.
        clear       = 0  // Clear only FF_DLGDISMISSED before a second wait.
        oneDocument = 1
    )

    m, args := templateMachine(t, untouchedReply)
    owner := m.Presentation
    root := m.winCreateDlg(args)
    child := m.winWindowFromID(params{root, autoFieldID})

    if child == nullHandle || m.focus != child || m.winIsWindowVisible(params{root}) != pmFalse {
        t.Fatal("the hidden template did not propose its entry")
    }

    m.write(dialogBuffer, []byte(updated + "\x00"))

    for _, reply := range []int{didOK, didCancel} {
        visited := false
        m.yieldUI = func(error) bool {
            if visited || !m.Modal() || m.clientHWND != root || m.winIsWindowVisible(params{root}) != pmTrue ||
                m.winIsWindowEnabled(params{owner.clientHWND}) != pmFalse {
                t.Fatal("unexpected modal presentation")
            }

            visited = true

            m.winSetWindowText(params{owner.clientHWND, dialogBuffer})
            m.post(event{root, command, reply, cmdSrcPushButton})

            return true
        }

        if callOrdinal(t, m, processDialogAPI, root) != reply || !visited ||
            owner != m.Presentation || owner.focus != owner.clientHWND || len(m.Frames()) != oneDocument ||
            m.winIsWindowEnabled(params{owner.frameHWND}) != pmTrue || m.titles[owner.clientHWND] != updated ||
            m.winIsWindow(params{pmAnchor, child}) != pmTrue || m.winIsWindowVisible(params{child}) != pmFalse {
            t.Fatal("the modal wait did not retain the dialog or restore its owner")
        }

        m.winSetDlgItemText(params{root, autoFieldID, dialogBuffer})
        m.words(dialogBuffer, unusedParam)

        if m.winQueryDlgItemText(params{root, autoFieldID, capacity, dialogBuffer}) != len(updated) ||
            m.queueText(dialogBuffer) != updated || m.winWindowFromID(params{root, autoFieldID}) != child {
            t.Fatal("a hidden window lost its entry or read another window's text")
        }

        m.winSetWindowBits(params{root, qwsFlags, clear, ffDlgDismissed})
    }

    if m.winDestroyWindow(params{root}) != pmTrue || m.winIsWindow(params{pmAnchor, root}) != pmFalse ||
        m.winIsWindow(params{pmAnchor, child}) != pmFalse || m.Presentation != owner ||
        len(m.dismissed.windows) != 0 {
        t.Fatal("WinDestroyWindow did not free the retained dialog and its controls")
    }
}

// TestTemplateOwnerDestruction checks implicit cleanup when the parent is
// destroyed and repeated dismissal before visibility in the presence of quit.
func TestTemplateOwnerDestruction(t *testing.T) {
    m, args := templateMachine(t, untouchedReply)
    owner := m.Presentation
    root := m.winCreateDlg(args)
    stop := event{nullHandle, quit, unusedParam, unusedParam}

    m.yieldUI = func(error) bool {
        t.Fatal("WM_QUIT did not end the modal wait")

        return false
    }

    m.post(stop)

    if m.winProcessDlg(params{root}) != didCancel || owner != m.Presentation ||
        !slices.Contains(queuedEvents(m.queue), stop) || !m.messageFrame(root).liveWindow(root) {
        t.Fatal("the owner lost WM_QUIT or the dismissed window")
    }

    m.winDestroyWindow(params{owner.frameHWND})

    if len(owner.dismissed.windows) != 0 || m.winIsWindow(params{pmAnchor, root}) != pmFalse {
        t.Fatal("an owned template outlived its owner")
    }
}

// TestCreateDialogRejectsBadInput checks all arguments before exposing
// any new windows, invoking guest code or changing the active document.
func TestCreateDialogRejectsBadInput(t *testing.T) {
    const (
        badWindow = 0xff11 // Unallocated window handle.
        truncated = rasterPage + page - wordBytes
        badCode   = rasterPage + 2 * page // Outside the mapped guest object.
    )

    m, args := templateMachine(t, untouchedReply)
    owner := m.Presentation
    serial := owner.serial

    m.putShort(truncated, templateHeader)

    for _, test := range []params{
        {badWindow, args[1], args[2], dialogData},
        {args[0], badWindow, args[2], dialogData},
        {args[0], args[1], badCode, dialogData},
        {args[0], args[1], args[2], nullPointer},
        {args[0], args[1], args[2], truncated},
    } {
        if m.winCreateDlg(test) != nullHandle || m.Presentation != owner || owner.serial != serial ||
            m.word(recordedWindow) != nullHandle {
            t.Fatal("invalid input changed the current presentation")
        }
    }
}
