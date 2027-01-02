package pm

import (
    "slices"
    "testing"
)

// TestContainerRecordArray uses a different pointer order from the linked
// list. A malformed batch must not leave a prefix in the visible container.
func TestContainerRecordArray(t *testing.T) {
    const (
        request   = rasterPage
        array     = request + recordInsertBytes
        allocated = 3 // Two array members and one record for insertion between them.
        batch     = allocated - 1
        single    = 1      // One record supplied as a linked list.
        cmaTop    = 1      // CMA_TOP in RECORDINSERT.zOrder.
        duplicate = 0x1f04 // PMERR_RECORD_CURRENTLY_INSERTED, PMSTDDLG.H.
    )

    m := newAPIMachine(t)
    h := m.next()
    m.values[pair{h, qwlStyle}] = ccsVerifyPointers

    first := m.containerMessage(h, cmAllocRecord, unusedParam, allocated)
    middle := m.word(first + recordLinkAt)
    last := m.word(middle + recordLinkAt)
    view := m.containers[h]

    m.words(request, recordInsertBytes, cmaEnd, nullPointer, pmTrue, cmaTop, batch)
    m.words(array, last, nullPointer)

    if m.containerMessage(h, cmInsertRecordArray, array, request) != pmFalse || len(view.records) != 0 {
        t.Fatal("partial insertion after an invalid pointer")
    }

    m.words(array, last, last)

    if m.containerMessage(h, cmInsertRecordArray, array, request) != pmFalse ||
        m.winGetLastError(params{}) & wordMask != duplicate || len(view.parents) != 0 {
        t.Fatal("CCS_VERIFYPOINTERS accepted a duplicate in one batch")
    }

    m.words(array, last, first)

    if m.containerMessage(h, cmInsertRecordArray, array, request) != batch ||
        !slices.Equal(view.records, []int{last, first}) || m.word(first + recordLinkAt) != middle {
        t.Fatal("array order or original record links changed")
    }

    m.words(request, recordInsertBytes, last, nullPointer, pmTrue, cmaTop, single)

    if m.containerMessage(h, cmInsertRecord, middle, request) != single ||
        !slices.Equal(view.records, []int{last, middle, first}) {
        t.Fatal("insertion after a record ignored the requested order")
    }

    if m.containerMessage(h, cmInsertRecordArray, array, request) != pmFalse ||
        m.winGetLastError(params{}) & wordMask != duplicate || len(view.records) != allocated {
        t.Fatal("accepted a record already owned by this container")
    }
}
