package pm

import (
    "strings"
    "testing"
)

// classTestError reads the documented low word of an ERRORID. Each check
// consumes the pending error just as a guest calling WinGetLastError does.
func classTestError(t *testing.T, m *Machine, want int) {
    t.Helper()

    const lastError = "PMWIN.753" // WinGetLastError.

    if got := callOrdinal(t, m, lastError, pmAnchor) & wordMask; got != want {
        t.Fatalf("PM error %#x, want %#x", got, want)
    }
}

// TestWindowClassNames covers WC_BUTTON as both a PSZ and a tagged constant.
// The decimal PSZ ends at the last byte of its guest page.
func TestWindowClassNames(t *testing.T) {
    const (
        create    = "PMWIN.909" // WinCreateWindow.
        query     = "PMWIN.805" // WinQueryClassName.
        button    = "#3"        // WC_BUTTON in PMWIN.H.
        padded    = "#00003"
        name      = rasterPage + page - len(padded) - singleUnit
        capacity  = len(button) + singleUnit
        buttonID  = 31 // First of two adjacent, application-defined IDs.
        childSize = 16 // Logical pels per control.
    )

    m := newAPIMachine(t)

    m.write(name, []byte(padded + "\x00"))

    for i, class := range []int{name, systemClassPrefix | wcButton} {
        h := callOrdinal(t, m, create,
            m.clientHWND, class, nullPointer, wsVisible | bsAutoCheckbox,
            i * childSize, 0, childSize, childSize, m.clientHWND, hwndTop, buttonID + i,
        )

        if h == nullHandle || m.systemClasses[h] != wcButton ||
            m.send(h, bmSetCheck, checked, unusedParam) != unchecked ||
            m.send(h, bmQueryCheck, unusedParam, unusedParam) != checked {
            t.Fatalf("class %#x did not create a working check box", class)
        }

        if callOrdinal(t, m, query, h, capacity, rasterPage) != len(button) || m.text(rasterPage) != button {
            t.Fatalf("class %#x lost its canonical name", class)
        }

        if callOrdinal(t, m, query, h, capacity - singleUnit, rasterPage) != len("#") || m.text(rasterPage) != "#" {
            t.Fatal("truncated class name was not terminated")
        }
    }
}

// TestWindowClassClients exercises stock controls in primary and embedded
// frames. The third frame deliberately omits its client with an empty PSZ.
func TestWindowClassClients(t *testing.T) {
    const (
        create = "PMWIN.908" // WinCreateStdWindow.
        name   = rasterPage
        out    = name + dwordBytes // Space for "#10" and its terminator.
        editor = "#10"             // WC_MLE.
        entry  = "#6"              // WC_ENTRYFIELD.
    )

    m := newAPIMachine(t)

    m.write(name, []byte(editor + "\x00"))

    frame := callOrdinal(t, m, create, hwndDesktop, wsVisible, nullPointer, name,
        nullPointer, wsTabStop, nullHandle, nullHandle, out)
    client := m.word(out)

    if frame != m.frameHWND || client != m.clientHWND || m.systemClasses[client] != wcMLE {
        t.Fatal("the decimal MLE class did not create FID_CLIENT")
    }

    m.write(name, []byte(entry + "\x00"))

    child := callOrdinal(t, m, create, client, wsVisible, nullPointer, name,
        nullPointer, wsTabStop, nullHandle, nullHandle, out)
    field := m.word(out)

    if m.childFrame(child) == nil || m.children[pair{child, fidClient}] != field ||
        m.systemClasses[field] != wcEntryField {
        t.Fatal("the embedded frame lost its WC_ENTRYFIELD")
    }

    m.write(name, []byte{stringTerminator})

    empty := callOrdinal(t, m, create, client, wsVisible, nullPointer, name,
        nullPointer, unusedParam, nullHandle, nullHandle, out)

    if m.childFrame(empty) == nil || m.word(out) != nullHandle {
        t.Fatal("empty class PSZ created a client")
    }
}

