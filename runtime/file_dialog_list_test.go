package pm

import (
    "slices"
    "testing"
)

// Exercise the packed PMSTDDLG.H structure independently of the runtime's
// calculated offsets. The file table follows the 260-byte szFullFile buffer.
const (
    testFileDialog     = rasterPage + page / 4
    testFileDialogSize = 328                  // sizeof(FILEDLG) compiled for OS/2.
    testFileTable      = testFileDialog + 312 // papszFQFilename
    testFileCount      = testFileDialog + 316 // ulFQFCount
    testOpenMany       = 0x0500               // FDS_OPEN_DIALOG | FDS_MULTIPLESEL
    testFileDialogAPI  = "PMCTLS.4"
    freeFileListAPI    = "PMCTLS.6"
)

// multipleFileDialog opens WinFileDlg through a real x86 import and yields
// to the same host API as a PM application. No external LX file is needed.
func multipleFileDialog(t *testing.T) *Machine {
    t.Helper()

    const (
        dialogSlot = 0 // The test program imports only WinFileDlg.
        original   = "*.TXT"
    )

    //push FILEDLG, owner and parent, call WinFileDlg, drop arguments and return
    code := []byte{0x68}
    code = le.AppendUint32(code, testFileDialog)
    code = append(code, 0x6a, hwndDesktop, 0x6a, hwndDesktop, 0xb8)
    code = le.AppendUint32(code, uint32(trapAddress(dialogSlot)))
    code = append(code, 0xff, 0xd0, 0x83, 0xc4, 0x0c, nearReturn)

    m := newCallbackMachine(t, code)
    m.Drive = NewDrive()
    m.Name = "C:\\SELECT.EXE"
    m.StandardDialogs = true
    m.canOpenModal = m.bindImports([]string{testFileDialogAPI}) & mayOpenModal != 0

    m.set(ip, rasterPage)
    m.words(testFileDialog, testFileDialogSize, testOpenMany)
    m.putText(testFileDialog + filePathOffset, original, guestPathBytes)

    for _, path := range []string{"A.TXT", "B.TXT", "C.TXT", "D.TXT", "LONG NAME.TXT", "OTHER.BMP"} {
        if _, err := m.Drive.Put(path, nil); err != nil {
            t.Fatal(err)
        }
    }

    if err := m.Run(); err != nil || !m.Modal() || m.modal.files == nil || !m.modal.files.files.multipleList() {
        t.Fatal("WinFileDlg did not open a multiple-selection list", err)
    }

    return m
}

// TestFileDialogMultiple verifies Ctrl toggles, inclusive Shift ranges,
// keyboard cursor motion and the complete, display-ordered PAPSZ result.
func TestFileDialogMultiple(t *testing.T) {
    const (
        first = iota
        second
        third
        fourth
        fifth
    )

    m := multipleFileDialog(t)
    picker := m.modal.files
    h := picker.files.Handle

    if !slices.Equal(picker.files.items, []string{"A.TXT", "B.TXT", "C.TXT", "D.TXT", "LONG NAME.TXT"}) {
        t.Fatal("filter did not apply to file rows", picker.files.items)
    }

    gesture := func(row, key, flags int) {
        t.Helper()

        if err := m.SelectListRow(h, row, key, flags); err != nil {
            t.Fatal(err)
        }
    }

    gesture(fifth, noVirtualKey, noModifiers)
    gesture(second, noVirtualKey, kcCtrl)
    checkListSelection(t, m, h, second, second, fifth)
    gesture(fourth, noVirtualKey, kcShift)
    checkListSelection(t, m, h, fourth, second, third, fourth)
    gesture(litNone, vkUp, kcCtrl)
    checkListSelection(t, m, h, third, second, third, fourth)
    gesture(litNone, vkSpace, kcCtrl)
    checkListSelection(t, m, h, third, second, fourth)
    gesture(first, noVirtualKey, kcCtrl)
    gesture(fifth, noVirtualKey, kcCtrl)
    checkListSelection(t, m, h, fifth, first, second, fourth, fifth)

    if m.titles[picker.name.Handle] != "A.TXT" {
        t.Fatal("the first selected filename was not shown")
    }

    seen := false

    for _, field := range m.Canvas().Fields {
        if field.Handle == h {
            seen = field.CursorRow == fifth && slices.Equal(field.SelectedRows, []int{first, second, fourth, fifth})
            field.SelectedRows[0] = third
        }
    }

    if !seen {
        t.Fatal("missing selected rows in the shared field model")
    }

    checkListSelection(t, m, h, fifth, first, second, fourth, fifth)
    pressDialogButton(t, m, didOK)

    files := []string{"C:\\A.TXT", "C:\\B.TXT", "C:\\D.TXT", "C:\\LONG NAME.TXT"}
    table := m.word(testFileTable)

    if m.Modal() || m.word(testFileDialog + fileResultOffset) != didOK || table == nullPointer ||
        m.word(testFileCount) != len(files) || m.text(testFileDialog + filePathOffset) != files[0] ||
        m.word(table + len(files) * dwordBytes) != nullPointer {
        t.Fatal("invalid FILEDLG header, first filename or table terminator")
    }

    for i, file := range files {
        if got := m.text(m.word(table + i * dwordBytes)); got != file {
            t.Fatalf("file %d was %q, expected %q", i, got, file)
        }
    }

    if callOrdinal(t, m, freeFileListAPI, m.word(table)) != pmFalse ||
        callOrdinal(t, m, freeFileListAPI, table + dwordBytes) != pmFalse {
        t.Fatal("an interior pointer freed the table")
    }

    //never follow pointers that the guest may have replaced
    m.words(table, testFileDialog)

    if callOrdinal(t, m, freeFileListAPI, table) != pmTrue ||
        callOrdinal(t, m, freeFileListAPI, table) != pmFalse ||
        m.alloc[table] != 0 || m.word(testFileDialog) != testFileDialogSize {
        t.Fatal("WinFreeFileDlgList did not release exactly its own allocation")
    }
}

