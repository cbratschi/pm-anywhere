package pm

import "testing"

// TestWindowOwner changes the owner of a stock button without changing
// its parent. Check synchronous BM_CLICK and queued keyboard delivery,
// then disown the control and leave the host queue accessible.
func TestWindowOwner(t *testing.T) {
    const (
        setOwner    = "PMWIN.864"
        queryWindow = "PMWIN.834"
        fromID      = "PMWIN.899"
        firstID     = 0x5262 // Distinct windows outside system ID ranges.
        secondID    = 0x5263
        buttonID    = 0xc2a4
        missing     = 0x7238 // No such HWND in the fixture.
        observer    = 0      // Only synthetic window procedure in this import table.
        single      = 1      // Each activation sends a single WM_COMMAND.
    )

    m := newCallbackMachine(t, nil)
    parent := m.clientHWND
    first := m.addSystemControl(firstID, wcStatic, ssText, "", 0, 0, registryWidth, registryHeight)
    second := m.addSystemControl(secondID, wcStatic, ssText, "", 0, 0, registryWidth, registryHeight)
    button := m.winCreateWindow(params{
        parent, systemClassPrefix | wcButton, nullPointer, wsVisible | bsPushButton,
        0, 0, registryWidth, registryHeight, first, hwndTop, buttonID,
    })
    c := m.controls[button]

    var received []event

    capture := func(_ *Machine, p params) int {
        received = append(received, event{p[0], p[1], p[2], p[3]})

        return unhandledMessage
    }

    m.imports = []boundImport{{flatExport: &flatExport{name: "OwnerObserver", call: capture}}}

    for _, h := range []int{parent, first, second} {
        m.procs[h] = trapAddress(observer)
    }

    query := func() int {
        return callOrdinal(t, m, queryWindow, button, qwOwner)
    }

    if query() != first || callOrdinal(t, m, fromID, first, buttonID) != button ||
        callOrdinal(t, m, setOwner, button, second) != pmTrue || query() != second ||
        callOrdinal(t, m, queryWindow, button, qwParent) != parent ||
        callOrdinal(t, m, fromID, parent, buttonID) != button ||
        callOrdinal(t, m, fromID, first, buttonID) != nullHandle ||
        callOrdinal(t, m, fromID, second, buttonID) != button || c.owner != second {
        t.Fatal("owner lookup lost the parent or retained the old owner")
    }

    for _, change := range []pair{{missing, first}, {button, missing}} {
        if callOrdinal(t, m, setOwner, change[0], change[1]) != pmFalse ||
            m.takePMError(false) & wordMask != pmerrInvalidHWND || query() != second {
            t.Fatal("an invalid owner change modified a real control")
        }
    }

    m.send(button, bmClick, unusedParam, unusedParam)
    m.postControl(m.pushNotification(c.dialogItem, false))

    want := event{second, command, buttonID, cmdSrcPushButton}

    if len(received) != single || received[0] != want ||
        len(m.queue) != single || m.queue[0].event != want {
        t.Fatalf("owner received %v synchronously and %v through the queue", received, queuedEvents(m.queue))
    }

    if callOrdinal(t, m, setOwner, button, nullHandle) != pmTrue ||
        query() != nullHandle || c.owner != nullHandle ||
        callOrdinal(t, m, fromID, second, buttonID) != nullHandle {
        t.Fatal("WinSetOwner did not disown the window")
    }

    m.send(button, bmClick, unusedParam, unusedParam)
    m.postControl(m.pushNotification(c.dialogItem, false))

    if len(received) != single || len(m.queue) != single {
        t.Fatal("a disowned button sent a notification")
    }
}

// TestOwnerAcrossFrames keeps ownership queries local to the addressed
// presentation, even when its window belongs to a suspended document.
func TestOwnerAcrossFrames(t *testing.T) {
    const (
        id     = 0x5a13 // Synthetic control in a second client.
        origin = 0      // Lower-left client origin.
    )

    m := &Machine{Presentation: newPresentation()}
    previous := newPresentation()
    previous.frameHWND, previous.clientHWND = m.next(), m.next()
    previous.serial = previous.clientHWND
    m.previous = previous
    control := previous.addSystemControl(id, wcEntryField, wsVisible, "", origin, origin, registryWidth, registryHeight)

    if m.winSetOwner(params{control, m.clientHWND}) != pmTrue ||
        m.winQueryWindow(params{control, qwOwner}) != m.clientHWND ||
        m.winWindowFromID(params{m.clientHWND, id}) != control ||
        m.owners[control] != nullHandle || previous.controls[control].owner != m.clientHWND {
        t.Fatal("the owner was stored on the wrong document")
    }

    if m.winSetOwner(params{previous.clientHWND, previous.frameHWND}) != pmTrue ||
        previous.clientOwner != previous.frameHWND || m.clientOwner != nullHandle {
        t.Fatal("changing an inactive client changed the active command target")
    }
}
