package pm

import (
    "strings"
    "testing"

    "pmanywhere/program"
)

// TestFileBrowserMount uses the guest's directory links to descend a mounted tree.
func TestFileBrowserMount(t *testing.T) {
    m := loadTest(t, "fbrowser.zip", "FBROWSER.EXE", "C:\\")
    check := func(err error) {
        t.Helper()

        if err != nil {
            t.Fatal(err)
        }
    }

    check(m.Run())

    _, _, originalTree := m.treeWindows()
    address := m.Browser().Address

    check(m.Mount("d:", map[string][]byte{
        "A long directory name for the tree/Note.txt": []byte("test"),

        //the guest must reach Note.txt after a name outside its process code page
        "Manuals/A東京.txt":  []byte("Unicode only"),
        "Manuals/Note.txt": []byte("Nested document\r\n"),
        "Root.txt":         []byte("Hello"),
        "Empty/":           nil,
    }))

    _, _, mountedTree := m.treeWindows()

    if m.Drive.Letters() != "CD" || m.Browser().Address != address || mountedTree != originalTree {
        t.Fatal("mounting changed the guest window", m.Drive.Letters(), m.Browser().Address, mountedTree)
    }

    //explicitly close and reopen the tree through the application's context menu
    const showTree = 189 // File Browser 1.01, View > Show tree.

    for _, show := range []bool{false, true} {
        view := m.Browser()

        check(m.ContextAt((view.Width + view.TreeWidth) / 2, view.Height / 2))

        if m.Context == nil {
            t.Fatal("missing directory context menu")
        }

        check(m.Command(showTree))

        if (m.Browser().TreeWidth > 0) != show {
            t.Fatalf("expected tree visible=%t", show)
        }
    }

    view := m.Browser()

    if view.TreeWidth != 128 || view.TreeTop <= 0 {
        t.Fatal("missing frame layout", view)
    }

    drive := browserTreeRow(t, view, "D:\\")

    check(m.Click(drive.X + 4, drive.Y + 6))

    if m.Browser().Address != "D:\\" {
        t.Fatal(m.Browser().Address)
    }

    check(m.Click(18, drive.Y + 6))

    long := browserTreeRow(t, m.Browser(), "A LONG DIRECTORY NAME FOR THE TREE")

    if long.Width() >= long.Font.Metrics().Width(long.Text) ||
        long.Left() + long.Width() > view.TreeWidth ||
        m.Browser().Tip != nil {
        t.Fatal("tree text escaped the control before hover")
    }

    changed, err := m.MovePointer(long.X + 4, long.Y + 6)

    check(err)

    tip := m.Browser().Tip

    if !changed || tip == nil || tip.Text != long.Text || tip.W <= long.Width() {
        t.Fatal("missing guest tree tip", tip)
    }

    const (
        outside = -1  // Depart through the left edge of the desktop.
        period  = 100 // The original tip checks the pointer every 100 ms.
    )

    _, err = m.LeavePointer(outside, long.Y)

    check(err)

    if tip.Delay != period || m.Browser().Tip == nil {
        t.Fatal("pointer leave delivered an early timer")
    }

    check(advanceTimer(t, m, tip.Handle))

    if m.Browser().Tip != nil || m.WakeDelay() != noWake {
        t.Fatal("the guest did not retire its tip and timer")
    }

    sub := browserTreeRow(t, m.Browser(), "MANUALS")

    check(m.Click(sub.X + 2, sub.Y + 6))
    browserLine(t, m, "NOTE.TXT")

    up := browserLine(t, m, "..")

    check(m.Click(up.X + 3, up.Y + 6))

    if m.Browser().Address != "D:\\" {
        t.Fatal("parent link", m.Browser().Address)
    }

    icons := m.Browser().Icons

    if len(icons) < 5 ||
        icons[1].Resource != 121 ||
        icons[4].Resource != 120 ||
        m.Image.PointerIcon(icons[1]) == nil {
        t.Fatalf("missing folder and file artwork: %+v", icons)
    }

    row := browserLine(t, m, "MANUALS")

    check(m.Click(row.X + 3, row.Y + 6))

    row = browserLine(t, m, "NOTE.TXT")

    check(m.Click(row.X + 3, row.Y + 6))
    browserLine(t, m, "Nested document")
    check(m.ToolbarButton(browserButton(t, m, browserBackID)))
    browserLine(t, m, "NOTE.TXT")
    check(m.EnterAddress("C:\\"))
    browserLine(t, m, "FBROWSER.EXE")

    checkBrowserDrives(t, m, "ABCD")

    check(m.ToolbarButton(m.Buttons[len(m.Buttons) - 1].Handle))
    browserLine(t, m, "MANUALS")
    check(m.Quit())
}

