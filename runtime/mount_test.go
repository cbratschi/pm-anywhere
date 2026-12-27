package pm

import "testing"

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
    check(m.Mount("d:", map[string][]byte{
        "A long directory name for the tree/Note.txt": []byte("test"),

        "Manuals/Note.txt": []byte("Nested document\r\n"),
        "Root.txt":         []byte("Hello"),
        "Empty/":           nil,
    }))

    view := m.Browser()

    if view.TreeWidth != 128 || view.TreeTop <= 0 {
        t.Fatal("missing frame layout", view)
    }

    treeRow := func(name string) TextRun {
        t.Helper()

        for _, r := range m.Browser().Runs {
            if r.X < m.Browser().TreeWidth && r.Y >= m.Browser().TreeTop && r.Text == name {
                return r
            }
        }

        t.Fatalf("tree row missing %q in %v", name, m.Browser().Runs)

        return TextRun{}
    }

    drive := treeRow("D:\\")

    check(m.Click(drive.X + 4, drive.Y + 6))

    if m.Browser().Address != "D:\\" {
        t.Fatal(m.Browser().Address)
    }

    check(m.Click(18, drive.Y + 6))

    long := treeRow("A LONG DIRECTORY NAME FOR THE TREE")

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

    changed, err = m.MovePointer(-1, -1)

    check(err)

    if !changed || m.Browser().Tip != nil {
        t.Fatal("tree tip remained after leave")
    }

    sub := treeRow("MANUALS")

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
    check(m.Command(102))
    browserLine(t, m, "NOTE.TXT")
    check(m.EnterAddress("C:\\"))
    browserLine(t, m, "FBROWSER.EXE")

    if len(m.Buttons) != 7 || m.Buttons[6].Label != "D:" || m.Buttons[6].Command != 153 {
        t.Fatal("missing drive controls", m.Buttons)
    }

    check(m.Command(153))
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
