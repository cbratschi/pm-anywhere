package pm

import (
    "slices"
    "strings"
    "testing"
)

// TestDialogKeys distinguishes the synchronous BM_CLICK from WinDefDlgProc
// and the WM_COMMAND posted by WC_FRAME. Both must retain high USHORT IDs.
func TestDialogKeys(t *testing.T) {
    const (
        entryID   = 0xa211 // Unrelated synthetic control IDs.
        defaultID = 0xa21c
        otherID   = 0x93b0
        observer  = 0 // One callback for both push buttons.
        origin    = 0 // Lower-left client origin.
        flags     = kcVirtualKey | singleKey
    )

    m := newCallbackMachine(t, nil)
    dialog := m.clientHWND
    add := func(id, class, style int) int {
        return m.addSystemControl(id, class, style, "", origin, origin, registryWidth, registryHeight)
    }
    entry := add(entryID, wcEntryField, wsVisible)
    primary := add(defaultID, wcButton, bsPushButton | bsDefault)
    other := add(otherID, wcButton, bsPushButton)

    var clicks []event

    observe := func(_ *Machine, p params) int {
        clicks = append(clicks, event{p[0], p[1], p[2], p[3]})

        return unhandledMessage
    }

    m.imports = []boundImport{{flatExport: &flatExport{name: "ObserveDialogButton", call: observe}}}
    m.procs[primary], m.procs[other] = trapAddress(observer), trapAddress(observer)
    m.parents[dialog] = m.frameHWND
    m.focus = entry
    m.queue = nil

    enter := params{dialog, wmChar, flags, vkEnter << wordBits}
    newline := params{dialog, wmChar, flags, vkNewline << wordBits}
    escape := params{dialog, wmChar, flags, vkEsc << wordBits}

    if m.winDefDlgProc(enter) != pmTrue {
        t.Fatal("Enter was not handled")
    }

    m.focus = other

    if m.winDefDlgProc(newline) != pmTrue || m.winDefDlgProc(escape) != pmTrue {
        t.Fatal("Return or Escape was not handled")
    }

    expected := []event{
        {primary, bmClick, pmFalse, unusedParam},
        {other, bmClick, pmFalse, unusedParam},
    }

    if !slices.Equal(clicks, expected) {
        t.Fatalf("synchronous button messages %v, want %v", clicks, expected)
    }

    newline[0], escape[0] = m.frameHWND, m.frameHWND

    if m.frameMessage(newline) != pmTrue || m.frameMessage(escape) != pmTrue {
        t.Fatal("frame did not handle Return or Escape")
    }

    m.Disabled[primary] = true
    m.focus = entry
    enter[0] = m.frameHWND

    if m.frameMessage(enter) != unhandledMessage || !slices.Equal(clicks, expected) {
        t.Fatalf("disabled default or frame invoked a button: %v", clicks)
    }

    posted := []event{
        {dialog, command, didCancel, cmdSrcPushButton},
        {m.frameHWND, command, otherID, cmdSrcPushButton},
        {m.frameHWND, command, didCancel, cmdSrcPushButton},
    }

    if got := queuedEvents(m.queue); !slices.Equal(got, posted) {
        t.Fatalf("queued dialog actions %v, want %v", got, posted)
    }
}

// TestDialogAcceleratorScope keeps the active WC_FRAME and queue tables
// available while the owner shares a presentation during WinProcessDlg.
func TestDialogAcceleratorScope(t *testing.T) {
    const (
        ownerAction  = 0x9172 // Independent ACCELTABLE command codes.
        dialogAction = 0x9a42
        queueAction  = 0x93c1
    )

    m := newCallbackMachine(t, nil)
    dialog := m.next()
    key := event{dialog, wmChar, kcVirtualKey | singleKey, vkEsc << wordBits}
    attach := func(target, action int) {
        m.accels[target] = testAccelTable(t, m, guestCodePage, accelRecord{afVirtualKey, vkEsc, action})
    }
    expect := func(target, action int) {
        t.Helper()

        want := event{target, command, action, cmdSrcAccelerator}

        if got, ok := m.keyAccelerator(key, guestCodePage); !ok || got != want {
            t.Fatalf("Escape translation %v, want %v", got, want)
        }
    }

    attach(m.frameHWND, ownerAction)
    expect(m.frameHWND, ownerAction)

    ownerTable := m.accels[m.frameHWND]
    m.parents[dialog] = hwndDesktop
    m.systemClasses[dialog] = wcFrame
    m.modal = &modalDialog{frame: dialog}
    m.clientHWND = dialog

    if got, ok := m.keyAccelerator(key, guestCodePage); ok {
        t.Fatalf("the suspended frame consumed Escape: %v", got)
    }

    attach(nullHandle, queueAction)
    expect(dialog, queueAction)

    table := testAccelTable(t, m, guestCodePage, accelRecord{afVirtualKey, vkEsc, dialogAction})

    if m.send(dialog, wmSetAccelTable, table, unusedParam) != pmTrue ||
        m.send(dialog, wmQueryAccelTable, unusedParam, unusedParam) != table ||
        m.winDefDlgProc(params{dialog, wmQueryAccelTable}) != table || m.accels[m.frameHWND] != ownerTable {
        t.Fatal("the program-built dialog changed the suspended owner's accelerator table")
    }

    expect(dialog, dialogAction)

    close := event{dialog, wmSysCommand, scClose, cmdSrcAccelerator}

    m.postAccelerator(close, m.commandTarget())

    if got := queuedEvents(m.queue); !slices.Equal(got, []event{close}) {
        t.Fatalf("system accelerator posted %v, want %v", got, close)
    }
}

