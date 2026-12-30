package pm

import "testing"

// TestSubAllocation covers sparse EMX heaps. The two small blocks share
// the start of a page so neither may discard the other's bytes on free.
func TestSubAllocation(t *testing.T) {
    const (
        size       = 3 * page // Header page, shared page and room for growth.
        initial    = 2 * page
        slot       = rasterPage
        available  = page - subHeader
        firstPiece = 5 // Round up to one 8-byte allocation.
        remainder  = page - subAlignment
        marker     = 0x12345678 // Preserved on partial free, cleared on decommit.
    )

    m := newAPIMachine(t)

    if callOrdinal(t, m, "DOSCALLS.299", slot, size, dataPermissions) != rcOK {
        t.Fatal("could not reserve a private pool")
    }

    base := m.word(slot)
    second := base + page
    flags := subInit | subSparse | subSerialize

    if callOrdinal(t, m, "DOSCALLS.344", base, flags, initial) != rcOK ||
        !m.guestBuffer(base, subHeader, writeAccess) || m.guestBuffer(second, page, writeAccess) {
        t.Fatal("sparse pool committed more than its header page")
    }

    allocate := func(n, expected int) {
        t.Helper()

        if rc := callOrdinal(t, m, "DOSCALLS.345", base, slot, n); rc != rcOK || m.word(slot) != expected {
            t.Fatalf("allocation of %d returned %#x, code %d, want %#x", n, m.word(slot), rc, expected)
        }
    }

    allocate(available, base + subHeader)
    allocate(firstPiece, second)
    allocate(remainder, second + subAlignment)

    m.words(second + subAlignment, marker)

    if callOrdinal(t, m, "DOSCALLS.345", base, slot, firstPiece) != rcSubNoMem ||
        callOrdinal(t, m, "DOSCALLS.346", base, second, firstPiece) != rcOK ||
        callOrdinal(t, m, "DOSCALLS.346", base, second, firstPiece) != rcSubOverlap ||
        m.word(second + subAlignment) != marker || !m.guestBuffer(second, page, writeAccess) {
        t.Fatal("partial free damaged the neighboring allocation")
    }

    if m.dosSubFreeMem(params{base, second + subAlignment, remainder}) != rcOK ||
        m.guestBuffer(second, page, writeAccess) || m.dosSubSetMem(params{base, subGrow, size}) != rcOK ||
        m.dosSubSetMem(params{base, subGrow, initial}) != rcSubShrink {
        t.Fatal("incorrect sparse release or pool growth")
    }

    allocate(size - page, second)

    if m.word(second + subAlignment) != 0 || callOrdinal(t, m, "DOSCALLS.347", base) != rcOK ||
        m.dosSubAllocMem(params{base, slot, firstPiece}) != rcSubBadSelector || m.freePages(base) != rcOK {
        t.Fatal("recommitted memory retained bytes or released pool remained active")
    }
}