// TestWindowClassRegistration distinguishes a registered NULL callback
// from a missing class and verifies private replacement and public names.
func TestWindowClassRegistration(t *testing.T) {
    const (
        name    = "Panel"
        at      = rasterPage
        info    = at + len(name) + singleUnit
        storage = dwordBytes // One application DWORD per window.
        flags   = csHitTest
        missing = "Unknown"
    )

    m := newAPIMachine(t)

    m.write(at, []byte(name + "\x00"))

    if m.winRegisterClass(params{pmAnchor, at, nullPointer, flags, storage}) != pmTrue ||
        m.winQueryClassInfo(params{pmAnchor, at, info}) != pmTrue ||
        m.word(info) != flags || m.word(info + dwordBytes) != nullPointer ||
        m.word(info + 2 * dwordBytes) != storage {
        t.Fatal("CLASSINFO lost a private registration without a callback")
    }

    first := m.winCreateStdWindow(params{hwndDesktop, wsVisible, nullPointer, at})
    client := m.clientHWND
    child := m.winCreateStdWindow(params{client, wsVisible, nullPointer, at})
    field := m.children[pair{child, fidClient}]

    if first == nullHandle || field == nullHandle || m.fields[field].class != name ||
        m.fields[field].limit != storage || m.fields[client].class != name {
        t.Fatal("registered class was treated as a missing procedure")
    }

    if m.winRegisterClass(params{pmAnchor, at, nullPointer, flags, wordBytes}) != pmTrue {
        t.Fatal("could not replace the private registration")
    }

    other := m.winCreateStdWindow(params{hwndDesktop, wsVisible, nullPointer, at})

    if other == first || m.previous == nil || m.previous.frameHWND != first ||
        m.previous.fields[client].limit != storage || m.fields[m.clientHWND].limit != wordBytes {
        t.Fatal("new registration overwrote the previous frame or its instance data")
    }

    m.write(at, []byte(missing + "\x00"))

    if m.winCreateStdWindow(params{hwndDesktop, wsVisible, nullPointer, at}) != nullHandle ||
        m.frameHWND != other {
        t.Fatal("unregistered class changed the active document")
    }

    classTestError(t, m, pmerrAtomNameNotFound)
    m.write(at, []byte("#3\x00"))

    for _, class := range []int{at, systemClassPrefix | wcButton} {
        if m.winRegisterClass(params{pmAnchor, class, nullPointer, flags, storage}) != pmFalse {
            t.Fatal("private registration shadowed WC_BUTTON")
        }

        classTestError(t, m, pmerrInvalidAtomName)
    }
}

// TestSystemClassInfo checks CLASSINFO before creation, including the
// procedure identity shared by tagged and decimal class references.
func TestSystemClassInfo(t *testing.T) {
    const (
        query    = "PMWIN.925" // WinQueryClassInfo.
        info     = rasterPage
        proc     = info + dwordBytes
        extent   = proc + dwordBytes
        name     = extent + dwordBytes
        button   = "#3" // WC_BUTTON.
        tooShort = rasterPage + page - dwordBytes
    )

    m := newAPIMachine(t)

    if callOrdinal(t, m, query, pmAnchor, systemClassPrefix | wcFrame, tooShort) != pmFalse {
        t.Fatal("accepted a partial CLASSINFO buffer")
    }

    for _, id := range []int{wcFrame, wcStatic, wcButton, wcMLE, wcContainer, wcEntryField, wcListBox} {
        if callOrdinal(t, m, query, pmAnchor, systemClassPrefix | id, info) != pmTrue ||
            m.word(info) & csPublic == 0 || m.word(proc) == nullPointer ||
            m.word(extent) != systemFieldBytes || (m.word(info) & csHitTest != 0) != (id == wcStatic) {
            t.Fatalf("invalid public class data for #%d", id)
        }

        if m.word(proc) != m.procedureAddress(systemClassProcedure(id)) {
            t.Fatalf("class #%d did not return its original procedure", id)
        }
    }

    m.putText(name, button, len(button) + singleUnit)

    if callOrdinal(t, m, query, pmAnchor, name, info) != pmTrue ||
        m.word(proc) == m.defaultProc || m.word(proc) != m.procedureAddress(systemClassProcedure(wcButton)) {
        t.Fatal("decimal button class did not return the WC_BUTTON procedure")
    }
}

