package pm

import (
    "bytes"
    "strings"
    "testing"
)

// TestEntryProtection checks the initial style, the previous value returned
// by EM_SETREADONLY and a delayed edit arriving after the guest locked a field.
func TestEntryProtection(t *testing.T) {
    m := &Machine{Presentation: newPresentation()}
    handle := m.next()
    field := &standardControl{
        dialogItem: dialogItem{
            Handle: handle,
            Class:  6,
            Style:  0x80000020,
        },
        owner: client,
    }

    m.controls[handle] = field
    m.titles[handle] = "Original"

    if m.send(handle, 0x14a, 0, 0) != 1 ||
        m.send(handle, 0x14b, 0x10000, 0) != 1 ||
        m.send(handle, 0x14a, 0, 0) != 0 ||
        m.send(handle, 0x14b, 1, 0) != 0 {
        t.Fatal("entry failed to report its previous protection state")
    }

    if err := m.SetField(handle, "Late edit", -1); err != nil {
        t.Fatal(err)
    }

    if m.titles[handle] != "Original" || m.focus != client || len(m.queue) != 0 {
        t.Fatal("a stale editor changed the protected entry")
    }

    field.Class = 2
    field.Style = 0x80000001

    entry := m.controlChild(handle, comboEditID)

    if m.send(entry, 0x14b, 1, 0) != 0 || m.send(handle, 0x14a, 0, 0) != 1 {
        t.Fatal("the combo and its entry did not share the same protection state")
    }

    if err := m.SetField(handle, "Late combo edit", -1); err != nil {
        t.Fatal(err)
    }

    if m.titles[handle] != "Original" || field.Style != 0x80000001 ||
        m.send(entry, 0x14b, 0, 0) != 1 || m.send(handle, 0x14a, 0, 0) != 0 {
        t.Fatal("protecting an entry changed the combo style or text")
    }
}

// TestPMViewFileOperations copies the source, saves a negative over the
// original and moves the edited file. All three commands run inside virtual C.
func TestPMViewFileOperations(t *testing.T) {
    m, _ := pmViewPair(t)
    source, err := m.Drive.CopyFile("SPIRAL.BMP")

    if err != nil {
        t.Fatal(err)
    }

    original := pmViewBMPPixels(t, m, "SPIRAL.BMP")

    transferPMViewFile(t, m, 1029, "BACKUP")

    for _, id := range []int{1087, 1006} {
        if err := m.Command(id); err != nil {
            t.Fatal(err)
        }

        for m.Busy() {
            if err := m.Run(); err != nil {
                t.Fatal(err)
            }
        }
    }

    saved := pmViewBMPPixels(t, m, "SPIRAL.BMP")

    if len(saved) != 640 * 420 * 3 || len(original) != len(saved) {
        t.Fatalf("unexpected bitmap sizes %d and %d", len(original), len(saved))
    }

    for i, value := range saved {
        if value != ^original[i] {
            t.Fatalf("the saved negative differs at byte %d", i)
        }
    }

    transferPMViewFile(t, m, 1030, "EDITED")

    backup, err := m.Drive.CopyFile("BACKUP/SPIRAL.BMP")

    if err != nil || !bytes.Equal(backup, source) {
        t.Fatalf("the backup changed after saving or moving the original, %v", err)
    }

    if _, err := m.Drive.CopyFile("SPIRAL.BMP"); err == nil {
        t.Fatal("moving the image left the original in place")
    }

    moved := pmViewBMPPixels(t, m, "EDITED/SPIRAL.BMP")

    if !bytes.Equal(moved, saved) || !strings.Contains(m.Title(), "JULIA.BMP") {
        t.Fatalf("unexpected file or active document after moving the image, %q", m.Title())
    }
}

// transferPMViewFile enters the target folder in the original Copy or Move
// dialog. The guest must lock the source and leave the target editable.
func transferPMViewFile(t *testing.T, m *Machine, commandID int, folder string) {
    t.Helper()

    if _, err := m.Drive.Put(folder + "/README.TXT", nil); err != nil {
        t.Fatal(err)
    }

    if err := m.Command(commandID); err != nil {
        t.Fatal(err)
    }

    var protected bool
    var target int

    for _, field := range m.Canvas().Fields {
        if field.Text == "C:\\" {
            protected = field.ReadOnly
        }

        if field.Editable && !field.ReadOnly {
            target = field.Handle
        }
    }

    if !protected || target == 0 {
        t.Fatalf("incorrect source or target protection in %q", m.Title())
    }

    if err := m.SetField(target, "C:\\" + folder, -1); err != nil {
        t.Fatal(err)
    }

    clickPMViewLabel(t, m, "OK")

    for m.Busy() {
        if err := m.Run(); err != nil {
            t.Fatal(err)
        }
    }

    if m.Modal() || m.ExitCode != -1 || len(m.TakeDialogs()) != 0 {
        t.Fatalf("file operation %d failed in %q", commandID, m.Title())
    }
}