// TestNotebookActivation searches only the current page for a default
// push button, even when both page templates use the same control ID.
func TestNotebookActivation(t *testing.T) {
    const (
        bookID   = 0x4b20 // Synthetic notebook and shared child IDs.
        actionID = 0x4c30
        first    = 1 // BKM page IDs are one-based.
        second   = 2
        origin   = 0 // Lower-left client origin.
    )

    m := newCallbackMachine(t, nil)
    items := []dialogItem{{ID: actionID, Class: wcButton, Style: wsVisible | bsDefault | bsPushButton}}
    m.Image.resources = map[resourceID][]byte{{rtDialog, registryDialogID}: registryDialog(items, wsVisible)}
    h := m.addSystemControl(bookID, wcNotebook, bksTabbedDialog, "", origin, origin, registryWidth, registryHeight)
    book := m.books[h]
    load := params{h, h, nullPointer, nullHandle, registryDialogID}
    a, b := m.loadDialog(load), m.loadDialog(load)
    book.pages = []bookPage{{window: a, style: bkaMajor}, {window: b, style: bkaMajor}}

    for _, page := range []int{first, second} {
        book.active = page
        expected := m.winWindowFromID(params{book.pages[page - 1].window, actionID})

        if got := m.activationButton(m.clientHWND); got != expected || got == nullHandle {
            t.Fatalf("active page %d chose button %d, want %d", page, got, expected)
        }
    }
}

// TestComboEntryFocus preserves the PM target after a tab stop or a click.
// Only an editable combo or its edit child can submit the visible draft.
func TestComboEntryFocus(t *testing.T) {
    const (
        comboID = 0x93cd // Synthetic control ID, independent of CBID_EDIT.
        origin  = 0      // Lower-left client origin.
        value   = "Unchanged"
    )

    for _, style := range []int{cbsSimple, cbsDropdown, cbsDropdownList} {
        m := newCallbackMachine(t, nil)
        m.process.mainSuspended = true
        m.frameFlags = fcfDlgBorder
        h := m.addSystemControl(comboID, wcComboBox, style, value, origin, origin, registryWidth, registryHeight)
        edit := m.controlChild(h, comboEditID)
        list := m.controlChild(h, comboListID)

        for _, focus := range []int{h, edit, list} {
            m.focus = focus
            m.queue = nil
            allowed := style != cbsDropdownList && focus != list
            ran, err := m.EntryKey(h, value, vkEsc, noModifiers)

            if err != nil || ran != allowed {
                t.Fatalf("style %d target %d ran=%v, want %v, err=%v", style, focus, ran, allowed, err)
            }

            var want []event

            if allowed {
                want = []event{{focus, wmChar, kcVirtualKey | singleKey, vkEsc << wordBits}}
            }

            if got := queuedEvents(m.queue); !slices.Equal(got, want) {
                t.Fatalf("style %d target %d got %v, want %v", style, focus, got, want)
            }
        }
    }
}

// TestPMViewEntryKeys filters File Open through the original combo's edit
// child. A wildcard keeps the dialog open. A name opens that exact image.
// Escape must return to the previous image without running its accelerator.
func TestPMViewEntryKeys(t *testing.T) {
    const (
        selected = "SPIRAL.BMP"
        other    = "JULIA.BMP"
        mask     = "JUL*.BMP"
    )

    for _, key := range []int{vkNewline, vkEnter, vkEsc} {
        m := openPMViewPair(t)
        handle := nullHandle

        for _, field := range m.Canvas().Fields {
            if field.Editable && !field.ReadOnly {
                handle = field.Handle

                break
            }
        }

        if handle == nullHandle {
            t.Fatal("missing editable file name")
        }

        if key == vkNewline {
            _, err := m.FocusField(handle)

            finishPMViewStep(t, m, err)
        } else {
            //find the actual tab stop without assuming a particular layout
            for range m.dialogStops(m.clientItems()) {
                finishPMViewStep(t, m, m.TabDialog(nullHandle, false))

                if m.fieldFocus() == handle {
                    break
                }
            }
        }

        send := func(text string, vk int) {
            t.Helper()

            ran, err := m.EntryKey(handle, text, vk, noModifiers)

            finishPMViewStep(t, m, err)

            if !ran {
                t.Fatalf("file name editor ignored key %d", vk)
            }
        }

        if key != vkEsc {
            send(mask, key)

            if !m.Modal() || m.fieldFocus() != handle {
                t.Fatalf("file mask lost the focused entry after key %d", key)
            }

            requireDialogLabel(t, m, other)

            for _, run := range m.Canvas().Runs {
                if run.Text == selected {
                    t.Fatalf("file mask retained %q", selected)
                }
            }
        }

        send(other, key)

        want := other

        if key == vkEsc {
            want = selected
        }

        if m.Modal() || !strings.Contains(m.Title(), want) {
            t.Fatalf("file name key %d left %q, want %q", key, m.Title(), want)
        }
    }
}
