package pm

import (
    "image"
    "testing"
)

// testPalette builds a fixed desktop frame and its independently positioned
// client without relying on a title, resource ID, or guest application.
func testPalette(m *Machine, owner int, origin, size pair) int {
    frame, client := m.next(), m.next()
    m.parents[frame], m.parents[client] = hwndDesktop, frame
    m.owners[frame], m.owners[client] = owner, frame
    m.sizes[frame], m.sizes[client] = size, size
    m.origins[frame] = origin
    m.systemClasses[frame], m.systemClasses[client] = wcFrame, wcStatic
    m.children[pair{frame, fidClient}] = client
    m.values[pair{frame, qwlStyle}] = wsVisible | fsNoMoveWithOwner | fsDlgBorder
    m.values[pair{client, qwlStyle}] = wsVisible

    return frame
}

// TestToolOwnership keeps the top eligible palette stable while two tools
// are visible. Capture alone must never turn an unrelated frame into a tool.
func TestToolOwnership(t *testing.T) {
    const polls = 64 // Revisit the same sibling stack across unrelated PM waits.

    m := newAPIMachine(t)
    m.parents[m.frameHWND] = hwndDesktop
    m.parents[m.clientHWND] = m.frameHWND
    m.origins[m.frameHWND] = pair{58, 41}
    m.origins[m.clientHWND] = pair{10, 20}
    m.sizes[m.clientHWND] = pair{600, 400}
    first := testPalette(m, m.frameHWND, pair{7, 29}, pair{135, 90})
    second := testPalette(m, m.clientHWND, pair{88, 130}, pair{124, 81})

    for range polls {
        if h := m.secondaryFrame(); h != nullHandle || m.floating != second {
            t.Fatalf("secondary frame %#x, palette %#x, want %#x", h, m.floating, second)
        }
    }

    tool := m.FloatingWindow()

    //the second palette begins at (88, 211) relative to the desktop origin
    if tool == nil || tool.Left != 20 || tool.Top != 250 {
        t.Fatalf("wrong document-relative position for palette %+v", tool)
    }

    m.Disabled[m.frameHWND] = true

    if h := m.secondaryFrame(); h != nullHandle || m.floating != second {
        t.Fatal("disabling an owner promoted its palette to a modal dialog")
    }

    m.Disabled[m.frameHWND] = false

    m.showWindow(second, false)
    m.secondaryFrame()

    if tool = m.FloatingWindow(); tool == nil || tool.Handle != first ||
        tool.Left != -61 || tool.Top != 342 {
        t.Fatalf("hiding a palette did not reveal its sibling %+v", tool)
    }

    m.owners[second] = nullHandle
    m.titles[second] = "Independent"
    m.capture = m.clientHWND

    m.showWindow(second, true)

    if h := m.secondaryFrame(); h != second || m.floating != first {
        t.Fatal("document capture adopted an unowned desktop window")
    }
}

// TestToolHitTest distinguishes physical input from a geometric window
// query. Transparent children expose the next sibling. A subclass that
// calls WinDefWindowProc gets the documented default instead of its old
// static class's decoration behavior.
func TestToolHitTest(t *testing.T) {
    const (
        guestClass = "TestHit"
        callback   = 0          // The synthetic class has one bound procedure.
        customHit  = 0x4567     // A guest-defined USHORT returned in MPARAM2.
        wideHit    = 0x4567fffe // A full ULONG distinct from HT_DISCARD.
        localX     = 12         // PM pels in the child, relative to its lower left.
        localY     = 19
    )

    m := newCallbackMachine(t, nil)
    m.process.mainSuspended = true
    frame := testPalette(m, m.frameHWND, pair{87, 129}, pair{132, 70})
    client := m.children[pair{frame, fidClient}]
    origin := pair{10, 8}
    size := pair{100, 44}
    child := routingChild(m, client, origin, size)
    cover := routingChild(m, client, origin, size)
    m.systemClasses[cover] = wcStatic
    m.values[pair{cover, qwlStyle}] = wsVisible | ssGroupBox
    m.procs[cover] = nullPointer
    point := image.Pt(origin[0] + localX, origin[1] + localY)
    m.pointer = pair{87 + point.X, 129 + point.Y}

    if m.windowAt(frame, point, true) != cover ||
        m.send(cover, wmHitTest, unusedParam, unusedParam) != htTransparent ||
        m.winDefWindowProc(params{cover, wmHitTest}) != htNormal {
        t.Fatal("stock static hit processing changed geometric or default procedure results")
    }

    if h, hit := m.pointerDescendant(frame, point); h != child || hit != htNormal {
        t.Fatalf("a stock group box intercepted the underlying control %#x", h)
    }

    var request event
    var result int

    recordHit := func(_ *Machine, p params) int {
        request = event{p[0], p[1], p[2], p[3]}

        return int(uint32(result)) // The guest returns WM_HITTEST as a ULONG.
    }

    m.imports = []boundImport{{flatExport: &flatExport{name: guestClass, call: recordHit}}}
    m.classes[guestClass] = windowClass{style: csHitTest, proc: trapAddress(callback)}

    delete(m.systemClasses, cover)
    m.bindClass(cover, guestClass)

    for _, check := range []struct {
        code, window, hit int
    }{
        {htTransparent, child, htNormal},
        {htDiscard, nullHandle, htNormal},
        {htError, nullHandle, htNormal},
        {customHit, cover, customHit},
        {wideHit, cover, wideHit & wordMask},
    } {
        result = check.code
        request = event{}
        h, hit := m.pointerDescendant(frame, point)
        want := event{cover, wmHitTest, localX | localY << wordBits, unusedParam}

        if request != want || h != check.window || hit != check.hit {
            t.Fatalf("result %d received %v and routed to %#x with hit %#x", result, request, h, hit)
        }
    }

    m.classes[guestClass] = windowClass{proc: trapAddress(callback)}
    request = event{}

    if h, hit := m.pointerDescendant(frame, point); h != cover || hit != htNormal ||
        request != (event{}) {
        t.Fatal("a class without CS_HITTEST received WM_HITTEST")
    }

    m.Disabled[client] = true

    if m.winDefWindowProc(params{child, wmHitTest}) != htError {
        t.Fatal("a child with a disabled ancestor accepted the pointer")
    }
}

