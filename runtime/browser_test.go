package pm

import (
    "fmt"
    "slices"
    "strings"
    "testing"

    "pmanywhere/program"
)

// browserLine locates a GPI run by guest-supplied text. Finding a virtual file
// through Drive.Names would not verify that the application displayed it.
func browserLine(t *testing.T, m *Machine, text string) TextRun {
    t.Helper()

    view := m.Browser()

    if view == nil {
        t.Fatal("missing File Browser controls")
    }

    for _, r := range view.Runs {
        if r.Text == text && r.X >= view.TreeWidth + view.Split {
            return r
        }
    }

    t.Fatalf("missing %q at %s in %v", text, view.Address, view.Runs)

    return TextRun{}
}

// browserTreeRow finds a visible guest tree label independent of drive order.
func browserTreeRow(t *testing.T, view *BrowserView, name string) TextRun {
    t.Helper()

    for _, row := range view.Runs {
        if row.X < view.TreeWidth && row.Y >= view.TreeTop && row.Text == name {
            return row
        }
    }

    t.Fatalf("missing tree row %q at %s", name, view.Address)

    return TextRun{}
}

// checkBrowserDrives checks the guest's drive buttons after the four
// navigation controls and its registration label, in DOS drive order.
func checkBrowserDrives(t *testing.T, m *Machine, letters string) {
    t.Helper()

    const (
        driveStart   = 5   // First drive control in the File Browser toolbar.
        driveCommand = 150 // Command for drive A:.
    )

    if len(m.Buttons) != driveStart + len(letters) || m.Buttons[driveStart - 1].Label != "Unregistered" {
        t.Fatal("missing drive controls", m.Buttons)
    }

    for i, letter := range letters {
        button := m.Buttons[driveStart + i]

        if button.Label != string(letter) + ":" || button.Command != driveCommand + int(letter - 'A') {
            t.Fatalf("wrong drive button for %c: %+v", letter, button)
        }
    }
}

// TestFileBrowserNavigation drives the original app through mouse, toolbar,
// keyboard, scroll and shutdown events. Each command must reach the next idle.
func TestFileBrowserNavigation(t *testing.T) {
    m := loadTest(t, "fbrowser.zip", "FBROWSER.EXE", "C:\\")
    ok := func(err error) {
        t.Helper()

        if err != nil {
            t.Fatal(err)
        }
    }

    put := func(name, text string) {
        t.Helper()

        _, err := m.Drive.Put(name, []byte(text))

        ok(err)
    }

    put("NOTES.TXT", "PM Anywhere\r\nOriginal guest text")
    put("HELLO.XML", "<?xml version=\"1.0\"?><hello>Text</hello>")
    ok(m.Run())

    if m.DeniedThreads != 0 ||
        m.nextTID < 3 ||
        m.workerID != 0 ||
        len(m.workers) != 0 ||
        m.word(tib + 64) != 1 {
        t.Fatal("worker state after startup", m.nextTID, m.workerID, m.DeniedThreads)
    }

    view := m.Browser()

    if view == nil ||
        strings.TrimSpace(view.Caption.Text) != "Address:" ||
        view.Field.X != view.Caption.X + view.Caption.W ||
        view.Field.W != 300 ||
        !m.Buttons[0].OwnerDraw {
        t.Fatal("guest address layout", view)
    }

    checkBrowserDrives(t, m, "ABC")

    for _, b := range m.Buttons[:4] {
        icon := m.Image.ButtonIcon(b.Resource)

        if icon == nil || icon.Bounds().Dx() != 20 {
            t.Fatal("missing toolbar image", b)
        }
    }

    ok(m.Resize(748, 396))

    row := browserLine(t, m, "NOTES.TXT")

    ok(m.Click(row.X + 3, row.Y + 6))
    browserLine(t, m, "Original guest text")

    if m.Browser().Address != "C:\\NOTES.TXT" {
        t.Fatal(m.Browser())
    }

    ok(m.Command(102))
    browserLine(t, m, "HELLO.XML")
    ok(m.Command(103))
    browserLine(t, m, "Original guest text")
    ok(m.Command(102))

    var lines strings.Builder

    for n := 0; n < 75; n++ {
        fmt.Fprintf(&lines, "Line %d\r\n", n)
    }

    put("LONG.TXT", lines.String())
    ok(m.Command(105))
    browserLine(t, m, "LONG.TXT")

    if err := m.EnterAddress("D:\\private.txt"); err == nil || m.Stopped() {
        t.Fatal("drive escape or lost session")
    }

    ok(m.EnterAddress("long.txt"))
    browserLine(t, m, "Line 0")
    ok(m.Scroll(true, true))

    if m.Browser().Runs[0].Text == "Line 0" {
        t.Fatal("page down did not scroll")
    }

    ok(m.EnterAddress("C:\\HELLO.XML"))
    browserLine(t, m, "hello")
    ok(m.Command(104))

    if m.Browser().Address != "about:help" {
        t.Fatal(m.Browser())
    }

    ok(m.EnterAddress("C:\\"))

    row = browserLine(t, m, "FBROWSER.EXE")

    ok(m.Click(row.X + 1, row.Y + 8))

    if len(m.TakeDialogs()) == 0 || m.Stopped() {
        t.Fatal("nested launch must leave this session usable")
    }

    ok(m.Quit())

    if m.ExitCode != 0 {
        t.Fatal("File Browser did not exit", m.ExitCode)
    }
}

