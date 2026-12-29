package pm

import "testing"

// TestRadioSiblingOrder follows QW_TOP and QW_NEXT across a group created
// at HWND_BOTTOM. Moving its last button across a WS_GROUP boundary must
// change the group without recreating any controls.
func TestRadioSiblingOrder(t *testing.T) {
    const (
        origin     = 0 // Lower-left parent corner.
        unchanged  = 0 // SWP_ZORDER ignores position and size.
        firstID    = 301
        secondID   = 302
        otherID    = 303
        firstIndex = 0 // BM_QUERYCHECKINDEX counts radio buttons from zero.
        nextIndex  = 1
        start      = wsGroup | wsTabStop
        member     = 0 // No group boundary or initial tab stop.
    )

    m := newCallbackMachine(t, nil)
    parent := m.clientHWND
    radio := func(id, style int) int {
        return m.winCreateWindow(params{
            parent, systemClassPrefix | wcButton, nullPointer, wsVisible | bsAutoRadioButton | style,
            origin, origin, registryWidth, registryHeight, parent, hwndBottom, id,
        })
    }
    first := radio(firstID, start)
    second := radio(secondID, member)
    other := radio(otherID, start)

    if m.winQueryWindow(params{parent, qwTop}) != first ||
        m.winQueryWindow(params{first, qwNext}) != second ||
        m.winEnumDlgItem(params{parent, second, ediFirstGroupItem}) != first ||
        m.winEnumDlgItem(params{parent, first, ediLastGroupItem}) != second ||
        m.winEnumDlgItem(params{parent, first, ediNextTabItem}) != other {
        t.Fatal("dialog traversal disagrees with the HWND_BOTTOM sibling chain")
    }

    m.send(first, bmSetCheck, checked, unusedParam)
    m.send(other, bmSetCheck, checked, unusedParam)
    m.send(second, bmClick, pmTrue, unusedParam)

    if m.checks[first] != unchecked || m.checks[second] != checked || m.checks[other] != checked ||
        m.send(first, bmQueryCheckIndex, unusedParam, unusedParam) != nextIndex ||
        m.send(other, bmQueryCheckIndex, unusedParam, unusedParam) != firstIndex {
        t.Fatal("clicking the second radio changed the wrong group")
    }

    m.winSetWindowPos(params{second, other, unchanged, unchanged, unchanged, unchanged, swpZOrder})
    m.send(first, bmSetCheck, checked, unusedParam)
    m.send(second, bmClick, pmTrue, unusedParam)

    if m.winEnumDlgItem(params{parent, second, ediFirstGroupItem}) != other ||
        m.winEnumDlgItem(params{parent, first, ediNextGroupItem}) != first ||
        m.checks[first] != checked || m.checks[second] != checked || m.checks[other] != unchecked ||
        m.send(other, bmQueryCheckIndex, unusedParam, unusedParam) != nextIndex {
        t.Fatal("SWP_ZORDER did not move the button into the next radio group")
    }
}

// TestDialogChildOrder distinguishes a bad child from a bad dialog.
// The first child is a static label, so it differs from the first tab stop.
func TestDialogChildOrder(t *testing.T) {
    const (
        origin   = 0 // Lower-left parent corner.
        labelID  = 321
        firstID  = 322
        lastID   = 323
        nestedID = 324
    )

    m := newCallbackMachine(t, nil)
    parent := m.clientHWND
    label := m.addSystemControl(labelID, wcStatic, ssText, "", origin, origin, registryWidth, registryHeight)
    first := m.addSystemControl(firstID, wcButton, bsPushButton, "", origin, origin, registryWidth, registryHeight)
    last := m.addSystemControl(lastID, wcButton, bsPushButton, "", origin, origin, registryWidth, registryHeight)
    nested := m.winCreateWindow(params{
        first, systemClassPrefix | wcStatic, nullPointer, wsVisible | ssText,
        origin, origin, registryWidth, registryHeight, first, hwndBottom, nestedID,
    })

    if m.winEnumDlgItem(params{parent, nullHandle, ediFirstTabItem}) != first ||
        m.winEnumDlgItem(params{parent, nullHandle, ediLastTabItem}) != last ||
        m.winEnumDlgItem(params{parent, nested, ediNextTabItem}) != last ||
        m.winEnumDlgItem(params{parent, nested, ediPrevGroupItem}) != label {
        t.Fatal("WinEnumDlgItem did not traverse immediate children in dialog order")
    }

    m.destroyWindow(nested)

    if m.winEnumDlgItem(params{parent, nested, ediNextTabItem}) != label ||
        m.winEnumDlgItem(params{parent, nested, ediPrevGroupItem}) != label ||
        m.winEnumDlgItem(params{nested, nullHandle, ediFirstTabItem}) != nullHandle ||
        m.takePMError(false) & wordMask != pmerrInvalidHWND {
        t.Fatal("WinEnumDlgItem did not distinguish stale dialog and child handles")
    }
}

// TestControlGalleryRadioGroup checks that the PMApp sample places the two
// radio buttons between the WS_GROUP markers on Radio A and Push button.
func TestControlGalleryRadioGroup(t *testing.T) {
    const (
        radioA = 103 // IdRadioA, IdRadioB and IdPush in CONTROLS.PAS.
        radioB = 104
        push   = 105
    )

    m := runControlSample(t, "PMANYWHERE_TEST_CONTROLS")
    parent := m.clientHWND
    first := m.winWindowFromID(params{parent, radioA})
    second := m.winWindowFromID(params{parent, radioB})
    after := m.winWindowFromID(params{parent, push})

    if first == nullHandle || second == nullHandle || after == nullHandle ||
        m.winQueryWindow(params{first, qwNext}) != second ||
        m.winQueryWindow(params{second, qwNext}) != after ||
        m.checks[first] != checked || m.checks[second] != unchecked {
        t.Fatal("unexpected initial radio group in CONTROLS.PAS")
    }

    for _, h := range []int{second, first} {
        item := m.controls[h]
        x := item.X + item.W / 2
        y := m.Canvas().Height - 1 - item.Y - item.H / 2

        if err := m.Click(x, y); err != nil {
            t.Fatal(err)
        }

        if m.checks[first] != guestBool(h == first) || m.checks[second] != guestBool(h == second) ||
            m.winEnumDlgItem(params{parent, h, ediNextTabItem}) != after {
            t.Fatalf("radio %d was not the only checked tab stop before Push button", m.windowID(h))
        }
    }
}
