package pm

import (
    "slices"
    "testing"
)

// TestDestroyRelations observes the parent while both an ordinary child
// and an independently parented owned popup still exist. Its WM_DESTROY
// handler can disown another popup and explicitly remove a child.
func TestDestroyRelations(t *testing.T) {
    const (
        destroyAPI = "PMWIN.728"
        observer   = 0      // Only imported guest callback.
        idBase     = 0x5731 // Synthetic controls outside the FID_* range.
        origin     = 0      // Local lower-left corner.
    )

    m := newCallbackMachine(t, nil)
    owner := m.addSystemControl(idBase, wcStatic, ssText, "", origin, origin, registryWidth, registryHeight)
    add := func(parent, target, id int) int {
        return m.winCreateWindow(params{
            parent, systemClassPrefix | wcStatic, nullPointer, registryHidden,
            origin, origin, registryWidth, registryHeight, target, hwndTop, id,
        })
    }

    child := add(owner, m.clientHWND, idBase + 1)
    grandchild := add(child, child, idBase + 2)
    removed := add(owner, owner, idBase + 3)
    popup := add(hwndDesktop, owner, idBase + 4)
    nested := add(hwndDesktop, popup, idBase + 5)
    kept := add(hwndDesktop, owner, idBase + 6)
    moved := add(owner, owner, idBase + 8)
    sibling := add(m.clientHWND, m.clientHWND, idBase + 7)
    expected := []int{owner, child, grandchild, removed, popup, nested}
    observed := make([]int, 0, len(expected))

    capture := func(m *Machine, p params) int {
        if p[1] != destroy {
            return unhandledMessage
        }

        h := p[0]
        observed = append(observed, h)

        if h == owner {
            if m.winIsWindowVisible(params{owner}) != pmFalse ||
                !m.liveWindow(child) || !m.liveWindow(popup) ||
                m.winWindowFromID(params{owner, idBase + 1}) != child {
                t.Fatal("the owner's children were unavailable in WM_DESTROY")
            }

            if m.winSetOwner(params{kept, nullHandle}) != pmTrue ||
                m.winSetParent(params{moved, m.clientHWND}) != pmTrue ||
                m.winSetOwner(params{moved, m.clientHWND}) != pmTrue ||
                m.winDestroyWindow(params{removed}) != pmTrue {
                t.Fatal("the owner could not release windows from WM_DESTROY")
            }
        }

        return unhandledMessage
    }

    m.imports = []boundImport{{flatExport: &flatExport{name: "DestroyObserver", call: capture}}}

    for _, h := range expected {
        m.procs[h] = trapAddress(observer)
    }

    m.capture = nested
    m.focus = popup

    if callOrdinal(t, m, destroyAPI, owner) != pmTrue {
        t.Fatal("destroying a live window failed")
    }

    if len(observed) != len(expected) || observed[0] != owner ||
        slices.Index(observed, child) >= slices.Index(observed, grandchild) ||
        slices.Index(observed, popup) >= slices.Index(observed, nested) {
        t.Fatalf("unexpected WM_DESTROY order %v", observed)
    }

    for _, h := range expected {
        if !slices.Contains(observed, h) || m.liveWindow(h) ||
            m.controls[h] != nil || m.owners[h] != nullHandle {
            t.Fatalf("window %d survived its parent or owner", h)
        }
    }

    if !m.liveWindow(kept) || !m.liveWindow(moved) || !m.liveWindow(sibling) ||
        m.capture != nullHandle ||
        m.focus == popup || m.winWindowFromID(params{m.clientHWND, idBase}) != nullHandle {
        t.Fatal("destruction kept a stale binding or discarded an unrelated window")
    }

    if callOrdinal(t, m, destroyAPI, owner) != pmFalse || m.takePMError(false) & wordMask != pmerrInvalidHWND {
        t.Fatal("a second destroy did not report an invalid HWND")
    }
}

// TestDestroyFrameOrder verifies that WM_DESTROY reaches the frame before
// its client. The client in turn can still inspect its own children.
func TestDestroyFrameOrder(t *testing.T) {
    const (
        observer = 0      // Only imported guest callback.
        fieldID  = 0x5663 // Synthetic field ID.
        origin   = 0      // Client origin.
    )

    m := newCallbackMachine(t, nil)
    child := m.addSystemControl(fieldID, wcEntryField, wsVisible, "Child", origin, origin, registryWidth, registryHeight)
    wanted := []int{m.frameHWND, m.clientHWND, child}

    var trace []int

    capture := func(m *Machine, p params) int {
        if p[1] == destroy {
            trace = append(trace, p[0])

            if p[0] == m.frameHWND && !m.liveWindow(m.clientHWND) ||
                p[0] == m.clientHWND && !m.liveWindow(child) {
                t.Fatal("a child's callback preceded its parent")
            }
        }

        return unhandledMessage
    }

    m.imports = []boundImport{{flatExport: &flatExport{name: "FrameObserver", call: capture}}}

    for _, h := range wanted {
        m.procs[h] = trapAddress(observer)
    }

    m.destroyWindow(m.frameHWND)

    if !slices.Equal(trace, wanted) {
        t.Fatalf("WM_DESTROY order %v, expected %v", trace, wanted)
    }
}

