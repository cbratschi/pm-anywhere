package pm

import (
    "image"
    "strings"
    "testing"
)

// TestMDIEditorNewWindows checks the guest's automatic cascade before any
// Window menu command. Each new document advances by the system menu width.
func TestMDIEditorNewWindows(t *testing.T) {
    const (
        newFile   = 24331 // File > New in the original RT_MENU.
        documents = 3     // Two consecutive offsets fit the initial parent.
    )

    m := loadTest(t, "mdiedit.zip", "mdiedit.exe", "")

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    step := systemValue(svCxMinMaxButton)
    children := make(map[int]image.Rectangle)

    var first image.Rectangle

    for i := range documents {
        if err := m.Command(newFile); err != nil {
            t.Fatal(err)
        }

        frame := m.parents[m.focus]
        bounds := m.windowRect(frame)

        if m.childFrame(frame) == nil || bounds.Empty() || !children[frame].Empty() {
            t.Fatalf("New did not focus a fresh document frame, got %#x at %v", frame, bounds)
        }

        if i == 0 {
            first = bounds
        }

        want := first.Add(image.Pt(i * step, -i * step))

        if bounds != want {
            t.Fatalf("document %d at %v, want %v", i, bounds, want)
        }

        children[frame] = bounds
    }

    for frame, want := range children {
        if got := m.windowRect(frame); got != want {
            t.Fatalf("subsequent New moved frame %#x from %v to %v", frame, want, got)
        }
    }
}

// TestMDIEditorTracking uses the guest's subclassed frame procedure,
// including the suspended WinTrackRect loop and an Escape cancellation.
func TestMDIEditorTracking(t *testing.T) {
    const (
        newFile = 24331 // File > New from the application's RT_MENU.
        moveX   = 18    // Logical pels clear of the parent edges.
        moveY   = 23
        shrinkX = 36 // Non-square drag checks both corner axes.
        shrinkY = 28
    )

    m := loadTest(t, "mdiedit.zip", "mdiedit.exe", "")
    must := func(err error) {
        t.Helper()

        if err != nil {
            t.Fatal(err)
        }
    }

    must(m.Run())
    must(m.Command(newFile))

    field := m.Canvas().Fields[0]
    frame := m.parents[field.Handle]
    original := m.windowRect(frame)
    x := field.X + field.W / 2
    y := field.Y - systemValue(svCyTitleBar) / 2

    must(m.BeginDrag(x, y, noModifiers))
    must(m.DragTo(x + moveX, y + moveY, false))

    if m.windows.tracking == nil || len(m.Canvas().Outline) == 0 || m.windowRect(frame) != original {
        t.Fatal("the title drag did not leave a reversible tracking outline")
    }

    must(m.Key(noCharacter, vkEsc, noModifiers))

    if m.windows.tracking != nil || len(m.Canvas().Outline) != 0 || m.windowRect(frame) != original {
        t.Fatal("Escape left the child captured or moved")
    }

    must(m.BeginDrag(x, y, noModifiers))
    must(m.DragTo(x + moveX, y + moveY, true))

    moved := m.Canvas().Fields[0]

    if moved.X != field.X + moveX || moved.Y != field.Y + moveY || moved.Handle != field.Handle {
        t.Fatal("title drag failed to move the live client")
    }

    x = moved.X + moved.W + systemValue(svCxSizeBorder) / 2
    y = moved.Y + moved.H + systemValue(svCySizeBorder) / 2
    _, err := m.MovePointer(x, y)

    must(err)

    if !m.TracksClientPointer() || m.ResizeCursor() != "nwse-resize" {
        t.Fatal("bottom right frame corner lost its resize cursor")
    }

    must(m.BeginDrag(x, y, noModifiers))
    must(m.DragTo(x - shrinkX, y - shrinkY, true))

    resized := m.Canvas().Fields[0]

    if resized.X != moved.X || resized.Y != moved.Y || resized.W != moved.W - shrinkX ||
        resized.H != moved.H - shrinkY || m.windows.tracking != nil {
        t.Fatal("sizing the bottom right corner moved the opposite corner")
    }

    _, err = m.MovePointer(resized.X, resized.Y)

    must(err)

    if m.ResizeCursor() != "" {
        t.Fatal("resize cursor leaked into the multiline editor")
    }
}

