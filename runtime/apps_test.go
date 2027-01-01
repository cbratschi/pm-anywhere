package pm

import (
    "bytes"
    "strings"
    "testing"
)

// TestEditor drives the original menu, text procedure, keyboard accelerator
// and file writer. No host text widget participates in the edit.
func TestEditor(t *testing.T) {
    for _, archive := range []string{"edp100.zip", "edp101b2.zip"} {
        t.Run(archive + "/insert", func(t *testing.T) {
            checkEditorMode(t, archive, false)
        })

        t.Run(archive + "/overwrite", func(t *testing.T) {
            checkEditorMode(t, archive, true)
        })
    }
}

// checkEditorMode verifies that the original editor distinguishes inserting
// from replacing one CP850 character and preserves the unedited backup.
func checkEditorMode(t *testing.T, archive string, overwrite bool) {
    t.Helper()

    const (
        file             = "C:\\NOTES.TXT"
        menuCount        = 6     // Top-level menus in both editor versions.
        openFile         = 24330 // Editor File > Open command.
        saveKey          = 33    // VK_F2, the editor's save accelerator.
        lines            = 2     // The text fixture has two lines.
        cursorFrame      = 0x02  // CURSOR_FRAME
        cursorFlash      = 0x04  // CURSOR_FLASH
        insertWidth      = 1     // The editor selects a one-pel insert caret.
        noBitmapResource = 0     // A toolbar button with no bitmap ID.
    )

    m := loadTest(t, archive, "", "")
    original := []byte("Hallo Welt!\r\nSecond Line\r\n")

    if _, err := m.Drive.Put(file, original); err != nil {
        t.Fatal(err)
    }

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    if m.Canvas() == nil || len(m.Menu) != menuCount {
        t.Fatalf("missing editor controls for %q", m.Title())
    }

    for _, button := range m.Buttons {
        if button.Resource != noBitmapResource && m.Image.ButtonIcon(button.Resource) == nil {
            t.Errorf("missing toolbar bitmap %d", button.Resource)
        }
    }

    m.Choose = func() string { return file }

    if err := m.Command(openFile); err != nil {
        t.Fatal(err)
    }

    v := m.Canvas()

    if v.Caret == nil || len(v.Runs) != lines || v.Runs[1].Text != "Second Line" {
        t.Fatal("open failed", m.Title(), v.Runs)
    }

    if v.CaretStyle & (cursorFrame | cursorFlash) != cursorFlash {
        t.Fatalf("expected a solid blinking caret, got flags %#x", v.CaretStyle)
    }

    if v.Caret.W != v.Runs[1].Font.Metrics().Width("e") {
        t.Fatal("missing initial overwrite caret")
    }

    want := "Säcond Line"

    if !overwrite {
        if err := m.Key(noCharacter, vkInsert, noModifiers); err != nil {
            t.Fatal(err)
        }

        v = m.Canvas()
        want = "Säecond Line"

        if v.Caret == nil || v.Caret.W != insertWidth ||
            m.winQuerySysValue(params{hwndDesktop, svInsertMode}) != pmTrue {
            t.Fatal("Insert did not switch to a narrow insert caret")
        }
    }

    //an insert caret is one pel wide. Hit the text after "Se"
    //using the guest's actual monospaced advance in either mode
    line := v.Runs[1]
    metrics := line.Font.Metrics()

    if err := m.Click(line.X + metrics.Width("Se"), line.Y + metrics.Height() / 2); err != nil {
        t.Fatal(err)
    }

    if err := m.Key(noCharacter, vkLeft, noModifiers); err != nil {
        t.Fatal(err)
    } // VK_LEFT

    if err := m.Key('ä', noVirtualKey, noModifiers); err != nil {
        t.Fatal(err)
    }

    v = m.Canvas()

    if len(v.Runs) != lines || v.Runs[1].Text != want || len(v.StatusText) == 0 {
        t.Fatal("edit", v.Runs, v.StatusText)
    }

    if err := m.Key(noCharacter, saveKey, noModifiers); err != nil {
        t.Fatal(err)
    } // F2

    data, err := m.Drive.CopyFile(file)

    if err != nil || decode(data) != "Hallo Welt!\r\n" + want + "\r\n" {
        t.Fatalf("saved %q: %v", data, err)
    }

    backup, err := m.Drive.CopyFile("C:\\NOTES.BAK")

    if err != nil || !bytes.Equal(backup, original) {
        t.Fatalf("backup %q: %v", backup, err)
    }

    if err = m.Quit(); err != nil || m.ExitCode != rcOK {
        t.Fatal(m.ExitCode, err)
    }
}

// TestSoundBlasterProbe verifies the program's own DSP detection display,
// including reset, polling, identification and port selection.
func TestSoundBlasterProbe(t *testing.T) {
    m := loadTest(t, "mixom200.zip", "MIXOMAT.EXE", "/CHECK")

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    v := m.Canvas()

    if v == nil || !v.Dialog {
        t.Fatal("no detection dialog")
    }

    seen := map[string]bool{}

    for _, r := range v.Runs {
        if r.Text == "220" && !r.clip.Empty() {
            t.Fatalf("the adjacent port caption clipped the detected address to %v", r.clip)
        }

        seen[r.Text] = true
    }

    for _, label := range []string{"220", "4.5", "Ok!"} {
        if !seen[label] {
            t.Errorf("missing %q in %v", label, seen)
        }
    }

    if err := m.Quit(); err != nil || m.ExitCode != 0 {
        t.Fatal(m.ExitCode, err)
    }
}

