package pm

import (
    "bytes"
    "testing"
)

// TestCompoundEntry preserves application-defined text and rejects invalid
// edits through the same PM rules used in dialogs and ordinary clients.
func TestCompoundEntry(t *testing.T) {
    const (
        root    = "C:\\"
        page    = "about:settings(general)"
        tooLong = 1 // Exceed the current entry limit by a single byte.
    )

    m := loadTest(t, "fbrowser.zip", "FBROWSER.EXE", root)

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    view := m.Browser()
    field := m.controls[view.EntryHandle]

    if field == nil || field.Class != wcEntryField || !m.visibleField(field) || view.EntryLimit <= 0 {
        t.Fatal("toolbar field is missing from the active control hierarchy")
    }

    for _, input := range []string{"a\x00b", "a\nb", string(bytes.Repeat([]byte("A"), view.EntryLimit + tooLong))} {
        if err := m.EnterAddress(input); err == nil || m.Browser().Address != root {
            t.Fatal("the control accepted invalid entry text")
        }
    }

    if err := m.SetField(view.EntryHandle, page, litNone); err != nil {
        t.Fatal(err)
    }

    if m.Browser().Address != page || m.focus != view.EntryHandle {
        t.Fatal("editing a toolbar entry did not retain the typed text or focus")
    }

    if err := m.EnterAddress(page); err != nil || len(m.Browser().Fields) == 0 {
        t.Fatalf("Enter did not activate the edited field: %v", err)
    }
}

// TestFilePointerInput exercises a binary document larger than a single
// I/O transfer. Neither a mouse click nor an entry submission may be
// intercepted by inspecting the filename, label geometry or file bytes.
func TestFilePointerInput(t *testing.T) {
    const (
        name    = "C:\\RANGE.BIN"
        root    = "C:\\"
        size    = 512 * 1024 // Half a MiB, enough for several worker slices.
        width   = 740        // Original layout with all fixture rows visible.
        height  = 408
        insideX = 3 // Interior of the first visible letter, in pels.
        insideY = 6
    )

    m := loadTest(t, "fbrowser.zip", "FBROWSER.EXE", root)
    data := make([]byte, size)

    for i := range data {
        data[i] = byte(i)
    }

    if _, err := m.Drive.Put(name, data); err != nil {
        t.Fatal(err)
    }

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    if err := m.Resize(width, height); err != nil {
        t.Fatal(err)
    }

    row := browserLine(t, m, "RANGE.BIN")

    if err := m.Click(row.X + insideX, row.Y + insideY); err != nil {
        t.Fatal(err)
    }

    for m.Busy() {
        if err := m.Run(); err != nil {
            t.Fatal(err)
        }
    }

    if m.Stopped() || m.Browser().Address != name ||
        len(m.TakeDialogs()) != 0 || !bytes.Equal(data, m.Drive.files[name]) {
        t.Fatal("the guest did not receive the click on its original document")
    }

    if err := m.EnterAddress(root); err != nil {
        t.Fatal(err)
    }

    browserLine(t, m, "RANGE.BIN")
}
