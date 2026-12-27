package pm

import "testing"

// TestWindowWordStorage exercises the OS/2 byte offsets through the LX ordinals.
// The distinct bytes expose truncated, swapped and overlapping writes.
func TestWindowWordStorage(t *testing.T) {
    const (
        setLong  = "PMWIN.878" // WinSetWindowULong.
        setShort = "PMWIN.879" // WinSetWindowUShort.
        getLong  = "PMWIN.843" // WinQueryWindowULong.
        getShort = "PMWIN.844" // WinQueryWindowUShort.
        setBits  = "PMWIN.874" // WinSetWindowBits.
        base     = 0           // QWL_USER, first application byte.
        odd      = base + 1    // Unaligned byte offset.
        edgeMask = 0xf000000f  // Change only the highest and lowest nibbles.
        edgeBits = 0x20000004  // Replace both nibbles with distinct values.
    )

    m := newAPIMachine(t)
    h := m.clientHWND

    if callOrdinal(t, m, setLong, h, base, 0x12345678) != pmTrue ||
        callOrdinal(t, m, setShort, h, base, 0xdeadbeef) != pmTrue {
        t.Fatal("failed to write the first window word")
    }

    if got := callOrdinal(t, m, getLong, h, base); got != 0x1234beef {
        t.Fatalf("low word clobbered adjacent bytes: %#x", got)
    }

    if got := callOrdinal(t, m, getShort, h, odd); got != 0x34be {
        t.Fatalf("unaligned short read: %#x", got)
    }

    callOrdinal(t, m, setShort, h, odd, 0xaabb)
    callOrdinal(t, m, setBits, h, base, edgeBits, edgeMask)

    if got := callOrdinal(t, m, getLong, h, base); got != 0x22aabbe4 {
        t.Fatalf("unaligned write or mask: %#x", got)
    }

    //the high half has not been written on this second window
    callOrdinal(t, m, setShort, m.frameHWND, base, 0xcafe)

    if got := callOrdinal(t, m, getLong, m.frameHWND, base); got != 0xcafe {
        t.Fatalf("unwritten bytes should read as zero: %#x", got)
    }
}

// TestWindowSystemIndexes separates QWS_ID, QWL_STYLE and QWP_PFNWP from
// application storage and from the runtime's private drawing slots.
func TestWindowSystemIndexes(t *testing.T) {
    const (
        idIndex    = 0xffffffff // QWS_ID as a flat guest argument.
        styleIndex = 0xfffffffe // QWL_STYLE.
        procIndex  = 0xfffffffd // QWP_PFNWP.
        firstID    = 17         // Sibling lookup fixtures.
        nextID     = 23
        procedure  = 0x40000 // A guest address that is only queried.
    )

    m := newAPIMachine(t)
    parent, child := m.clientHWND, m.next()
    m.parents[child] = parent
    m.children[pair{parent, firstID}] = child
    m.procs[child] = procedure
    m.controls[child] = &standardControl{dialogItem: dialogItem{ID: firstID}}

    m.winSetWindowULong(params{child, styleIndex, wsVisible})
    m.winSetWindowUShort(params{child, idIndex, nextID})

    if m.winQueryWindowUShort(params{child, idIndex}) != nextID ||
        m.winWindowFromID(params{parent, firstID}) != nullHandle ||
        m.winWindowFromID(params{parent, nextID}) != child ||
        m.controls[child].ID != nextID {
        t.Fatal("QWS_ID is inconsistent with the parent or control")
    }

    if m.winSetWindowULong(params{child, idIndex, firstID}) != pmFalse ||
        m.winSetWindowUShort(params{child, styleIndex, wordMask}) != pmFalse ||
        m.winSetWindowBits(params{child, framePointer, wordMask, wordMask}) != pmFalse {
        t.Fatal("accepted a system field of the wrong width or a private slot")
    }

    m.pushFrame()

    if m.winQueryWindowUShort(params{child, idIndex}) != nextID ||
        m.winQueryWindowULong(params{child, styleIndex}) != wsVisible ||
        m.winQueryWindowPtr(params{child, procIndex}) != procedure {
        t.Fatal("lost a system field while a second frame was active")
    }
}