// TestToolPointerOwner checks the PM control ID and proposed system pointer.
// A guest's own WinSetPointer request must survive default mouse processing.
func TestToolPointerOwner(t *testing.T) {
    const (
        controlID = 0x9417 // Arbitrary USHORT unrelated to the supplied applications.
        ownerProc = 0      // The synthetic owner is the only bound import.
        proposed  = systemPointerBase + sptrArrow
        alternate = systemPointerBase + sptrWait
    )

    m := newCallbackMachine(t, nil)
    frame := testPalette(m, m.frameHWND, pair{95, 23}, pair{162, 74})
    client := m.children[pair{frame, fidClient}]
    slider := m.next()
    m.parents[slider], m.owners[slider] = client, frame
    m.children[pair{client, controlID}] = slider
    m.systemClasses[slider] = wcSlider
    m.procs[frame] = trapAddress(ownerProc)
    m.hotWindow = slider

    var message event

    choosePointer := func(_ *Machine, p params) int {
        message = event{p[0], p[1], p[2], p[3]}

        return alternate
    }

    m.imports = []boundImport{{flatExport: &flatExport{name: "PointerOwner", call: choosePointer}}}

    m.send(slider, wmMouseMove, unusedParam, htNormal)

    if message != (event{frame, wmControlPointer, controlID, proposed}) ||
        m.PointerHandle() != alternate {
        t.Fatalf("owner received %#v, pointer %#x", message, m.PointerHandle())
    }

    message = event{}
    explicit := m.next()

    m.winSetPointer(params{hwndDesktop, explicit})
    m.send(slider, wmMouseMove, unusedParam, htNormal)

    if m.PointerHandle() != explicit || message != (event{}) {
        t.Fatal("default processing replaced the explicitly selected pointer")
    }
}

// TestPMViewToolMotion checks the actual PM spin control after a document
// drag. A pointer sample is a pel, whereas a moved frame starts at an edge.
func TestPMViewToolMotion(t *testing.T) {
    const (
        spinX = 88 // Middle of the first selection-coordinate spin control.
        spinY = 74
        left  = 95 // An arbitrary move relative to the document client.
        top   = 57
    )

    m, _ := pmViewPair(t)

    if err := m.Resize(742, 478); err != nil {
        t.Fatal(err)
    }

    if err := m.BeginDrag(130, 130, noModifiers); err != nil {
        t.Fatal(err)
    }

    if err := m.DragTo(310, 250, false); err != nil {
        t.Fatal(err)
    }

    tool := m.FloatingWindow()

    if tool == nil || tool.Left != 0 || tool.Top != 320 ||
        m.owners[tool.Handle] != m.frameHWND || m.parents[tool.Handle] != hwndDesktop {
        t.Fatalf("unexpected selection palette %+v", tool)
    }

    captured := m.pointer

    if changed, err := m.MoveToolPointer(tool.Handle, spinX, spinY, false); err != nil ||
        changed || m.pointer != captured {
        t.Fatalf("palette took motion away from the captured image: %v", err)
    }

    if err := m.DragTo(310, 250, true); err != nil {
        t.Fatal(err)
    }

    if err := m.MoveTool(tool.Handle, left, top); err != nil {
        t.Fatal(err)
    }

    moved := m.FloatingWindow()

    if moved == nil || moved.Handle != tool.Handle || moved.Left != left || moved.Top != top ||
        m.origin(tool.Handle) != (pair{95, 263}) {
        t.Fatalf("guest did not retain the moved position %+v", moved)
    }

    focus, drawing := m.focus, m.DisplayDrawing()
    changed, err := m.MoveToolPointer(tool.Handle, spinX, spinY, false)

    if err != nil || changed || m.pointer != (pair{183, 364}) || m.lastMessage.at != m.pointer ||
        m.systemClasses[m.hotWindow] != wcSpinButton || m.SystemCursor() != "default" ||
        m.focus != focus || m.DisplayDrawing() != drawing || m.capture != nullHandle {
        t.Fatalf("tool motion at %v targeted %#x with cursor %q: %v", m.pointer, m.hotWindow, m.SystemCursor(), err)
    }

    if changed, err := m.MoveToolPointer(tool.Handle, -2, spinY, true); err != nil || changed ||
        m.hotWindow != nullHandle || m.PointerHandle() != nullHandle {
        t.Fatalf("palette retained hover on leave: %v", err)
    }
}