// TestFileBrowserColumnScroll checks that page requests reach the original
// horizontal scrollbar when a directory spans several columns.
func TestFileBrowserColumnScroll(t *testing.T) {
    const (
        files  = 82 // Enough entries to overflow a short directory pane.
        width  = 512
        height = 234
    )

    m := loadTest(t, "fbrowser.zip", "FBROWSER.EXE", "C:\\")

    for i := range files {
        name := fmt.Sprintf("FOLDER%02d.TXT", i)

        if _, err := m.Drive.Put(name, []byte("hello")); err != nil {
            t.Fatal(err)
        }
    }

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    if err := m.Resize(width, height); err != nil {
        t.Fatal(err)
    }

    _, body := m.browserWindows()
    h := m.children[pair{body, fileHScrollID}]
    bar := m.scrollbars[h]

    if bar.last <= bar.first || m.children[pair{body, fileVScrollID}] != 0 {
        t.Fatalf("expected a directory with only a horizontal range, got %+v", bar)
    }

    first := firstColumnLabel(t, m, body)

    if err := m.Scroll(true, true); err != nil {
        t.Fatal(err)
    }

    if m.scrollbars[h].position <= bar.position || firstColumnLabel(t, m, body) == first {
        t.Fatal("page forward did not change the leading column", first)
    }

    if err := m.Scroll(false, true); err != nil {
        t.Fatal(err)
    }

    if m.scrollbars[h].position != bar.position || firstColumnLabel(t, m, body) != first {
        t.Fatal("page back did not restore the leading column", first)
    }
}

// firstColumnLabel returns the first filename drawn in the directory pane.
// The tree can repeat a filename at a different location.
func firstColumnLabel(t *testing.T, m *Machine, body int) string {
    t.Helper()

    for _, run := range m.Browser().Runs {
        if run.Window == body {
            return run.Text
        }
    }

    t.Fatal("empty directory pane")

    return ""
}

// TestFileBrowserInfo checks menu teardown before the owner replaces the
// directory with a file information page. A late WM_MENUEND reached the
// old selection after the guest had released it.
func TestFileBrowserInfo(t *testing.T) {
    const (
        root        = "C:\\"
        archive     = "fbrowser.zip"
        programName = "FBROWSER.EXE"
        hook        = "FBCHOOK.DLL"
        startup     = "AUTOEXEC.BAT"
        info        = 111 // File Browser's Info... command.
        back        = 102 // Back to the directory viewer.
    )

    m := loadTest(t, archive, programName, root)
    data, err := program.ReadFile("../apps/" + archive)

    if err != nil {
        t.Fatal(err)
    }

    modules, dates, err := program.ArchiveModules(data, programName)

    if err != nil {
        t.Fatal(err)
    }

    if _, err := m.Drive.Put(hook, modules[hook]); err != nil {
        t.Fatal(err)
    }

    dates.Apply(m.Drive)

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    steps := []struct {
        file   string
        cancel bool
    }{
        {file: hook, cancel: true},
        {file: programName},
        {file: hook},
        {file: startup},
        {file: hook},
    }

    for _, step := range steps {
        file := step.file
        row := browserLine(t, m, file)
        x := row.X + row.Width() / 2
        y := row.Y + row.Font.Metrics().Height() / 2

        if err := m.ContextAt(x, y); err != nil {
            t.Fatal(err)
        }

        if m.Context == nil {
            t.Fatal("missing file context menu")
        }

        if step.cancel {
            if err := m.DismissContext(); err != nil {
                t.Fatal(err)
            }
        } else {
            if err := m.Command(info); err != nil {
                t.Fatal(err)
            }

            if m.Browser().Address != "about:file(" + root + file + ")" {
                t.Fatalf("Info opened %q", m.Browser().Address)
            }

            browserLine(t, m, root + file)

            switch file {
                case hook:
                    //the archive's own local modification time and rounded HPFS allocation
                    browserLine(t, m, "2-10-2001 5:47:48 pm")
                    browserLine(t, m, "36.500 KB")

                case startup:
                    browserLine(t, m, "40 bytes")
                    browserLine(t, m, "512 bytes")

                    for _, run := range m.Browser().Runs {
                        if strings.Contains(run.Text, "-1980 ") {
                            t.Fatal("generated startup script still has a placeholder date")
                        }
                    }
            }

            if err := m.Command(back); err != nil {
                t.Fatal(err)
            }
        }

        if m.Context != nil || m.Browser().Address != root || m.Stopped() {
            t.Fatalf("%s did not return to the directory", file)
        }
    }
}

