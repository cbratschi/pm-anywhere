package pm

import "testing"

// TestRadioNavigation checks interleaved Tab, cursor and Space keys. Suspend
// the guest loop so the test can inspect the owner's actual WM_CONTROL event.
func TestRadioNavigation(t *testing.T) {
    const (
        beforeID   = 101 // Push buttons before and after the radio group.
        afterID    = 102
        firstID    = 203
        disabledID = 204
        hiddenID   = 205
        secondID   = 206
        explicitID = 207
        manualID   = 208
        noChar     = 0 // The host supplies a virtual key without a character.
        oneClick   = 1 // One BN_CLICKED per accepted activation.
    )

    m := newCallbackMachine(t, nil)
    m.process.mainSuspended = true
    button := func(id, style int) int {
        return m.addSystemControl(id, wcButton, style, "", 0, 0, registryWidth, registryHeight)
    }
    before := button(beforeID, bsPushButton | wsGroup)
    first := button(firstID, bsAutoRadioButton | wsGroup)
    disabled := button(disabledID, bsAutoRadioButton | wsDisabled)
    hidden := button(hiddenID, bsAutoRadioButton)
    second := button(secondID, bsAutoRadioButton)
    explicit := button(explicitID, bsAutoRadioButton | bsNoCursorSelect)
    manual := button(manualID, bsRadioButton)
    after := button(afterID, bsPushButton | wsGroup)
    m.owners[second] = m.frameHWND
    m.focus = before

    m.showWindow(hidden, false)

    type step struct {
        key, focus, selected, notify int
    }

    steps := []step{
        {vkTab, first, first, first},
        {vkRight, second, second, second},
        {vkDown, explicit, second, nullHandle},
        {vkSpace, explicit, explicit, explicit},
        {vkRight, manual, explicit, manual},
        {vkDown, first, first, first},
        {vkUp, manual, first, manual},
        {vkLeft, explicit, first, nullHandle},
        {vkTab, after, first, nullHandle},
        {vkBackTab, first, first, nullHandle},
        {vkBackTab, before, first, nullHandle},
    }

    for _, step := range steps {
        m.queue = nil

        if err := m.Key(noChar, step.key, noModifiers); err != nil {
            t.Fatal(err)
        }

        if m.focus != step.focus {
            t.Fatalf("key %d focused %d, want %d", step.key, m.focus, step.focus)
        }

        for _, h := range []int{first, disabled, hidden, second, explicit, manual} {
            selected := h == step.selected
            tab := m.values[pair{h, qwlStyle}] & wsTabStop != 0

            if m.checks[h] != guestBool(selected) || tab != selected {
                t.Fatalf("key %d left wrong check or tab state on %d", step.key, h)
            }
        }

        if m.enumDialogItem(m.clientHWND, before, ediNextTabItem) != step.selected ||
            m.enumDialogItem(m.clientHWND, after, ediPrevTabItem) != step.selected {
            t.Fatal("WinEnumDlgItem lost the checked radio button")
        }

        if step.notify == nullHandle {
            if len(m.queue) != 0 {
                t.Fatalf("unexpected notification on focus change %+v", m.queue)
            }

            continue
        }

        owner := m.owners[step.notify]
        mp1 := m.windowID(step.notify) | bnClicked << wordBits
        want := event{owner, wmControl, mp1, step.notify}

        if len(m.queue) != oneClick || m.queue[0].event != want {
            t.Fatalf("key %d generated %+v, want %+v", step.key, m.queue, want)
        }
    }
}

// TestRadioPageGroups sends BM_CLICK to an inactive page. The notification
// must see the new state and the other page must retain its selection.
func TestRadioPageGroups(t *testing.T) {
    const (
        bookID      = 311
        firstID     = 312
        secondID    = 313
        otherID     = 314
        group       = wsVisible | wsGroup | wsTabStop
        firstPage   = 1 // BKM page IDs are one-based.
        firstIndex  = 0 // BM_QUERYCHECKINDEX counts radio buttons from zero.
        secondIndex = 1
        notify      = rasterPage
        handle      = notify + dwordBytes
        state       = handle + dwordBytes
    )

    m := newCallbackMachine(t, nil)
    items := []dialogItem{
        {ID: firstID, Class: wcButton, Style: group | bsRadioButton},
        {ID: secondID, Class: wcButton, Style: wsVisible | bsAutoRadioButton},
        {ID: otherID, Class: wcButton, Style: group | bsAutoRadioButton},
    }
    m.Image.resources = map[resourceID][]byte{{rtDialog, registryDialogID}: registryDialog(items, wsVisible)}
    m.imports = []boundImport{{flatExport: &flatExport{name: "RegistryDialog", call: registryDialogProc}}}
    h := m.addSystemControl(bookID, wcNotebook, bksTabbedDialog, "", 0, 0, registryWidth, registryHeight)
    book := m.books[h]
    load := params{h, h, nullPointer, nullHandle, registryDialogID}
    a := m.loadDialog(load)
    b := m.loadDialog(load)
    book.pages = []bookPage{{window: a, style: bkaMajor}, {window: b, style: bkaMajor}}
    book.active = firstPage
    m.procs[b] = trapAddress(0)
    active := m.winWindowFromID(params{a, firstID})
    first := m.winWindowFromID(params{b, firstID})
    second := m.winWindowFromID(params{b, secondID})
    other := m.winWindowFromID(params{b, otherID})

    if m.send(first, bmQueryCheckIndex, unusedParam, unusedParam) != noCheckedRadio ||
        m.send(active, bmSetCheck, checked, unusedParam) != unchecked ||
        m.send(first, bmSetCheck, checked, unusedParam) != unchecked ||
        m.send(other, bmSetCheck, checked, unusedParam) != unchecked ||
        m.send(second, bmQueryCheckIndex, unusedParam, unusedParam) != firstIndex {
        t.Fatal("BM_SETCHECK or initial radio group index is incorrect")
    }

    m.send(second, bmClick, pmTrue, unusedParam)

    if m.word(notify) != secondID | bnClicked << wordBits || m.word(handle) != second ||
        m.word(state) != checked || m.checks[first] != unchecked || m.checks[active] != checked ||
        m.checks[other] != checked || m.send(first, bmQueryCheckIndex, unusedParam, unusedParam) != secondIndex {
        t.Fatal("BM_CLICK crossed a group or notified the owner before selecting the button")
    }

    if m.pages[b][0].Style & wsTabStop != 0 || m.pages[b][1].Style & wsTabStop == 0 ||
        m.enumDialogItem(b, first, ediPrevGroupItem) != second ||
        m.enumDialogItem(b, second, ediNextGroupItem) != first {
        t.Fatal("notebook retained stale tab stops or lost group boundaries")
    }
}