// TestWindowClassPublic rejects shell-only flags before reserving an atom.
func TestWindowClassPublic(t *testing.T) {
    const shellOnly = 0x00000010 // CS_PUBLIC in PMWIN.H.

    m := newAPIMachine(t)

    m.write(rasterPage, []byte("Panel\x00"))

    if m.winRegisterClass(params{pmAnchor, rasterPage, nullPointer, shellOnly}) != pmFalse {
        t.Fatal("application registered a public shell class")
    }

    classTestError(t, m, pmerrInvalidFlag)

    if m.winFindAtom(params{systemAtomTable, rasterPage}) != noAtom {
        t.Fatal("failed registration added a system atom")
    }

    classTestError(t, m, pmerrAtomNameNotFound)
}

// TestWindowClassValidation protects the output on bad handles, invalid
// signed LONG lengths and the uncommitted page after a partial destination.
func TestWindowClassValidation(t *testing.T) {
    const (
        short  = rasterPage + page - singleUnit
        marker = 0xb4 // Distinct from '#' and the terminating NUL.
        empty  = 0    // A class-name buffer needs space for its terminator.
        field  = "#6"
        length = len(field) + singleUnit
    )

    m := newAPIMachine(t)
    frame := m.winCreateStdWindow(params{hwndDesktop, wsVisible, nullPointer, systemClassPrefix | wcEntryField})
    client := m.clientHWND

    m.write(short, []byte{marker})

    if frame == nullHandle || m.winQueryClassName(params{nullHandle, length, short}) != pmFalse {
        t.Fatal("a null window returned a class name")
    }

    classTestError(t, m, pmerrInvalidHWND)

    for _, query := range []params{
        {client, empty, short},
        {client, dwordMask, short},
        {client, length, nullPointer},
        {client, length, short},
    } {
        if m.winQueryClassName(query) != pmFalse || m.read(short, singleUnit)[0] != marker {
            t.Fatalf("invalid class buffer changed output for %v", query)
        }

        classTestError(t, m, pmerrInvalidStringParm)
    }

    if m.winQueryClassName(params{client, singleUnit, short}) != empty ||
        m.read(short, singleUnit)[0] != stringTerminator {
        t.Fatal("a single-byte destination was not cleared")
    }

    if m.winCreateWindow(params{client, short}) != nullHandle {
        t.Fatal("empty class PSZ was accepted as a child window")
    }

    classTestError(t, m, pmerrInvalidParm)
}

// TestWindowVisibleChain distinguishes WS_VISIBLE on the parent chain
// from physical occlusion, including calls on a suspended presentation.
func TestWindowVisibleChain(t *testing.T) {
    const (
        visible = "PMWIN.775" // WinIsWindowVisible.
        childID = 71          // Two overlapping application windows.
    )

    m := newAPIMachine(t)
    frame := m.winCreateStdWindow(params{hwndDesktop, wsVisible, nullPointer, systemClassPrefix | wcMLE})
    client := m.clientHWND
    create := params{
        client, systemClassPrefix | wcStatic, nullPointer, wsVisible,
        0, 0, apiSurfaceExtent, apiSurfaceExtent, client, hwndTop, childID,
    }
    back := m.winCreateWindow(create)

    create[10]++

    m.winCreateWindow(create)

    if callOrdinal(t, m, visible, back) != pmTrue || m.winIsWindowShowing(params{back}) != pmFalse {
        t.Fatal("overlap changed a visible style")
    }

    if m.winShowWindow(params{frame, pmFalse}) != pmTrue ||
        callOrdinal(t, m, visible, frame) != pmFalse || callOrdinal(t, m, visible, back) != pmFalse ||
        m.values[pair{back, qwlStyle}] & wsVisible == 0 {
        t.Fatal("the hidden frame did not mask its still-visible descendant")
    }

    other := m.winCreateStdWindow(params{hwndDesktop, wsVisible, nullPointer, systemClassPrefix | wcStatic})

    if other == frame || callOrdinal(t, m, visible, other) != pmTrue ||
        callOrdinal(t, m, visible, back) != pmFalse ||
        m.winSetWindowBits(params{frame, qwlStyle, wsVisible, wsVisible}) != pmTrue ||
        callOrdinal(t, m, visible, back) != pmTrue || m.frameHWND != other {
        t.Fatal("visibility used the active frame in place of the receiver's frame")
    }

    if callOrdinal(t, m, visible, nullHandle) != pmFalse {
        t.Fatal("a missing window reported visible")
    }

    classTestError(t, m, pmerrInvalidHWND)
}