// TestMixer exercises real 16-bit IN/OUT and the guest's L/R lock. A
// control click is routed through the dialog template and its subclass.
func TestMixer(t *testing.T) {
    m := loadTest(t, "mixom200.zip", "MIXOMAT.EXE", "")

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    v := m.Canvas()

    if !m.Modal() || v == nil || len(v.Fields) == 0 ||
        v.Fields[0].Text != "220H" || len(m.TakeDialogs()) != 0 {
        t.Fatal("missing first-run port selection", m.Title())
    }

    if err := m.Command(1); err != nil {
        t.Fatal(err)
    }

    v = m.Canvas()

    if m.Modal() || len(m.TakeDialogs()) != 0 || v == nil ||
        !v.Dialog ||
        len(v.Runs) < 40 ||
        len(v.Marks) < 100 ||
        !strings.Contains(m.Title(), "Mixomat") {
        t.Fatal("main mixer missing")
    }

    icon := m.Image.Icon(m.IconID())

    if m.IconID() != 1000 || icon == nil || icon.Bounds().Dx() != 40 {
        t.Fatal("missing Mixomat's 256-color frame icon")
    }

    click := func(id, offset int) {
        t.Helper()

        for _, c := range m.dialogItems {
            if c.ID == id {
                if err := m.Click(c.X + offset, v.Height - 1 - c.Y - c.H / 2); err != nil {
                    t.Fatal(err)
                }

                return
            }
        }

        t.Fatalf("missing control %d", id)
    }

    for _, item := range m.dialogItems {
        if item.Class != 32 {
            continue
        }

        height := m.spinHeight(item)

        if height >= item.H || height > 18 {
            t.Fatal("spin field exceeds its text row", height)
        }

        if err := m.Click(item.X + 4, v.Height - item.Y - height - 1); err != nil {
            t.Fatal(err)
        }

        if m.spins[item.Handle].index != 0 {
            t.Fatal("blank space above the spin field accepted a click")
        }
    }

    left, right := &m.sound.mixer[0x30], &m.sound.mixer[0x31]
    initial := *left

    click(100, 100)

    if *left == initial || *right != *left {
        t.Fatalf("linked %x %x", *left, *right)
    }

    click(205, 55)

    if m.sound.mixer[0x41] == 0 || m.sound.mixer[0x41] != m.sound.mixer[0x42] {
        t.Fatalf("gain %x", m.sound.mixer[0x41:0x43])
    }

    locked := *right

    click(401, 8)
    click(100, 162)

    if *right != locked || *left == locked {
        t.Fatalf("unlinked %x %x", *left, *right)
    }

    if err := m.Quit(); err != nil || m.ExitCode != 0 {
        t.Fatal(m.ExitCode, err)
    }
}

// TestMailAndDuplicates uses two identical input messages in a volatile
// volume. Both command lines run without a keyboard or a host file handle.
func TestMailAndDuplicates(t *testing.T) {
    //limit the size comparison to the test inputs, independent of the boot volume
    const inbox = "C:\\MAIL\\"

    cases := []struct{ zip, line, want string }{
        {"dupefinder.zip", inbox, "1 duplicate found"},
        {"pmm2ns.zip", inbox + "*.MSG C:\\INBOX", "2/2 converted"},
    }

    for _, c := range cases {
        t.Run(c.zip, func(t *testing.T) {
            m := loadTest(t, c.zip, "", c.line)

            for _, name := range []string{"ONE.MSG", "TWO.MSG"} {
                if _, err := m.Drive.Put(inbox + name, []byte("Subject: Test\r\n\r\nMail text\r\n")); err != nil {
                    t.Fatal(err)
                }
            }

            if err := m.Run(); err != nil || m.ExitCode != 0 || !strings.Contains(m.Console(), c.want) {
                t.Fatalf("exit %d: %v %s", m.ExitCode, err, m.Console())
            }

            if c.zip == "pmm2ns.zip" {
                b, err := m.Drive.CopyFile("C:\\INBOX")

                if err != nil || bytes.Count(b, []byte("Subject: Test")) != 2 {
                    t.Fatal("mailbox", err, string(b))
                }
            }
        })
    }
}

// TestEditorNewDocument covers WinFileDlg's Save As mode on a blank client.
func TestEditorNewDocument(t *testing.T) {
    m := loadTest(t, "edp101b2.zip", "", "")

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    m.ChooseSave = func() string { return "C:\\NEW.TXT" }

    if err := m.Key('A', 0, 0); err != nil {
        t.Fatal(err)
    }

    if err := m.Command(24334); err != nil {
        t.Fatal(err)
    }

    data, err := m.Drive.CopyFile("NEW.TXT")

    if err != nil || strings.TrimSpace(string(data)) != "A" {
        t.Fatalf("Save As: %v, %q, %v", err, data, m.TakeDialogs())
    }
}