// TestRegisteredWindowData checks the guest CLASSINFO layout and byte limit.
// A zero-length class and a built-in control have different instance layouts.
func TestRegisteredWindowData(t *testing.T) {
    const (
        name     = "PrivateWindow"
        proc     = 0x18000                // Synthetic procedure address, never executed.
        flags    = 0x02000000             // CS_SYNCPAINT in the CLASSINFO fixture.
        capacity = dwordBytes + wordBytes // One pointer followed by a short.
        at       = rasterPage + 32        // Fixture space after the class name.
        first    = 0                      // QWL_USER.
        last     = capacity - wordBytes
    )

    m := newAPIMachine(t)
    h := m.clientHWND

    m.write(rasterPage, []byte(name + "\x00"))

    if callOrdinal(t, m, "PMWIN.926", nullHandle, rasterPage, proc, flags, capacity) != pmTrue ||
        callOrdinal(t, m, "PMWIN.925", nullHandle, rasterPage, at) != pmTrue ||
        m.word(at) != flags ||
        m.word(at + dwordBytes) != proc ||
        m.word(at + 2 * dwordBytes) != capacity {
        t.Fatal("CLASSINFO did not preserve the registered class")
    }

    m.bindClass(h, name)
    m.winSubclassWindow(params{h, nullPointer})

    if m.winQueryClassName(params{h, len(name) + 1, at}) != len(name) ||
        m.text(at) != name {
        t.Fatal("subclassing changed the class identity")
    }

    if m.winSetWindowUShort(params{h, last, 0xffaa}) != pmTrue ||
        m.winQueryWindowUShort(params{h, last}) != 0xffaa ||
        m.winSetWindowULong(params{h, last, dwordMask}) != pmFalse ||
        m.winSetWindowUShort(params{h, last + 1, wordMask}) != pmFalse ||
        m.winSetWindowULong(params{nullHandle, first, dwordMask}) != pmFalse ||
        m.fieldBytes != capacity {
        t.Fatal("a write crossed the instance boundary or grew invalid storage")
    }

    m.releaseFields(h)
    m.winRegisterClass(params{nullHandle, rasterPage, proc})
    m.bindClass(h, name)

    if m.winSetWindowUShort(params{h, first, wordMask}) != pmFalse ||
        m.fieldBytes != 0 {
        t.Fatal("zero-length class retained storage")
    }
}

// TestHelpWindowFields covers subclassing the hidden Help Manager window,
// storing guest data and closing it from a different presentation.
func TestHelpWindowFields(t *testing.T) {
    const (
        initBytes = 44      // Complete packed HELPINIT with empty optional strings.
        proc      = 0x40000 // Fixture for an installed procedure, never invoked.
        user      = 0       // First application word.
    )

    m := newAPIMachine(t)

    m.bindImports([]string{"PMWIN.911"})
    m.words(rasterPage, initBytes)

    help := callOrdinal(t, m, "HELPMGR.51", pmAnchor, rasterPage)

    if help == nullHandle || m.winIsWindow(params{pmAnchor, help}) != pmTrue ||
        m.winIsWindowVisible(params{help}) != pmFalse {
        t.Fatal("help instance must have a live, hidden window")
    }

    previous := callOrdinal(t, m, "PMWIN.929", help, proc)

    if previous != trapAddress(0) || m.winQueryWindowPtr(params{help, qwpProc}) != proc ||
        m.winSetWindowULong(params{help, user, rasterPage}) != pmTrue {
        t.Fatal("could not subclass the help window")
    }

    m.pushFrame()

    if m.winQueryWindowULong(params{help, user}) != rasterPage ||
        callOrdinal(t, m, "HELPMGR.52", help) != pmTrue ||
        m.winIsWindow(params{pmAnchor, help}) != pmFalse ||
        m.previous.procs[help] != nullPointer || m.previous.fieldBytes != 0 {
        t.Fatal("closing help left stale procedure or instance data")
    }
}

// TestWindowFieldGrowth checks that consecutive writes reuse storage and
// honor the frame budget even when the last write barely fits.
func TestWindowFieldGrowth(t *testing.T) {
    const (
        first     = 0 // QWL_USER, first application byte.
        second    = first + dwordBytes
        third     = second + dwordBytes
        fourth    = third + dwordBytes
        remainder = fourth + wordBytes        // Just enough room for a final USHORT.
        reserved  = maxFieldBytes - remainder // Other windows in this fixture.
        marker    = 0x11223344                // Distinct bytes expose accidental reinitialization.
    )

    m := newAPIMachine(t)
    h := m.clientHWND
    m.fieldBytes = reserved

    for _, at := range []int{first, second, third} {
        if m.winSetWindowULong(params{h, at, marker}) != pmTrue {
            t.Fatalf("write failed at offset %d", at)
        }
    }

    if m.fieldBytes != maxFieldBytes || m.winQueryWindowUShort(params{h, fourth}) != 0 {
        t.Fatal("growth exceeded the budget or exposed uninitialized data")
    }

    if m.winSetWindowULong(params{h, fourth, marker}) != pmFalse ||
        m.winSetWindowUShort(params{h, fourth, wordMask}) != pmTrue ||
        m.winQueryWindowULong(params{h, first}) != marker {
        t.Fatal("rejected growth changed an existing field")
    }

    m.releaseFields(h)

    if m.fieldBytes != reserved {
        t.Fatal("reserved bytes were not released")
    }
}
