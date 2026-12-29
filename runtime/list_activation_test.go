package pm

import "testing"

// TestListActivation observes the two separate notifications, including the
// parent ID and HWND that a combination box supplies for its permanent list.
func TestListActivation(t *testing.T) {
    const (
        id     = 238 // A synthetic guest creates one control per test.
        origin = 0
        first  = 0
        second = 1
        single = 1 // One owner notification per action.
    )

    cases := []struct {
        class, style, selectCode, enterCode int
    }{
        {wcListBox, lsNoAdjustPos, lnSelect, lnEnter},
        {wcListBox, lsMultipleSel, lnSelect, lnEnter},
        {wcComboBox, cbsSimple, cbnLBSelect, cbnEnter},
    }

    for _, item := range cases {
        m := newCallbackMachine(t, nil)
        m.process.mainSuspended = true

        h := m.addSystemControl(id, item.class, item.style, "", origin, origin, registryWidth, registryHeight)
        list := h

        if item.class == wcComboBox {
            list = m.controlChild(h, comboListID)
        }

        for row, label := range []string{"First", "Second"} {
            m.putText(rasterPage, label, guestPathBytes)
            m.send(list, lmInsertItem, row, rasterPage)
        }

        // The two hosts use the same list gesture for an ordinary press.
        if err := m.SelectListRow(list, second, noVirtualKey, noModifiers); err != nil {
            t.Fatal(err)
        }

        changed := event{m.clientHWND, wmControl, id | item.selectCode << wordBits, h}

        if m.focus != list || len(m.queue) != single || m.queue[0].event != changed {
            t.Fatalf("selection of class %d, focus %d, queue %v", item.class, m.focus, m.queue)
        }

        activated := event{m.clientHWND, wmControl, id | item.enterCode << wordBits, h}

        for _, gesture := range []pair{{litNone, vkNewline}, {litNone, vkEnter}, {second, vkEnter}} {
            m.queue = nil

            if err := m.SelectListRow(list, gesture[0], gesture[1], noModifiers); err != nil {
                t.Fatal(err)
            }

            if len(m.queue) != single || m.queue[0].event != activated ||
                m.send(list, lmQuerySelection, litFirst, unusedParam) != second {
                t.Fatalf("activation of class %d with %v changed the selection or owner message %v",
                    item.class, gesture, m.queue)
            }
        }

        m.queue = nil

        if err := m.SelectListRow(list, first, vkEnter, noModifiers); err != nil || len(m.queue) != 0 {
            t.Fatal("a different row accepted a delayed double-click", err)
        }

        m.Disabled[h] = true

        if err := m.SelectListRow(list, second, vkEnter, noModifiers); err != nil || len(m.queue) != 0 {
            t.Fatal("a disabled list accepted a double-click", err)
        }

        m.destroyWindow(h)

        if err := m.SelectListRow(list, second, vkEnter, noModifiers); err != nil || len(m.queue) != 0 {
            t.Fatal("a destroyed list retained an activation target", err)
        }
    }
}

// TestFileDialogActivation exercises Return and double-click in the real
// WinFileDlg import. The owner must receive the complete selected path table,
// including rows other than the current list cursor.
func TestFileDialogActivation(t *testing.T) {
    const (
        first     = 0
        third     = 2
        firstPath = "C:\\A.TXT"
        thirdPath = "C:\\C.TXT"
        selected  = 2 // The first and third matching files.
    )

    for _, row := range []int{litNone, third} {
        m := multipleFileDialog(t)
        list := m.modal.files.files.Handle

        if err := m.SelectListRow(list, first, noVirtualKey, noModifiers); err != nil {
            t.Fatal(err)
        }

        if err := m.SelectListRow(list, third, noVirtualKey, kcCtrl); err != nil || !m.Modal() {
            t.Fatal("selection alone dismissed the dialog", err)
        }

        if err := m.SelectListRow(list, row, vkEnter, noModifiers); err != nil || m.Modal() {
            t.Fatal("file activation did not accept the selection", err)
        }

        table := m.word(testFileTable)

        if m.word(testFileDialog + fileResultOffset) != didOK || m.word(testFileCount) != selected ||
            table == nullPointer || m.text(m.word(table)) != firstPath ||
            m.text(m.word(table + dwordBytes)) != thirdPath ||
            callOrdinal(t, m, freeFileListAPI, table) != pmTrue {
            t.Fatal("file activation lost part of the guest's selection")
        }
    }
}

// TestFileDialogActivationRechecksFiles deletes an in-memory fixture between
// the two clicks. The file must pass the same checks as an OK button press.
func TestFileDialogActivationRechecksFiles(t *testing.T) {
    const (
        first     = 0
        firstPath = "C:\\A.TXT"
    )

    m := multipleFileDialog(t)
    files := m.modal.files
    list := files.files.Handle

    if err := m.SelectListRow(list, first, noVirtualKey, noModifiers); err != nil {
        t.Fatal(err)
    }

    delete(m.Drive.files, firstPath)

    if err := m.SelectListRow(list, first, vkEnter, noModifiers); err != nil ||
        !m.Modal() || m.titles[files.notice] != "File not found." {
        t.Fatal("double-click bypassed virtual file validation", err)
    }

    pressDialogButton(t, m, didCancel)
}
