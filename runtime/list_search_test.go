package pm

import (
    "strings"
    "testing"
)

// TestListSearch exercises LM_SEARCHSTRING through a standalone list, a
// combination box and CBID_LIST. The search wraps back to the previous row
// only after checking every other row. It never acts as a selection.
func TestListSearch(t *testing.T) {
    const (
        standaloneID = 246 // Synthetic controls in one client.
        comboID      = 247
        left         = 0
        width        = 144
        height       = 102

        first        = 0
        second       = 1
        third        = 2
        fourth       = 3
        exact        = lssCaseSensitive
        prefix       = exact | lssPrefix
        contains     = exact | lssSubstring
        unknown      = 0x8000 // Undefined flag in the low USHORT.
        invalidStart = litFirst - 1
    )

    m := newAPIMachine(t)
    standalone := m.addSystemControl(standaloneID, wcListBox, lsMultipleSel, "", left, left, width, height)
    combo := m.addSystemControl(comboID, wcComboBox, cbsSimple, "", width, left, width, height)
    rows := []string{"Bücher", "Alte Bücher", "Bücherregal", "Bücher"}

    for _, h := range []int{standalone, combo} {
        if got := m.send(h, lmSearchString, litFirst << wordBits | exact, rasterPage); got != litNone {
            t.Fatalf("empty list returned %d", got)
        }

        for row, text := range rows {
            m.putText(rasterPage, text, guestPathBytes)

            if m.send(h, lmInsertItem, row, rasterPage) != row {
                t.Fatal("LM_INSERTITEM failed")
            }
        }

        m.send(h, lmSelectItem, second, pmTrue)
    }

    m.queue = nil

    cases := []struct {
        query                   string
        command, previous, want int
    }{
        {"Bücher", exact, litFirst, first},
        {"Bücher", exact, first, fourth},
        {"Bücher", exact, fourth, first},
        {"Bücher", prefix, first, third},
        {"Bücher", contains, first, second},
        {"Bücher", contains, third, fourth},
        {"bücher", contains, litFirst, litNone},
        {"Bü", exact, litFirst, litNone},
        {"regal", prefix, litFirst, litNone},
        {"regal", contains, third, third},
        {"Bücher", exact, len(rows), litError},
        {"Bücher", exact, invalidStart, litError},
        {"Bücher", unknown | exact, litFirst, litError},
        {"Bücher", prefix | contains, litFirst, litError},
    }

    for _, h := range []int{standalone, combo, m.controlChild(combo, comboListID)} {
        for _, sample := range cases {
            m.putText(rasterPage, sample.query, guestPathBytes)

            mp1 := sample.previous << wordBits | sample.command

            if got := m.send(h, lmSearchString, mp1, rasterPage); got != sample.want {
                t.Fatalf("search %q with %#x after %d returned %d, want %d",
                    sample.query, sample.command, sample.previous, got, sample.want)
            }
        }

        if m.send(h, lmQuerySelection, litFirst, unusedParam) != second {
            t.Fatal("search changed selection")
        }
    }

    if len(m.queue) != 0 || m.titles[combo] != rows[second] ||
        m.send(standalone, lmQuerySelection, litCursor, unusedParam) != second {
        t.Fatal("search affected the owner, entry or list cursor")
    }
}

// TestListSearchBuffer verifies the bounded ASCIIZ scan at a page boundary.
// An error must leave the CPU available for the next valid request.
func TestListSearchBuffer(t *testing.T) {
    const (
        listID  = 241 // Synthetic list in the test client.
        origin  = 0
        width   = 128
        height  = 72
        first   = 0
        query   = "X"
        options = litFirst << wordBits | lssCaseSensitive
        count   = maxGuestText + singleUnit
    )

    m := newAPIMachine(t)
    h := m.addSystemControl(listID, wcListBox, lsNoAdjustPos, "", origin, origin, width, height)

    m.write(rasterPage, []byte(strings.Repeat(query, count)))

    for _, address := range []int{nullPointer, rasterPage, virtualAddressLimit - singleUnit} {
        if m.send(h, lmSearchString, options, address) != litError {
            t.Fatalf("accepted invalid search string at %#x", address)
        }
    }

    end := rasterPage + page - len(query) - singleUnit

    m.putText(end, query, len(query) + singleUnit)

    if m.send(h, lmInsertItem, first, end) != first ||
        m.send(h, lmSearchString, options, end) != first {
        t.Fatal("did not recognize the terminator at the page boundary")
    }
}
