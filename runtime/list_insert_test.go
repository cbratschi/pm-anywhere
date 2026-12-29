package pm

import "testing"

// insertListText sends one LM_INSERTITEM with a packed signed SHORT and reads
// the result as a SHORT. The test labels here fit in the normal PM queue page.
func insertListText(m *Machine, h, position int, text string) int {
    m.putText(rasterPage, text, guestPathBytes)

    return int(int16(m.send(h, lmInsertItem, position & wordMask, rasterPage)))
}

// TestListSortedSelection inserts before and between two selected rows in
// either direction. Application item handles, the cursor and the range anchor
// must follow the original rows without an extra owner notification.
func TestListSortedSelection(t *testing.T) {
    const (
        first = iota
        second
        third
        fourth
    )

    const (
        id       = 244 // Synthetic list with two distinct owner data handles.
        origin   = 0
        leading  = 0xa5a5
        trailing = 0xb6b6
    )

    cases := []struct {
        order                       int
        start, end, before, between string
    }{
        {litSortAscending, "B", "D", "A", "C"},
        {litSortDescending, "D", "B", "E", "C"},
    }

    for _, sample := range cases {
        m := newAPIMachine(t)
        h := m.addSystemControl(id, wcListBox, lsMultipleSel | lsExtendedSel, "", origin, origin, registryWidth, registryHeight)

        if insertListText(m, h, sample.order, sample.start) != first ||
            insertListText(m, h, sample.order, sample.end) != second ||
            m.send(h, lmSetItemHandle, first, leading) != pmTrue ||
            m.send(h, lmSetItemHandle, second, trailing) != pmTrue ||
            m.send(h, lmSelectItem, first, pmTrue) != pmTrue ||
            m.send(h, lmSelectItem, second, pmTrue) != pmTrue {
            t.Fatal("failed to prepare selected list rows")
        }

        m.queue = nil

        if insertListText(m, h, sample.order, sample.before) != first ||
            insertListText(m, h, sample.order, sample.between) != third {
            t.Fatalf("incorrect sorted insertion for %d, got %q", sample.order, m.controls[h].items)
        }

        checkListSelection(t, m, h, fourth, second, fourth)

        if m.send(h, lmQueryItemHandle, first, unusedParam) != nullHandle ||
            m.send(h, lmQueryItemHandle, second, unusedParam) != leading ||
            m.send(h, lmQueryItemHandle, third, unusedParam) != nullHandle ||
            m.send(h, lmQueryItemHandle, fourth, unusedParam) != trailing ||
            m.controls[h].list.anchor != fourth || m.titles[h] != sample.start || len(m.queue) != 0 {
            t.Fatal("inserting a row displaced owner data, the anchor or the selected text")
        }
    }
}

// TestListSortedCombo checks shared parent and CBID_LIST insertion. The PM
// Reference does not specify which equal key comes first. Identify the old
// item by its data instead of depending on an unverified duplicate index.
func TestListSortedCombo(t *testing.T) {
    const (
        id       = 245 // Synthetic combo with a permanent list.
        origin   = 0
        first    = 0
        second   = 1
        third    = 2
        last     = 3
        marker   = 0xcafe
        earlier  = "A"
        selected = "B"
        later    = "C"
    )

    m := newAPIMachine(t)
    combo := m.addSystemControl(id, wcComboBox, cbsSimple, "", origin, origin, registryWidth, registryHeight)
    list := m.winWindowFromID(params{combo, comboListID})

    if insertListText(m, combo, litEnd, selected) != first ||
        m.send(list, lmSetItemHandle, first, marker) != pmTrue ||
        m.send(combo, lmSelectItem, first, pmTrue) != pmTrue ||
        insertListText(m, list, litSortAscending, earlier) != first ||
        insertListText(m, combo, litEnd, later) != third {
        t.Fatal("combo parent and list did not share the sorted rows")
    }

    added := insertListText(m, list, litSortAscending, selected)
    original := m.send(combo, lmQuerySelection, litFirst, unusedParam)

    if added != second && added != third || original != second + third - added ||
        m.send(list, lmQueryItemHandle, original, unusedParam) != marker ||
        m.send(combo, lmQueryItemHandle, added, unusedParam) != nullHandle ||
        m.titles[combo] != selected || m.controls[combo].items[last] != later {
        t.Fatalf("the equal label replaced or selected the old item, inserted %d, original %d", added, original)
    }
}