// TestMDIEditor runs the original optional LX guest through the shared PM
// file dialog, text editor, child caption buttons and window arrangement.
func TestMDIEditor(t *testing.T) {
    const (
        newFile  = 24331 // File, Window and Close All IDs from the guest's RT_MENU.
        openFile = 24332
        saveFile = 24333
        saveAs   = 24334
        tile     = 24336
        cascade  = 24337
        closeAll = 24338
        file     = "C:\\MDITEST.TXT"
        text     = "First line\nSecond line"
        changed  = text + "\nThird line"
        single   = 1 // One visible multiline editor in a newly created child.
        tiled    = 2 // Two non-overlapping editable documents after Window > Tile.
    )

    m := loadTest(t, "mdiedit.zip", "mdiedit.exe", "")
    m.StandardDialogs = true

    must := func(err error) {
        t.Helper()

        if err != nil {
            t.Fatal(err)
        }
    }
    choose := func(id int) {
        t.Helper()
        must(m.Command(id))

        if !m.Modal() || m.modal.files == nil {
            t.Fatal("missing shared PM file selector")
        }

        must(m.SetField(m.modal.files.name.Handle, file, litNone))
        pressDialogButton(t, m, didOK)

        if m.Modal() {
            t.Fatal("the absolute virtual filename was rejected")
        }
    }

    must(m.Run())

    if view := m.Canvas(); view == nil || len(view.StatusText) == 0 {
        t.Fatal("empty document desktop lost its painted status bar")
    }

    root := m.frameHWND

    must(m.Command(newFile))

    view := m.Canvas()

    if view == nil || len(view.Fields) != single || !view.Fields[0].Multiline {
        t.Fatal("New did not create an editable stock client")
    }

    field := view.Fields[0]
    frame := m.parents[field.Handle]
    normal := m.sizes[frame]
    cell := systemValue(svCxMinMaxButton)
    top := field.Y - systemValue(svCyTitleBar) / 2

    must(m.SetField(field.Handle, text, litNone))
    choose(saveAs)
    must(m.SetField(field.Handle, changed, litNone))
    must(m.Command(saveFile))

    saved, err := m.Drive.CopyFile(file)

    must(err)

    if string(saved) != strings.ReplaceAll(changed, "\n", "\r\n") {
        t.Fatalf("guest saved %q", saved)
    }

    must(m.Click(field.X + field.W - cell / 2, top))

    if m.sizes[frame] != m.sizes[m.clientHWND] || m.frameHWND != root {
        t.Fatal("maximize disturbed the outer document window")
    }

    maximized := m.Canvas().Fields[0]

    must(m.Click(maximized.X + maximized.W - cell / 2, top))

    if m.sizes[frame] != normal {
        t.Fatal("restore lost the child size")
    }

    must(m.Click(field.X + cell / 2, top))

    if m.Context == nil || m.Context.Owner != frame {
        t.Fatal("the system menu belongs to the wrong frame")
    }

    must(m.Command(scClose))

    if m.liveWindow(frame) || m.Stopped() || !m.liveWindow(m.focus) || m.frameHWND != root {
        t.Fatal("closing a child closed the guest or left stale focus")
    }

    choose(openFile)

    if fields := m.Canvas().Fields; len(fields) != single || fields[0].Text != changed {
        t.Fatal("Open did not restore the original multiline text")
    }

    must(m.Command(newFile))
    must(m.Command(tile))

    fields := m.Canvas().Fields

    if len(fields) != tiled || fields[0].X + fields[0].W > fields[1].X ||
        fields[0].Text != changed || fields[1].Text != "" {
        t.Fatal("tiled children lost their independent contents or placement")
    }

    must(m.Command(cascade))
    must(m.Command(closeAll))

    if m.Stopped() || m.frameHWND != root || len(m.Canvas().Fields) != 0 || !m.liveWindow(m.focus) {
        t.Fatal("Close All left a stale document")
    }
}