// TestIntegerAtomArguments checks numeric aliases and reference counts.
// Tagged atoms are values even when their high word resembles an address.
func TestIntegerAtomArguments(t *testing.T) {
    const (
        add    = "PMWIN.700" // WinAddAtom.
        find   = "PMWIN.744" // WinFindAtom.
        query  = "PMWIN.802" // WinQueryAtomName.
        button = "#00003"
        plain  = "#3"
        name   = "TestEntry"
        out    = rasterPage + maxAtomBytes + singleUnit
    )

    m := newAPIMachine(t)

    m.write(rasterPage, []byte(button + "\x00"))

    for _, arg := range []int{rasterPage, systemClassPrefix | wcButton} {
        if callOrdinal(t, m, add, systemAtomTable, arg) != wcButton ||
            callOrdinal(t, m, find, systemAtomTable, arg) != wcButton || len(m.atoms.system.byID) != 0 ||
            callOrdinal(t, m, query, systemAtomTable, wcButton, out, maxAtomBytes) != len(plain) ||
            m.text(out) != plain {
            t.Fatal("integer atom used string storage or retained leading zeros")
        }
    }

    m.write(rasterPage, []byte(name + "\x00"))

    text := callOrdinal(t, m, add, systemAtomTable, rasterPage)
    tagged := systemClassPrefix | text

    if text != firstStringAtom || callOrdinal(t, m, add, systemAtomTable, tagged) != text ||
        callOrdinal(t, m, find, systemAtomTable, tagged) != text {
        t.Fatal("a tagged string atom did not resolve its original spelling")
    }

    m.winDeleteAtom(params{systemAtomTable, text})

    if callOrdinal(t, m, find, systemAtomTable, tagged) != text {
        t.Fatal("adding an existing atom did not retain it")
    }

    m.winDeleteAtom(params{systemAtomTable, text})

    if callOrdinal(t, m, find, systemAtomTable, tagged) != noAtom {
        t.Fatal("a lookup retained the string atom")
    }

    classTestError(t, m, pmerrAtomNameNotFound)
}

// TestInvalidAtomArguments verifies errors without allocating an accidental
// text atom for malformed decimal input or reading past a guest page.
func TestInvalidAtomArguments(t *testing.T) {
    const (
        short = rasterPage + page - singleUnit
        hash  = '#' // The numeric name needs at least a digit and a terminator.
    )

    m := newAPIMachine(t)

    malformed := []string{"#", "#000000", "#-3", "#+3", "#3x", strings.Repeat("a", maxAtomBytes + singleUnit)}

    for _, name := range malformed {
        m.write(rasterPage, []byte(name + "\x00"))

        if m.winAddAtom(params{systemAtomTable, rasterPage}) != noAtom || len(m.atoms.system.byID) != 0 {
            t.Fatal("malformed name added a string atom")
        }

        classTestError(t, m, pmerrInvalidAtomName)
    }

    //atom zero, the first string atom and a number beyond the low word
    for _, name := range []string{"#0", "#49152", "#65536"} {
        m.write(rasterPage, []byte(name + "\x00"))

        if m.winFindAtom(params{systemAtomTable, rasterPage}) != noAtom {
            t.Fatalf("invalid integer %q was accepted", name)
        }

        classTestError(t, m, pmerrInvalidIntegerAtom)
    }

    m.write(short, []byte{hash})

    if m.winRegisterClass(params{pmAnchor, short}) != pmFalse {
        t.Fatal("unterminated class name was accepted")
    }

    classTestError(t, m, pmerrInvalidAtomName)

    if m.winCreateStdWindow(params{hwndDesktop, wsVisible, nullPointer, systemClassPrefix}) != nullHandle {
        t.Fatal("integer atom zero created a new frame")
    }

    classTestError(t, m, pmerrInvalidIntegerAtom)
}