// TestListQueueCollation compares the same guest bytes on both PM code pages.
// CP850 encodes a Latin O with grave at the position used for pi in CP437.
// Sorting, searching, editing and copying text must use one consistent page.
func TestListQueueCollation(t *testing.T) {
    const (
        id         = 246 // Synthetic stock list.
        origin     = 0
        compare    = "PMWIN.708" // WinCompareStrings.
        selectPage = "PMWIN.857" // WinSetCp.
        sharedByte = 0xe3        // CP437 PI or CP850 LATIN CAPITAL LETTER O WITH GRAVE.
        first      = 0
        second     = 1
        size       = 2 * singleUnit // One glyph and a terminator.
        sample     = rasterPage
        pivot      = sample + size
        out        = pivot + size
        search     = litFirst << wordBits | lssCaseSensitive
        guard      = 0x5a // First byte after the output buffer.
    )

    m := newAPIMachine(t)
    list := m.addSystemControl(id, wcListBox, lsNoAdjustPos, "", origin, origin, registryWidth, registryHeight)

    m.write(sample, []byte{sharedByte, stringTerminator})
    m.write(pivot, []byte{'Z', stringTerminator})

    for _, cp := range []int{guestCodePage, pcCodePage} {
        if callOrdinal(t, m, selectPage, pmQueue, cp) != pmTrue {
            t.Fatalf("cannot select code page %d", cp)
        }

        explicit := callOrdinal(t, m, compare, pmAnchor, cp, defaultPMCountry, sample, pivot, unusedParam)
        current := callOrdinal(t, m, compare, pmAnchor, currentPMCodePage, defaultPMCountry, sample, pivot, unusedParam)
        expected := first

        if explicit == wcsGT {
            expected = second
        }

        if explicit != wcsLT && explicit != wcsGT || current != explicit {
            t.Fatalf("WinCompareStrings code page %d returned %d, current %d", cp, explicit, current)
        }

        m.send(list, lmDeleteAll, unusedParam, unusedParam)

        if m.send(list, lmInsertItem, litEnd, pivot) != first ||
            m.send(list, lmInsertItem, litSortAscending, sample) != expected ||
            m.send(list, lmSearchString, search, sample) != expected ||
            m.controls[list].items[expected] != m.queueText(sample) {
            t.Fatalf("sorted text disagrees with PM comparison on code page %d", cp)
        }

        m.write(out, []byte{guard, guard, guard})

        if m.send(list, lmSetItemText, expected, pivot) != pmTrue ||
            m.send(list, lmSetItemText, expected, sample) != pmTrue ||
            m.send(list, lmQueryItemText, size << wordBits | expected, out) != singleUnit ||
            m.queueText(out) != m.queueText(sample) || m.read(out + size, singleUnit)[0] != guard {
            t.Fatalf("item text did not round-trip on code page %d", cp)
        }
    }
}

// TestListInsertErrors checks an out-of-range position, a missing PSZ and
// the runtime allocation limit. None may change selection or owner data.
func TestListInsertErrors(t *testing.T) {
    const (
        first   = 0
        marker  = 0x7531
        invalid = litSortDescending - 1 // Below all three PM insertion options.
    )

    m, h := selectionList(t, lsMultipleSel)
    count := m.send(h, lmQueryItemCount, unusedParam, unusedParam)

    m.send(h, lmSelectItem, first, pmTrue)
    m.send(h, lmSetItemHandle, first, marker)

    if insertListText(m, h, invalid, "Rejected") != litError ||
        insertListText(m, h, count + 1, "Rejected") != litError ||
        m.send(h, lmInsertItem, litEnd, nullPointer) != litError ||
        m.send(h, lmInsertItem, first, virtualAddressLimit - singleUnit) != litError ||
        m.send(h, lmQueryItemCount, unusedParam, unusedParam) != count {
        t.Fatal("invalid insertion affected the list")
    }

    c := m.controls[h]
    c.items = append(c.items, make([]string, maxListItems - count)...)
    c.handles = append(c.handles, make([]int, maxListItems - count)...)

    if insertListText(m, h, litEnd, "Full") != litMemError ||
        m.send(h, lmQueryItemCount, unusedParam, unusedParam) != maxListItems ||
        m.send(h, lmQueryItemHandle, first, unusedParam) != marker {
        t.Fatal("a full list lost control data or the allocation error")
    }

    checkListSelection(t, m, h, first, first)
}