// TestMountIsolation covers path validation, drive numbering and all write paths.
func TestMountIsolation(t *testing.T) {
    d := NewDrive()

    for _, bad := range []map[string][]byte{
        {"../file": nil},
        {"a/../b": nil},
        {"C:/a": nil},
        {"/root": nil},
        {"a\\b": nil},
        {"x": nil, "X": nil},
        {"File": nil, "file/child": nil},
        {"Read/One": nil, "read/Two": nil},
        {"a/*": nil},
    } {
        if d.Mount("D", bad) == nil || d.Letters() != "C" || len(d.Names()) != 0 {
            t.Fatal("non-atomic mount", bad)
        }
    }

    data := []byte("safe")

    if err := d.Mount("z", map[string][]byte{"Sub/Read.txt": data}); err != nil {
        t.Fatal(err)
    }

    data[0] = '!'

    if d.Letters() != "CZ" ||
        d.disk(26) != 'Z' ||
        d.disk(4) != 0 ||
        string(d.files["Z:\\SUB\\READ.TXT"]) != "safe" {
        t.Fatal("invalid snapshot")
    }

    if d.Mount("C", nil) == nil || d.Mount("Z", nil) == nil {
        t.Fatal("replaced existing drive")
    }

    if _, err := d.Put("Z:/sub/read.txt", nil); err == nil {
        t.Fatal("replaced read-only file")
    }

    if rc, _, _ := d.open("Z:/sub/READ.txt", 1, 0); rc != 0 {
        t.Fatal("read rejected", rc)
    }

    for _, mode := range []int{1, 2} {
        for _, name := range []string{"Z:/sub/read.txt", "Z:/create.txt"} {
            if rc, _, _ := d.open(name, 19, mode); rc != 5 {
                t.Fatal("write allowed", name)
            }
        }
    }
}

// TestApplicationDirectory checks private writes, the initial working
// directory and isolation from both the host archive and guest startup files.
func TestApplicationDirectory(t *testing.T) {
    original := []byte("original")
    entries := map[string][]byte{
        "VIEW.EXE":     []byte("executable"),
        "DEFAULT.CFG":  original,
        "DATA/ONE.WAD": []byte("contents"),
        "SAVE/":        nil,
        "CONFIG.SYS":   []byte("private"),
    }
    drive := NewDrive()

    if err := drive.installSystemFiles(); err != nil {
        t.Fatal(err)
    }

    if err := drive.installApplication("view.exe", entries); err != nil {
        t.Fatal(err)
    }

    if drive.resolve("view.exe") != "C:\\VIEW\\VIEW.EXE" ||
        !drive.dirs["C:\\VIEW\\SAVE"] ||
        string(drive.files[drive.resolve("data/one.wad")]) != "contents" ||
        string(drive.files[drive.resolve("config.sys")]) != "private" ||
        string(drive.files["C:\\CONFIG.SYS"]) != systemFiles["C:\\CONFIG.SYS"] {
        t.Fatal("an archive escaped its application directory or lost a nested entry")
    }

    settings := drive.resolve("default.cfg")
    drive.files[settings][0] = 'O'

    if drive.metadata[settings].attributes & fileReadOnly != 0 || string(original) != "original" {
        t.Fatal("private changes affected the source or the drive is read-only")
    }

    for _, bad := range []map[string][]byte{
        {"../outside": nil},
        {"COPY": nil, "copy/child": nil},
        {"ok": nil, "C:other": nil},
    } {
        empty := NewDrive()

        if empty.installApplication("app.exe", bad) == nil ||
            empty.resolve("app.exe") != "C:\\APP.EXE" || len(empty.files) != 0 {
            t.Fatal("partial folder installation", bad)
        }
    }
}

// TestApplicationName accepts a dotted stem but cannot use a reserved
// name, an unsupported code point or a path outside the private folder.
func TestApplicationName(t *testing.T) {
    drive := NewDrive()

    for _, name := range []string{
        ".exe", "..exe", "...exe", "sub/game.exe", "app:game.exe", "*.exe",
        "app\n.exe", "☃.exe", strings.Repeat("X", maxRelativePathUnits) + ".exe",
    } {
        if drive.installApplication(name, nil) == nil || drive.resolve("test") != "C:\\TEST" {
            t.Fatalf("unsafe name %q changed the guest directory", name)
        }
    }

    if err := drive.installApplication("app.test.exe", nil); err != nil {
        t.Fatal(err)
    }

    if got := drive.resolve("file"); got != "C:\\APP.TEST\\FILE" {
        t.Fatal(got)
    }
}

// TestRejectedApplicationDirectory checks a valid LX image with a bad
// sibling path. Returning a launch error must release only the new machine.
func TestRejectedApplicationDirectory(t *testing.T) {
    name, data, err := program.Read("../apps/bitmap.zip", "BITMAP.EXE")

    if err != nil {
        t.Fatal(err)
    }

    entries := map[string][]byte{"../escape.wad": nil}

    m, err := NewWithDirectory(name, data, "", nil, entries)

    if err == nil || m != nil || !strings.Contains(err.Error(), "invalid OS/2 name") {
        t.Fatalf("invalid working directory returned a machine or an unrelated error: %v", err)
    }
}
