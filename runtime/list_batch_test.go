package pm

import (
    "slices"
    "testing"
)

// listBatchPacket builds the PMWIN.H layout independently of the decoder.
// Both the array and the guest strings follow the four LBOXINFO fields.
func listBatchPacket(m *Machine, after int, labels ...string) (int, int) {
    const (
        info     = rasterPage
        array    = info + 4 * dwordBytes // LONG index, ULONG count and two reserved ULONGs.
        reserved = 0
    )

    m.words(info, after, len(labels), reserved, reserved)

    text := array + len(labels) * dwordBytes

    for i, label := range labels {
        m.words(array + i * dwordBytes, text)
        m.putText(text, label, guestPathBytes)

        text += guestPathBytes
    }

    return info, array
}

// TestListBatchAfter checks the positional difference between one LM_INSERTITEM
// and a batch. Index zero in LBOXINFO adds rows after the first original row.
func TestListBatchAfter(t *testing.T) {
    const (
        first  = 0
        second = 1
        fourth = 3
        marker = 0x6712 // Application tag on the selected original B.
    )

    m, list := selectionList(t, lsMultipleSel)

    m.send(list, lmSetItemHandle, second, marker)
    m.send(list, lmSelectItem, second, pmTrue)

    extra := []string{"X", "Y"}
    info, array := listBatchPacket(m, first, extra...)

    inserted := m.send(list, lmInsertMultItems, info, array)
    want := []string{"A", "X", "Y", "B", "C", "D", "E"}

    if inserted != len(extra) || !slices.Equal(m.controls[list].items, want) ||
        m.send(list, lmQueryItemHandle, fourth, unusedParam) != marker {
        t.Fatalf("inserted %d after row zero, got %v", inserted, m.controls[list].items)
    }

    checkListSelection(t, m, list, fourth, fourth)
}

// TestListBatchSort starts with an unsorted pair. Both the preexisting items
// and the batch must move, with selection and owner data still intact.
func TestListBatchSort(t *testing.T) {
    const (
        first = iota
        second
        third
        fourth
    )

    const (
        dTag = 0x4512
        bTag = 0x7823
    )

    cases := []struct {
        order  int
        labels []string
        d, b   int
    }{{
        order:  litSortAscending,
        labels: []string{"A", "B", "C", "D"},
        d:      fourth,
        b:      second,
    }, {
        order:  litSortDescending,
        labels: []string{"D", "C", "B", "A"},
        d:      first,
        b:      third,
    }}

    for _, sample := range cases {
        m, list := selectionList(t, lsMultipleSel | lsExtendedSel)

        m.send(list, lmDeleteAll, unusedParam, unusedParam)
        insertListText(m, list, litEnd, "D")
        insertListText(m, list, litEnd, "B")
        m.send(list, lmSetItemHandle, first, dTag)
        m.send(list, lmSetItemHandle, second, bTag)
        m.send(list, lmSelectItem, first, pmTrue)
        m.send(list, lmSelectItem, second, pmTrue)

        m.queue = nil
        extra := []string{"C", "A"}
        info, array := listBatchPacket(m, sample.order, extra...)

        inserted := m.send(list, lmInsertMultItems, info, array)
        c := m.controls[list]
        upper, lower := min(sample.d, sample.b), max(sample.d, sample.b)

        checkListSelection(t, m, list, sample.b, upper, lower)

        if inserted != len(extra) || !slices.Equal(c.items, sample.labels) ||
            m.send(list, lmQueryItemHandle, sample.d, unusedParam) != dTag ||
            m.send(list, lmQueryItemHandle, sample.b, unusedParam) != bTag ||
            c.list.anchor != sample.b || m.titles[list] != sample.labels[upper] || len(m.queue) != 0 {
            t.Fatalf("order %d inserted %d, rows %v, tags %v", sample.order, inserted, c.items, c.handles)
        }
    }
}

