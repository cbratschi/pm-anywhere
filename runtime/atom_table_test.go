package pm

import (
    "strconv"
    "strings"
    "testing"
)

// PMWIN ordinals and expected counts come from the Toolkit's BSEORD.H
// and PM2 descriptions of WinQueryAtomLength and WinQueryAtomUsage.
const (
    queryAtomLength  = "PMWIN.801"
    queryAtomUsage   = "PMWIN.803"
    deleteAtom       = "PMWIN.721"
    soleReference    = 1
    sharedReferences = soleReference + soleReference
)

// TestAtomClassReference uses the sequence from PM4, System Atom Table.
// A replacement registration does not invalidate the original class ID.
func TestAtomClassReference(t *testing.T) {
    const (
        register = "PMWIN.926" // WinRegisterClass.
        find     = "PMWIN.744" // WinFindAtom.
        create   = "PMWIN.908" // WinCreateStdWindow.
        name     = "Panel"
        other    = "panel"
        info     = rasterPage + len(name) + singleUnit
    )

    m := newAPIMachine(t)

    m.write(rasterPage, []byte(name + "\x00"))

    if callOrdinal(t, m, register, pmAnchor, rasterPage, nullPointer) != pmTrue {
        t.Fatal("registration failed")
    }

    id := callOrdinal(t, m, find, systemAtomTable, rasterPage)
    tag := systemClassPrefix | id

    if id < firstStringAtom || callOrdinal(t, m, queryAtomUsage, systemAtomTable, id) != soleReference ||
        callOrdinal(t, m, register, pmAnchor, tag, nullPointer, csHitTest) != pmTrue ||
        callOrdinal(t, m, queryAtomUsage, systemAtomTable, id) != soleReference ||
        m.winQueryClassInfo(params{pmAnchor, tag, info}) != pmTrue || m.word(info) != csHitTest {
        t.Fatal("registered class was not available by its system atom")
    }

    m.write(rasterPage, []byte(other + "\x00"))

    if callOrdinal(t, m, find, systemAtomTable, rasterPage) != noAtom {
        t.Fatal("lookup ignored class name case")
    }

    classTestError(t, m, pmerrAtomNameNotFound)

    lower := m.winAddAtom(params{systemAtomTable, rasterPage})

    if lower == noAtom || lower == id ||
        callOrdinal(t, m, create, hwndDesktop, wsVisible, nullPointer, tag) == nullHandle ||
        m.fields[m.clientHWND].class != name {
        t.Fatal("distinct spellings did not retain distinct identities")
    }

    //the caller releases its own reference after registration
    if callOrdinal(t, m, register, pmAnchor, systemClassPrefix | lower, nullPointer) != pmTrue ||
        callOrdinal(t, m, queryAtomUsage, systemAtomTable, lower) != sharedReferences ||
        callOrdinal(t, m, deleteAtom, systemAtomTable, lower) != noAtom ||
        callOrdinal(t, m, queryAtomUsage, systemAtomTable, lower) != soleReference ||
        callOrdinal(t, m, find, systemAtomTable, rasterPage) != lower {
        t.Fatal("deleting the caller's atom also removed the class reference")
    }
}