// TestFileDialogTypedOrCanceled distinguishes typed paths from list results
// and checks that cancel preserves the initial wildcard and allocates nothing.
func TestFileDialogTypedOrCanceled(t *testing.T) {
    const (
        typed    = "C:\\C.TXT"
        initial  = "*.TXT"
        selected = 1 // Second matching file, distinct from the typed path.
        noFiles  = 0
    )

    for _, button := range []int{didCancel, didOK} {
        m := multipleFileDialog(t)
        picker := m.modal.files
        want := initial

        if err := m.SetField(picker.files.Handle, "", selected); err != nil {
            t.Fatal(err)
        }

        if button == didOK {
            want = typed

            if err := m.SetField(picker.name.Handle, typed, litNone); err != nil {
                t.Fatal(err)
            }

            checkListSelection(t, m, picker.files.Handle, litNone)
        }

        pressDialogButton(t, m, button)

        if m.word(testFileDialog + fileResultOffset) != button ||
            m.text(testFileDialog + filePathOffset) != want || m.word(testFileTable) != nullPointer ||
            m.word(testFileCount) != noFiles || len(m.fileDialogLists) != 0 {
            t.Fatalf("unexpected result after command %d", button)
        }
    }
}

// TestFileDialogListOwnership checks abbreviated buffers, a one-item host
// choice, and stale list addresses reused by ordinary guest allocations.
func TestFileDialogListOwnership(t *testing.T) {
    const (
        picked     = "C:\\FIRST.TXT"
        single     = 1
        tooShort   = 312 // No room for the two trailing list fields.
        sentinel   = 0xcacacaca
        freeMemory = "DOSCALLS.304" // DosFreeMem.
    )

    m := newAPIMachine(t)
    m.Choose = func() string { return picked }

    m.words(testFileDialog, tooShort, testOpenMany)
    m.words(testFileTable, sentinel, sentinel)

    if callOrdinal(t, m, testFileDialogAPI, hwndDesktop, m.clientHWND, testFileDialog) != nullHandle ||
        m.word(testFileTable) != sentinel || m.word(testFileCount) != sentinel {
        t.Fatal("the abbreviated FILEDLG was overwritten")
    }

    m.words(testFileDialog, testFileDialogSize)

    if callOrdinal(t, m, testFileDialogAPI, hwndDesktop, m.clientHWND, testFileDialog) == nullHandle ||
        m.word(testFileCount) != single || m.word(testFileTable) == nullPointer {
        t.Fatal("the host chooser did not return a one-entry list")
    }

    table := m.word(testFileTable)

    if m.text(m.word(table)) != picked || m.word(table + dwordBytes) != nullPointer ||
        callOrdinal(t, m, freeMemory, table) != rcOK {
        t.Fatal("cannot release the original one-entry list through DosFreeMem")
    }

    if m.allocatePages(rasterPage, page, false) != rcOK || m.word(rasterPage) != table ||
        callOrdinal(t, m, freeFileListAPI, table) != pmFalse ||
        callOrdinal(t, m, freeFileListAPI, nullPointer) != pmFalse || m.alloc[table] != page {
        t.Fatal("a stale list reference affected a different allocation")
    }
}
