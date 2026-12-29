package pm

import "testing"

// createAtomTable and destroyAtomTable are the 32-bit BSEORD.H exports.
// Warp ignores the initial byte count and selects 37 buckets for zero.
const (
    createAtomTable  = "PMWIN.714"
    destroyAtomTable = "PMWIN.724"
    querySystemAtoms = "PMWIN.830"
    dynamicAtomBytes = 0
    defaultAtomHash  = 0
)

// TestAtomTableNamespaces gives three tables different names at the same
// atom ID. Every query and tagged reference must use its own namespace.
func TestAtomTableNamespaces(t *testing.T) {
    const (
        otherBuckets = 41 // A nondefault size. PM2 recommends prime numbers.
        tag          = systemClassPrefix | firstStringAtom
        at           = rasterPage
        out          = at + maxAtomBytes + singleUnit
    )

    m := newAPIMachine(t)
    first := callOrdinal(t, m, createAtomTable, dynamicAtomBytes, defaultAtomHash)
    second := callOrdinal(t, m, createAtomTable, dwordMask, otherBuckets)
    system := callOrdinal(t, m, querySystemAtoms)

    if first == nullHandle || second == nullHandle || first == second ||
        first == system || second == system || system == nullHandle {
        t.Fatal("atom tables did not receive distinct nonzero handles")
    }

    names := []struct {
        handle int
        name   string
    }{
        {first, "Local"},
        {second, "Other"},
        {system, "Class"},
    }

    for _, item := range names {
        m.write(at, []byte(item.name + "\x00"))

        if m.winAddAtom(params{item.handle, at}) != firstStringAtom {
            t.Fatal("one table advanced a different table's ID sequence")
        }
    }

    if m.winAddAtom(params{first, tag}) != firstStringAtom ||
        m.winFindAtom(params{second, tag}) != firstStringAtom ||
        callOrdinal(t, m, queryAtomUsage, first, firstStringAtom) != sharedReferences ||
        callOrdinal(t, m, queryAtomUsage, second, firstStringAtom) != soleReference ||
        callOrdinal(t, m, deleteAtom, first, firstStringAtom) != noAtom {
        t.Fatal("a tagged reference affected another table")
    }

    for _, item := range names {
        if callOrdinal(t, m, queryAtomLength, item.handle, firstStringAtom) != len(item.name) ||
            m.winQueryAtomName(params{item.handle, firstStringAtom, out, maxAtomBytes}) != len(item.name) ||
            m.text(out) != item.name ||
            callOrdinal(t, m, queryAtomUsage, item.handle, firstStringAtom) != soleReference {
            t.Fatalf("wrong atom in table %#x", item.handle)
        }
    }
}

// TestAtomTableDestruction verifies the HATOMTBL failure return convention,
// outstanding references, NULLHANDLE, system protection and stale handles.
func TestAtomTableDestruction(t *testing.T) {
    const name = "Transient"

    m := newAPIMachine(t)
    handle := callOrdinal(t, m, createAtomTable, dynamicAtomBytes, defaultAtomHash)

    m.write(rasterPage, []byte(name + "\x00"))

    id := m.winAddAtom(params{handle, rasterPage})

    if id == noAtom || m.winAddAtom(params{handle, rasterPage}) != id ||
        callOrdinal(t, m, destroyAtomTable, nullHandle) != nullHandle ||
        callOrdinal(t, m, queryAtomUsage, handle, id) != sharedReferences {
        t.Fatal("NULLHANDLE did not preserve a live private table")
    }

    classTestError(t, m, rcOK)

    if callOrdinal(t, m, destroyAtomTable, handle) != nullHandle {
        t.Fatal("an outstanding name prevented table destruction")
    }

    for _, invalid := range []int{handle, systemAtomTable, m.frameHWND, dwordMask} {
        if callOrdinal(t, m, destroyAtomTable, invalid) != invalid {
            t.Fatalf("failed destruction did not return handle %#x", invalid)
        }

        classTestError(t, m, pmerrInvalidHAtomTbl)
    }

    if m.winQueryAtomName(params{handle, id, rasterPage, maxAtomBytes}) != noAtom || m.text(rasterPage) != name {
        t.Fatal("a stale query changed the output")
    }

    classTestError(t, m, pmerrInvalidHAtomTbl)

    if m.winAddAtom(params{handle, rasterPage}) != noAtom {
        t.Fatal("a stale handle still accepted names")
    }

    classTestError(t, m, pmerrInvalidHAtomTbl)

    replacement := callOrdinal(t, m, createAtomTable, dynamicAtomBytes, defaultAtomHash)

    if replacement == nullHandle || m.winFindAtom(params{replacement, rasterPage}) != noAtom {
        t.Fatal("a new table inherited a deleted table's contents")
    }

    classTestError(t, m, pmerrAtomNameNotFound)
}