// TestListBatchCombo checks CBID_LIST, a single selection and the documented
// null-array option. The edit child must not accept list messages.
func TestListBatchCombo(t *testing.T) {
    const (
        id       = 239 // CBS_SIMPLE with a permanent list child.
        origin   = 0
        first    = 0
        selected = 2 // C sorts after two new labels.
        blanks   = 2
        reserved = 0
    )

    m := newAPIMachine(t)
    combo := m.addSystemControl(id, wcComboBox, cbsSimple, "", origin, origin, registryWidth, registryHeight)
    list := m.winWindowFromID(params{combo, comboListID})
    edit := m.winWindowFromID(params{combo, comboEditID})

    insertListText(m, combo, litEnd, "C")
    m.send(combo, lmSelectItem, first, pmTrue)

    extra := []string{"B", "A"}
    info, array := listBatchPacket(m, litSortAscending, extra...)

    if m.send(edit, lmInsertMultItems, info, array) != 0 ||
        m.send(list, lmInsertMultItems, info, array) != len(extra) ||
        m.send(combo, lmQuerySelection, litFirst, unusedParam) != selected {
        t.Fatal("combo children did not route sorted list insertion correctly")
    }

    m.words(info, litEnd, blanks, reserved, reserved)

    if m.send(combo, lmInsertMultItems, info, nullPointer) != blanks ||
        !slices.Equal(m.controls[combo].items, []string{"A", "B", "C", "", ""}) {
        t.Fatalf("null array produced %q", m.controls[combo].items)
    }
}

// TestListBatchBounds covers guest-width validation, malformed pointers and
// partial insertion. A bad row stops the batch without removing earlier rows.
func TestListBatchBounds(t *testing.T) {
    const (
        info     = rasterPage
        reserved = 0
        oneRow   = 1
        badIndex = 1 << wordBits // Would become the valid first index if truncated to SHORT.
        outside  = virtualAddressLimit
        limit    = 32768 // Maximum batch in IBM PM4 topic 611.
    )

    m, list := selectionList(t, lsMultipleSel)
    before := slices.Clone(m.controls[list].items)

    invalid := [][]int{
        {litEnd, 0, reserved, reserved},
        {litEnd, limit + 1, reserved, reserved},
        {litEnd, oneRow, pmTrue, reserved},
        {litEnd, oneRow, reserved, pmTrue},
        {badIndex, oneRow, reserved, reserved},
        {litSortDescending - 1, oneRow, reserved, reserved},
    }

    for _, words := range invalid {
        m.words(info, words...)

        if m.send(list, lmInsertMultItems, info, nullPointer) != 0 {
            t.Fatalf("accepted invalid LBOXINFO %v", words)
        }
    }

    m.words(info, litEnd, oneRow, reserved, reserved)

    if m.send(list, lmInsertMultItems, nullPointer, nullPointer) != 0 ||
        m.send(list, lmInsertMultItems, outside - dwordBytes, nullPointer) != 0 ||
        m.send(list, lmInsertMultItems, info, outside - singleUnit) != 0 ||
        !slices.Equal(m.controls[list].items, before) {
        t.Fatal("malformed input changed the list")
    }

    _, array := listBatchPacket(m, litEnd, "F", "G", "H")

    m.words(array + dwordBytes, outside)

    if got := m.send(list, lmInsertMultItems, info, array); got != oneRow ||
        !slices.Equal(m.controls[list].items, append(before, "F")) {
        t.Fatalf("bad PSZ produced %d new rows and %v", got, m.controls[list].items)
    }

    remaining := maxListItems - len(m.controls[list].items)

    m.words(info, litEnd, limit, reserved, reserved)

    if got := m.send(list, lmInsertMultItems, info, nullPointer); got != remaining ||
        m.send(list, lmInsertMultItems, info, nullPointer) != 0 ||
        m.send(list, lmQueryItemCount, unusedParam, unusedParam) != maxListItems {
        t.Fatalf("maximum request inserted %d, remaining capacity was %d", got, remaining)
    }
}