// TestDestroyAcrossFrames retires an owned popup belonging to a different
// presentation without transferring input or closing the other document.
func TestDestroyAcrossFrames(t *testing.T) {
    const (
        ownerID = 0x6e11 // Distinct document and popup IDs.
        popupID = 0x6e12
        origin  = 0 // Client origin.
    )

    m := newAPIMachine(t)
    m.workerFrame = false
    document := m.Presentation
    popup := m.addSystemControl(popupID, wcStatic, ssText, "", origin, origin, registryWidth, registryHeight)

    m.pushFrame()

    front := m.Presentation
    owner := m.addSystemControl(ownerID, wcStatic, ssText, "", origin, origin, registryWidth, registryHeight)

    if m.winSetOwner(params{popup, owner}) != pmTrue || m.winDestroyWindow(params{owner}) != pmTrue ||
        document.liveWindow(popup) || !document.liveWindow(document.clientHWND) ||
        m.Presentation != front || !m.liveWindow(m.clientHWND) {
        t.Fatal("owned window survived or destruction switched documents")
    }
}

// TestDestroyBorderClient verifies that a dialog border alone does not
// turn a program-built child hierarchy into a resource-owned frame.
func TestDestroyBorderClient(t *testing.T) {
    const (
        fieldID = 0x69ab // Synthetic child in a WinCreateStdWindow client.
        origin  = 0      // Client origin.
    )

    m := newAPIMachine(t)
    m.workerFrame = false
    m.frameFlags = fcfDlgBorder
    h := m.childWindow(params{
        m.clientHWND, systemClassPrefix | wcEntryField, nullPointer, wsVisible,
        origin, origin, registryWidth, registryHeight, m.clientHWND, hwndTop, fieldID,
    })

    if !m.standardDialogFrame() || !m.liveWindow(h) {
        t.Fatal("could not create a control in the dialog-bordered frame")
    }

    m.destroyWindow(m.clientHWND)

    if m.liveWindow(h) || !m.liveWindow(m.frameHWND) {
        t.Fatal("the client left its child behind or destroyed the independent frame")
    }
}

// TestDestroyPresentationSpace covers a guest that explicitly returns its
// WinGetPS handle inside WM_DESTROY. PM releases remaining spaces on return.
func TestDestroyPresentationSpace(t *testing.T) {
    const (
        observer = 0      // Only imported guest callback.
        labelID  = 0x47c1 // Static child with a retained presentation space.
        origin   = 0      // Dialog origin.
    )

    m := newCallbackMachine(t, nil)
    h := m.addSystemControl(labelID, wcStatic, ssText, "Shared", origin, origin, registryWidth, registryHeight)
    retained := m.winGetPS(params{h})
    leftover := m.winGetPS(params{h})

    if retained == nullHandle || leftover == nullHandle || retained == leftover {
        t.Fatal("could not borrow two independent presentation spaces")
    }

    released := false

    capture := func(m *Machine, p params) int {
        if p[1] == destroy {
            released = m.winReleasePS(params{retained}) == pmTrue
        }

        return unhandledMessage
    }

    m.imports = []boundImport{{flatExport: &flatExport{name: "PSObserver", call: capture}}}
    m.procs[h] = trapAddress(observer)

    m.destroyWindow(h)

    if !released || len(m.cachedSpaces) != 0 {
        t.Fatal("a borrowed presentation space expired before WM_DESTROY or survived its return")
    }
}

// TestDestroyDuplicateIDs preserves the frontmost remaining control when
// two siblings share an ID. The retired control must also stop painting.
func TestDestroyDuplicateIDs(t *testing.T) {
    const (
        sharedID = wordMask // Conventional static label ID, shared by both labels.
        origin   = 0        // Dialog origin.
    )

    m := newAPIMachine(t)
    first := m.addSystemControl(sharedID, wcStatic, ssText, "First", origin, origin, registryWidth, registryHeight)
    second := m.addSystemControl(sharedID, wcStatic, ssText, "Last", origin, registryHeight, registryWidth, registryHeight)

    m.destroyWindow(second)

    if m.winWindowFromID(params{m.clientHWND, sharedID}) != first ||
        m.dialogItems[0].Style & wsVisible == 0 || m.dialogItems[1].Style & wsVisible != 0 {
        t.Fatal("duplicate ID lookup or visibility did not survive child destruction")
    }
}