// TestAtomTableOwnership keeps names private to the process and distinct
// from class names. Closing one machine cannot release another's table.
func TestAtomTableOwnership(t *testing.T) {
    m := newAPIMachine(t)
    other := newAPIMachine(t)
    handle := callOrdinal(t, m, createAtomTable, dynamicAtomBytes, defaultAtomHash)

    m.write(rasterPage, []byte("Private\x00"))

    id := m.winAddAtom(params{handle, rasterPage})

    if id == noAtom || m.winRegisterClass(params{pmAnchor, systemClassPrefix | id}) != pmFalse {
        t.Fatal("a private atom was mistaken for a system class")
    }

    classTestError(t, m, pmerrAtomNameNotFound)

    if callOrdinal(t, other, destroyAtomTable, handle) != handle {
        t.Fatal("another process destroyed the private table")
    }

    classTestError(t, other, pmerrInvalidHAtomTbl)

    own := callOrdinal(t, other, createAtomTable, dynamicAtomBytes, defaultAtomHash)

    other.write(rasterPage, []byte("Private\x00"))

    if own == nullHandle || other.winFindAtom(params{own, rasterPage}) != noAtom {
        t.Fatal("an independent table inherited another process's names")
    }

    classTestError(t, other, pmerrAtomNameNotFound)

    if other.winAddAtom(params{own, rasterPage}) == noAtom ||
        callOrdinal(t, m, queryAtomUsage, handle, id) != soleReference {
        t.Fatal("use counts escaped the owning process")
    }

    m.Close()

    if m.atoms.lookup(handle) != nil || other.winFindAtom(params{own, rasterPage}) == noAtom {
        t.Fatal("process cleanup released the wrong table")
    }
}

// TestAtomTableBounds protects the per-process storage cap and the lookup
// allocation against large ULONG hints. A freed slot can be used again.
func TestAtomTableBounds(t *testing.T) {
    const (
        buckets    = 37                      // Default requested by cBuckets == 0.
        prime      = 53                      // Explicit lookup hint independent of cbInitial.
        minPayload = singleUnit + singleUnit // Smallest name, including NUL.
        capacity   = (atomTableBytes - atomTableHeader) / (atomEntryBytes + minPayload)
    )

    m := newAPIMachine(t)
    handles := make(map[int]bool)

    for i := range maxPrivateAtomTables {
        hint, want := dwordMask, capacity

        if i == 0 {
            hint, want = defaultAtomHash, buckets
        }

        handle := callOrdinal(t, m, createAtomTable, dwordMask, hint)
        table := m.atoms.lookup(handle)

        if handles[handle] || table == nil || table.buckets != want || table.byName != nil {
            t.Fatalf("invalid private table allocation at slot %d", i)
        }

        handles[handle] = true
    }

    if callOrdinal(t, m, createAtomTable, dynamicAtomBytes, prime) != nullHandle {
        t.Fatal("private tables exceeded the per-process storage cap")
    }

    if callOrdinal(t, m, destroyAtomTable, firstPrivateAtomTable) != nullHandle {
        t.Fatal("could not release a private table slot")
    }

    handle := callOrdinal(t, m, createAtomTable, dynamicAtomBytes, prime)

    if table := m.atoms.lookup(handle); table == nil || table.buckets != prime {
        t.Fatal("the free slot did not accept an explicit hash hint")
    }
}