// TestFileBrowserFrames exercises the guest's conditional menu and both
// closing orders. Each frame has a private window tree in the same process.
func TestFileBrowserFrames(t *testing.T) {
    for _, closeFirst := range []bool{false, true} {
        m := loadTest(t, "fbrowser.zip", "FBROWSER.EXE", "C:\\")
        _, err := m.Drive.Put("NOTES.TXT", []byte("test"))

        if err != nil {
            t.Fatal(err)
        }

        if err := m.Run(); err != nil {
            t.Fatal(err)
        }

        first := m.FrameHandle()
        row := browserLine(t, m, "NOTES.TXT")

        if err := m.ContextAt(row.X + 3, row.Y + 4); err != nil {
            t.Fatal(err)
        }

        if m.Context == nil || len(m.Context.Items) == 0 {
            t.Fatal("missing file context menu")
        }

        open := m.Context.Items[0]
        _, text := findMenuItem(&open.Children, 303, false)
        _, duplicate := findMenuItem(&m.Context.Items, 303, false)

        if open.DefaultID != 110 || text < 0 || duplicate >= 0 {
            t.Fatal("incorrect conditional Open menu", open)
        }

        if err := m.Command(100); err != nil {
            t.Fatal(err)
        }

        second := m.FrameHandle()

        if first == second || len(m.Frames()) != 2 || m.Context != nil {
            t.Fatal("new frame", m.Frames())
        }

        if err := m.EnterAddress("C:\\NOTES.TXT"); err != nil {
            t.Fatal(err)
        }

        if !m.ActivateFrame(first) || m.Browser().Address != "C:\\" {
            t.Fatal("first frame was overwritten")
        }

        remaining, want := second, "C:\\NOTES.TXT"

        if !closeFirst {
            if !m.ActivateFrame(second) {
                t.Fatal("lost second frame")
            }

            remaining, want = first, "C:\\"
        }

        closed := m.FrameHandle()

        if err := m.Quit(); err != nil {
            t.Fatal(err)
        }

        if m.FrameHandle() != remaining || m.ActivateFrame(closed) ||
            m.ExitCode >= 0 || m.Browser().Address != want {
            t.Fatal("wrong surviving window", m.Frames(), m.ExitCode)
        }

        if err := m.Quit(); err != nil || m.ExitCode != 0 {
            t.Fatal("final close", err, m.ExitCode)
        }
    }
}

// TestFileBrowserSharedHome applies a setting in a second frame and uses
// the new destination from the original frame without reopening the program.
func TestFileBrowserSharedHome(t *testing.T) {
    const (
        newWindow = 100 // File Browser 1.01 New Window command.
        home      = 104 // Home toolbar button.
        apply     = 140 // Accept edits on the settings page.
        root      = "C:\\"
        notes     = "NOTES.TXT"
    )

    m := loadTest(t, "fbrowser.zip", "FBROWSER.EXE", root)
    _, err := m.Drive.Put(notes, []byte("test"))

    if err != nil {
        t.Fatal(err)
    }

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    first := m.FrameHandle()
    row := browserLine(t, m, notes)

    if err := m.ContextAt(row.X + row.Width() / 2, row.Y + row.Font.Metrics().Height() / 2); err != nil {
        t.Fatal(err)
    }

    if err := m.Command(newWindow); err != nil {
        t.Fatal(err)
    }

    if m.FrameHandle() == first {
        t.Fatal("New Window did not activate a second frame")
    }

    if err := m.EnterAddress("about:settings(general)"); err != nil {
        t.Fatal(err)
    }

    for _, field := range m.Browser().Fields {
        if field.Text == "about:help" {
            if err := m.SetField(field.Handle, root + notes, litNone); err != nil {
                t.Fatal(err)
            }

            break
        }
    }

    if err := m.Command(apply); err != nil {
        t.Fatal(err)
    }

    if !m.ActivateFrame(first) || m.Browser().Address != root {
        t.Fatal("setting Home changed the first address")
    }

    if err := m.Command(home); err != nil {
        t.Fatal(err)
    }

    if got := m.Browser().Address; got != root + notes {
        t.Fatal("first window did not pick up the new Home setting", got)
    }
}