// TestDelegatedControl creates private classes whose original procedures
// forward to a stock class. PM must keep the private identity and window
// storage while initializing standard messages and control data exactly once.
func TestDelegatedControl(t *testing.T) {
    const (
        name      = rasterPage + page / 2 // Leave the callback area and stack clear.
        nameBytes = 32                  // Space for one private class name and its terminator.
        info      = name + nameBytes
        proc      = info + dwordBytes   // CLASSINFO.pfnWindowProc.
        data      = info + 3 * dwordBytes // CLASSINFO ends with cbWindowData.
        marker    = 0x13572468          // Detect replacement of the private window word.
        limit     = 14                  // First entry field's configured character limit.
        width     = 82                  // Client pels for a visible field and button.
        height    = 20
        firstID   = 32   // Reserve consecutive sibling IDs.
        jump      = 0xe9 // JMP rel32 delegates the original PM call frame.
        jumpBytes = 1 + dwordBytes
        noStyle   = 0 // No additional registered class styles.
    )

    for _, test := range []struct {
        name         string
        class, style int
    }{
        {"OptionButton", wcButton, bsAutoCheckbox},
        {"InputField", wcEntryField, entryMargin},
        {"TextLabel", wcStatic, noStyle},
    } {
        m := newCallbackMachine(t, []byte{nearReturn})

        if m.winQueryClassInfo(params{pmAnchor, systemClassPrefix | test.class, info}) != pmTrue {
            t.Fatal("missing CLASSINFO", test.name)
        }

        entry := m.word(proc)
        displacement := entry - (rasterPage + jumpBytes)

        m.write(rasterPage, le.AppendUint32([]byte{jump}, uint32(displacement)))
        m.putText(name, test.name, nameBytes)
        m.words(data, entryDataBytes | limit << wordBits, unusedParam)

        if m.winRegisterClass(params{pmAnchor, name, rasterPage, noStyle, dwordBytes}) != pmTrue {
            t.Fatal("class registration failed", test.name)
        }

        h := m.winCreateWindow(params{
            m.clientHWND, name, nullPointer, wsVisible | test.style,
            0, 0, width, height, m.clientHWND, hwndTop, firstID, data,
        })
        control := m.controls[h]

        if h == nullHandle || control == nil || control.Class != test.class || control.ID != firstID ||
            m.winQueryClassName(params{h, nameBytes, name}) != len(test.name) || m.text(name) != test.name ||
            m.winQueryWindowPtr(params{h, qwpProc}) != rasterPage ||
            m.winSetWindowULong(params{h, qwlUser, marker}) != pmTrue {
            t.Fatalf("delegating WM_CREATE lost a window field, class or procedure for %s", test.name)
        }

        if test.class == wcButton && (m.send(h, bmSetCheck, checked, unusedParam) != unchecked ||
            m.send(h, bmQueryCheck, unusedParam, unusedParam) != checked) {
            t.Fatal("private button lost standard BM_SETCHECK behavior")
        }

        if test.class == wcEntryField && control.limit != limit {
            t.Fatal("private entry field lost ENTRYFDATA", control.limit)
        }

        m.invoke(entry, h, create, nullPointer, nullPointer)

        if m.controls[h] != control || m.winQueryWindowULong(params{h, qwlUser}) != marker {
            t.Fatal("delegation recreated the private control", test.name)
        }
    }
}

// TestFirstFrameReserve requires a successful top-level window request
// before releasing the remaining first-frame allowance. A second request
// cannot replenish the budget, even during the same startup turn.
func TestFirstFrameReserve(t *testing.T) {
    const (
        calls   = 900                         // Remaining dispatches in a partly consumed startup turn.
        reserve = 1600                        // Unused calls reserved for frame and control creation.
        invalid = systemClassPrefix | wcFrame // Not a legal client class.
    )

    m := newAPIMachine(t)
    m.Image.kind = windowAPI
    m.budget = calls
    m.frameReserve = reserve

    if m.winCreateStdWindow(params{hwndDesktop, wsVisible, nullPointer, invalid}) != nullHandle ||
        m.budget != calls || m.frameReserve != reserve {
        t.Fatal("invalid frame request released the creation reserve")
    }

    if m.winCreateStdWindow(params{hwndDesktop}) == nullHandle ||
        m.budget != calls + reserve || m.frameReserve != 0 {
        t.Fatal("first frame did not release the outstanding creation reserve")
    }

    m.budget--

    if m.winCreateStdWindow(params{hwndDesktop}) == nullHandle || m.budget != calls + reserve - 1 {
        t.Fatal("subsequent frame changed the remaining dispatch budget")
    }
}
