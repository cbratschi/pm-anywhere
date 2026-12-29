package pm

import (
    "slices"
    "testing"
)

// selectionList creates a stock WC_LISTBOX with enough items to exercise
// row insertion, deletion and inclusive range selection.
func selectionList(t *testing.T, style int) (*Machine, int) {
    t.Helper()

    const (
        id     = 58 // Distinct guest list control ID.
        origin = 0  // Lower-left corner of the test client.
    )

    m := newAPIMachine(t)
    h := m.addSystemControl(id, wcListBox, style, "", origin, origin, registryWidth, registryHeight)

    for i, name := range []string{"A", "B", "C", "D", "E"} {
        m.putText(rasterPage, name, guestPathBytes)

        if row := m.send(h, lmInsertItem, i, rasterPage); row != i {
            t.Fatalf("inserted %q at %d, expected %d", name, row, i)
        }
    }

    return m, h
}

// checkListSelection enumerates selected items exactly as an application
// would, with a bounded number of LM_QUERYSELECTION requests.
func checkListSelection(t *testing.T, m *Machine, handle, cursor int, expected ...int) {
    t.Helper()

    previous := litFirst

    for _, row := range expected {
        next := m.send(handle, lmQuerySelection, previous, unusedParam)

        if next != row {
            t.Fatalf("next selected row after %d is %d, want %d", previous, next, row)
        }

        previous = next
    }

    if next := m.send(handle, lmQuerySelection, previous, unusedParam); next != litNone {
        t.Fatalf("unexpected additional selection %d after %d", next, previous)
    }

    if got := m.send(handle, lmQuerySelection, litCursor, unusedParam); got != cursor {
        t.Fatalf("list cursor %d, want %d", got, cursor)
    }
}

// TestListMultipleSelection checks LM_SELECTITEM, LIT_NONE and LIT_CURSOR,
// plus index shifts and the unchanged single-selection query contract.
func TestListMultipleSelection(t *testing.T) {
    const (
        first = iota
        second
        third
        fourth
        fifth
        sixth
    )

    m, h := selectionList(t, lsMultipleSel)

    if m.send(h, lmSelectItem, fourth, pmTrue) != pmTrue ||
        m.send(h, lmSelectItem, second, pmTrue) != pmTrue ||
        m.send(h, lmSelectItem, third, pmFalse) != pmFalse ||
        m.send(h, lmSelectItem, sixth, pmTrue) != pmFalse {
        t.Fatal("unexpected selection or deselection return code")
    }

    checkListSelection(t, m, h, second, second, fourth)

    const notifications = 2 // Only the two changed rows notify the owner.

    if len(m.queue) != notifications || m.queue[0].event[1] != wmControl ||
        m.queue[0].event[2] >> wordBits != lnSelect || m.queue[0].event[3] != h {
        t.Fatalf("unexpected list notifications %v", m.queue)
    }

    m.putText(rasterPage, "Inserted", guestPathBytes)
    m.send(h, lmInsertItem, first, rasterPage)
    checkListSelection(t, m, h, third, third, fifth)
    m.send(h, lmDeleteItem, third, unusedParam)
    checkListSelection(t, m, h, litNone, fourth)

    if m.titles[h] != "D" || m.send(h, lmSelectItem, litNone, pmTrue) != pmTrue {
        t.Fatal("deleting the top choice lost the remaining selection")
    }

    checkListSelection(t, m, h, litNone)
    m.send(h, lmSelectItem, second, pmTrue)
    m.send(h, lmDeleteAll, unusedParam, unusedParam)
    checkListSelection(t, m, h, litNone)

    single, list := selectionList(t, lsNoAdjustPos)

    single.send(list, lmSelectItem, first, pmTrue)
    single.send(list, lmSelectItem, third, pmTrue)

    if single.send(list, lmQuerySelection, fourth, unusedParam) != third ||
        single.send(list, lmSelectItem, litNone, pmTrue) != pmTrue ||
        single.send(list, lmQuerySelection, litFirst, unusedParam) != litNone {
        t.Fatal("the single-selection list did not ignore the starting index")
    }
}

// TestListSimpleGestures distinguishes independent toggles from the
// extended-selection interface. Moving the cursor need not change any row.
func TestListSimpleGestures(t *testing.T) {
    const (
        first = iota
        second
        third
    )

    m, h := selectionList(t, lsMultipleSel)
    c := m.controls[h]
    list := c.listState()
    extended := c.Style & lsExtendedSel != 0

    if !list.choose(first, noVirtualKey, noModifiers, extended) ||
        !list.choose(third, noVirtualKey, noModifiers, extended) ||
        !slices.Equal(list.rows, []int{first, third}) {
        t.Fatalf("simple clicks replaced earlier rows %v", list.rows)
    }

    if list.choose(m.listKeyRow(c, vkUp), vkUp, noModifiers, extended) || list.cursor != second ||
        !list.choose(m.listKeyRow(c, vkSpace), vkSpace, noModifiers, extended) ||
        !list.choose(first, noVirtualKey, noModifiers, extended) ||
        !slices.Equal(list.rows, []int{second, third}) {
        t.Fatalf("unexpected keyboard or pointer toggle %v", list.rows)
    }
}