// TestAtomQueries crosses the boundary between integer and string atoms.
// One non-ASCII CP850 byte has a two-byte UTF-8 representation on the host.
func TestAtomQueries(t *testing.T) {
    const (
        length   = 6                       // Integer atoms reserve the length of "#49151".
        usage    = 65535                   // An integer has no mutable use count.
        upper    = 0xbfff                  // Last integer atom.
        accent   = 0x82                    // Lowercase e with acute accent in CP850.
        capacity = singleUnit + singleUnit // One character and the terminator.
        out      = rasterPage + page - capacity
    )

    m := newAPIMachine(t)

    for _, id := range []int{wcButton, upper} {
        if callOrdinal(t, m, queryAtomLength, systemAtomTable, id) != length ||
            callOrdinal(t, m, queryAtomUsage, systemAtomTable, id) != usage ||
            callOrdinal(t, m, deleteAtom, systemAtomTable, id) != noAtom ||
            callOrdinal(t, m, queryAtomUsage, systemAtomTable, id) != usage {
            t.Fatalf("integer metadata changed for %#x", id)
        }
    }

    m.write(rasterPage, []byte{accent, stringTerminator})

    id := m.winAddAtom(params{systemAtomTable, rasterPage})

    if id != upper + 1 || callOrdinal(t, m, queryAtomLength, systemAtomTable, id) != singleUnit ||
        m.winQueryAtomName(params{systemAtomTable, id, out, capacity}) != singleUnit ||
        m.text(out) != "é" || callOrdinal(t, m, queryAtomUsage, systemAtomTable, id) != soleReference {
        t.Fatal("CP850 atom metadata or spelling changed")
    }

    if callOrdinal(t, m, deleteAtom, nullHandle, id) != id {
        t.Fatal("an invalid table reported a successful deletion")
    }

    classTestError(t, m, pmerrInvalidHAtomTbl)

    if callOrdinal(t, m, deleteAtom, systemAtomTable, id) != noAtom ||
        callOrdinal(t, m, deleteAtom, systemAtomTable, id) != id {
        t.Fatal("deletion did not release exactly one reference")
    }

    classTestError(t, m, pmerrInvalidAtom)

    for _, query := range []string{queryAtomLength, queryAtomUsage} {
        if callOrdinal(t, m, query, nullHandle, upper) != noAtom {
            t.Fatalf("%s accepted an invalid table", query)
        }

        classTestError(t, m, pmerrInvalidHAtomTbl)

        if callOrdinal(t, m, query, systemAtomTable, id) != noAtom {
            t.Fatalf("%s reported a deleted atom", query)
        }

        classTestError(t, m, pmerrInvalidAtom)
    }
}

// TestAtomCapacity fills the PM4 60 KiB table with maximum-length PSZs
// and one shorter name. Only a final deletion recovers the storage.
func TestAtomCapacity(t *testing.T) {
    const (
        maxName   = 255             // PM4 limits one atom to 255 single-byte characters.
        payload   = (60 << 10) - 32 // Table bytes less its control block.
        overhead  = 8 + singleUnit  // Per-entry bookkeeping and the NUL.
        fullNames = payload / (maxName + overhead)
        finalSize = payload % (maxName + overhead) - overhead
    )

    m := newAPIMachine(t)

    for i := range fullNames {
        prefix := strconv.Itoa(i)
        name := prefix + strings.Repeat("x", maxName - len(prefix))

        m.write(rasterPage, []byte(name + "\x00"))

        if m.winAddAtom(params{systemAtomTable, rasterPage}) == noAtom {
            t.Fatalf("table filled at entry %d", i)
        }
    }

    m.write(rasterPage, []byte(strings.Repeat("y", finalSize) + "\x00"))

    id := m.winAddAtom(params{systemAtomTable, rasterPage})

    if id == noAtom || m.winAddAtom(params{systemAtomTable, rasterPage}) != id ||
        callOrdinal(t, m, queryAtomUsage, systemAtomTable, id) != sharedReferences ||
        m.winDeleteAtom(params{systemAtomTable, id}) != noAtom {
        t.Fatal("a retained atom consumed additional table space")
    }

    m.write(rasterPage, []byte("Room\x00"))

    if m.winAddAtom(params{systemAtomTable, rasterPage}) != noAtom ||
        m.winRegisterClass(params{pmAnchor, rasterPage, nullPointer}) != pmFalse ||
        m.winDeleteAtom(params{systemAtomTable, id}) != noAtom ||
        m.winRegisterClass(params{pmAnchor, rasterPage, nullPointer}) != pmTrue ||
        m.winFindAtom(params{systemAtomTable, rasterPage}) == noAtom {
        t.Fatal("full table changed an existing name or leaked a class registration")
    }
}

// TestAtomReuse keeps the first name live while repeatedly deleting and
// adding a second name through the entire 16-bit string-atom range.
func TestAtomReuse(t *testing.T) {
    const (
        last      = 0xffff // PM4 includes the last low-word value.
        live      = "Live"
        temporary = "Temporary"
    )

    m := newAPIMachine(t)
    held := m.atoms.system.retain(live)

    for expected := held + 1; expected <= last; expected++ {
        id := m.atoms.system.retain(temporary)

        if id == last && m.winFindAtom(params{systemAtomTable, systemClassPrefix | id}) != last {
            t.Fatal("the all-ones tagged string atom was mistaken for a pointer")
        }

        if id != expected || m.winDeleteAtom(params{systemAtomTable, id}) != noAtom {
            t.Fatalf("expected reusable ID %#x, got %#x", expected, id)
        }
    }

    if m.atoms.system.retain(temporary) != held + 1 || m.atoms.system.byID[held].spelling != live {
        t.Fatal("ID wrap displaced a live name or permanently exhausted the table")
    }
}