// TestFileBrowserHover verifies that text is replaced on a sibling window
// and that the original plus-sign animation receives recurring WM_TIMERs.
func TestFileBrowserHover(t *testing.T) {
    m := loadTest(t, "fbrowser.zip", "FBROWSER.EXE", "C:\\")

    for _, name := range []string{"NOTES.TXT", "HELLO.XML", "SDK\\DEMO.PAS"} {
        if _, err := m.Drive.Put(name, []byte(name)); err != nil {
            t.Fatal(err)
        }
    }

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    if err := m.Resize(740, 408); err != nil {
        t.Fatal(err)
    }

    baseline := len(m.Browser().StatusText)

    for _, name := range []string{"HELLO.XML", "NOTES.TXT", "HELLO.XML"} {
        row := browserLine(t, m, name)
        changed, err := m.MovePointer(row.X + 4, row.Y + 6)

        if err != nil {
            t.Fatal(err)
        }

        v := m.Browser()

        if !changed ||
            len(v.StatusText) != baseline + 2 ||
            !strings.Contains(strings.Join(v.Status, " "), name) {
            t.Fatal("stale status text", v.Status)
        }
    }

    if _, err := m.MovePointer(-1, -1); err != nil {
        t.Fatal(err)
    }

    if len(m.Browser().StatusText) != baseline {
        t.Fatal("status text survived pointer leave")
    }

    const (
        expanderX = 18 // Center of the root's plus sign in client pixels.
        rowOffset = 7  // Vertical center relative to the text.
    )

    drive := browserTreeRow(t, m.Browser(), "C:\\")

    if _, err := m.MovePointer(expanderX, drive.Y + rowOffset); err != nil {
        t.Fatal(err)
    }

    v := m.Browser()

    if v.HoverWindow == 0 || v.HoverDelay != 100 || v.HoverSerial == 0 {
        t.Fatal("missing animation timer")
    }

    before := slices.Clone(m.marks[v.HoverWindow])

    for range 4 {
        tick := m.Browser()

        if err := m.PointerTimeout(tick.HoverWindow, tick.HoverSerial); err != nil {
            t.Fatal(err)
        }
    }

    if slices.Equal(before, m.marks[v.HoverWindow]) {
        t.Fatal("stationary tree expander")
    }

    calls := m.Calls

    if err := m.PointerTimeout(v.HoverWindow, v.HoverSerial); err != nil || calls != m.Calls {
        t.Fatal("expired timer reached the guest", err)
    }
}

// TestFileBrowserSettings reads real list entries and routes a swatch click
// to the PM value set created by the compiled application.
func TestFileBrowserSettings(t *testing.T) {
    m := loadTest(t, "fbrowser.zip", "FBROWSER.EXE", "C:\\")

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    if err := m.EnterAddress("about:settings(replacelist)"); err != nil {
        t.Fatal(err)
    }

    fields := m.Browser().Fields

    if len(fields) < 3 || !fields[0].List || fields[0].Selected != 0 ||
        fields[1].Text != "localhost" || fields[2].Text != "http://127.0.0.1" {
        t.Fatal("replace list initialization", fields)
    }

    if err := m.EnterAddress("about:settings(color)"); err != nil {
        t.Fatal(err)
    }

    fields = m.Browser().Fields

    if len(fields) == 0 || !fields[0].List || len(fields[0].Choices) != 10 {
        t.Fatal("color categories", fields)
    }

    if err := m.SetField(fields[0].Handle, "", 1); err != nil {
        t.Fatal(err)
    }

    for _, item := range m.formItems() {
        if item.Class != 0x27 {
            continue
        }

        c := m.controls[item.Handle]

        if len(c.cells) != 16 || c.cells[0] != -2 || c.cells[1] != -1 {
            t.Fatal("palette", c.cells)
        }

        x := item.X + item.W * 7 / 8
        y := m.sizes[m.clientHWND][1] - item.Y - item.H + item.H / 8

        if err := m.Click(x, y); err != nil {
            t.Fatal(err)
        }

        if c.selection != 4 << 16 | 1 {
            t.Fatalf("selected cell %#x", c.selection)
        }

        return
    }

    t.Fatal("missing color picker")
}

// TestFileBrowserCapture checks both resize handles and a selection that
// shrinks, returns to its origin and grows to enclose a complete row.
func TestFileBrowserCapture(t *testing.T) {
    m := loadTest(t, "fbrowser.zip", "FBROWSER.EXE", "C:\\")

    if _, err := m.Drive.Put("NOTES.TXT", []byte("some text")); err != nil {
        t.Fatal(err)
    }

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    if err := m.Resize(740, 408); err != nil {
        t.Fatal(err)
    }

    before := m.Browser()
    bar := before.Field

    for _, point := range []pair{{before.TreeWidth - 1, 55}, {bar.X + bar.W + 4, -11}} {
        x, y := point[0], point[1]

        if _, err := m.MovePointer(x, y); err != nil {
            t.Fatal(err)
        }

        if m.ResizeCursor() != "ew-resize" {
            t.Fatalf("missing resize cursor at %v", point)
        }

        if err := m.BeginDrag(x, y, 0); err != nil {
            t.Fatal(err)
        }

        if err := m.DragTo(x + 20, y, true); err != nil {
            t.Fatal(err)
        }
    }

    after := m.Browser()

    if after.TreeWidth <= before.TreeWidth || after.Entry.W <= before.Entry.W || m.capture != 0 {
        t.Fatal("unchanged geometry or stuck capture")
    }

    row := browserLine(t, m, "NOTES.TXT")

    if err := m.BeginDrag(row.X + 164, row.Y + 30, 0); err != nil {
        t.Fatal(err)
    }

    if err := m.DragTo(row.X - 29, row.Y - 10, false); err != nil {
        t.Fatal(err)
    }

    if len(m.dragBorder) != 4 {
        t.Fatal("missing selection outline")
    }

    width := m.dragBorder[0].W

    if err := m.DragTo(row.X + 44, row.Y - 10, false); err != nil {
        t.Fatal(err)
    }

    outline := m.Browser().Outline

    if len(outline) != 4 || outline[0].W >= width || outline[0].RGB != 0xffffff {
        t.Fatal("missing inversion on the smaller rectangle", outline)
    }

    if err := m.DragTo(row.X + 44, row.Y - 10, false); err != nil {
        t.Fatal(err)
    }

    if !slices.Equal(m.Browser().Outline, outline) {
        t.Fatal("a duplicate move erased the selection")
    }

    if err := m.DragTo(row.X + 164, row.Y + 30, false); err != nil {
        t.Fatal(err)
    }

    if len(m.Browser().Outline) != 0 {
        t.Fatal("returning to the anchor left a stale border")
    }

    if err := m.DragTo(row.X - 29, row.Y - 10, true); err != nil {
        t.Fatal(err)
    }

    selected := m.Browser()

    if m.capture != 0 || len(m.dragBorder) != 0 ||
        !slices.Contains(selected.Status, "1 file/9 bytes selected") {
        t.Fatal("unexpected selection", selected.Status)
    }

    _, body := m.browserWindows()

    var fileIcon, infoIcon int

    for _, icon := range selected.Icons {
        if icon.Window == body && icon.Inverted {
            fileIcon = icon.Resource
        }

        if icon.Window == m.clientHWND && icon.Y > 40 {
            if infoIcon != 0 {
                t.Fatal("duplicate selected file icon")
            }

            infoIcon = icon.Resource
        }
    }

    if infoIcon == 0 || infoIcon != fileIcon {
        t.Fatal("wrong selected file icon", infoIcon, fileIcon)
    }

    if err := m.ClickWithModifiers(row.X + 3, row.Y + 6, 8); err != nil {
        t.Fatal(err)
    }

    for _, icon := range m.Browser().Icons {
        if icon.Inverted || icon.Window == m.clientHWND && icon.Y > 40 {
            t.Fatal("icon survived deselection")
        }
    }
}

// TestFileStatusMenus checks the directory view's three guest status menus.
func TestFileStatusMenus(t *testing.T) {
    m := loadTest(t, "fbrowser.zip", "FBROWSER.EXE", "C:\\")

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    if err := m.Resize(740, 408); err != nil {
        t.Fatal(err)
    }

    fields := m.Browser().StatusText

    if len(fields) < 3 {
        t.Fatal("missing status fields", fields)
    }

    for index, id := range []int{162, 164, 160} {
        if err := m.ContextAt(fields[index].X + 1, 417); err != nil {
            t.Fatal(err)
        }

        if m.Context == nil || len(m.Context.Items) == 0 || m.Context.Items[0].ID != id {
            t.Fatalf("field %d did not open menu with command %d", index, id)
        }

        m.DismissContext()
    }
}
