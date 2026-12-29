package pm

import (
    "slices"
    "strings"
    "testing"
)

// directoryButton finds an enabled control on the live CBXML page. The
// returned rectangle follows any movement caused by the guest's scrollbar.
func directoryButton(t *testing.T, m *Machine, label string) (int, ControlBox) {
    t.Helper()

    height := m.sizes[m.clientHWND][1]

    for _, item := range m.formItems() {
        if item.Class != wcButton || strings.ReplaceAll(m.titles[item.Handle], "~", "") != label {
            continue
        }

        box := ControlBox{X: item.X, Y: height - item.Y - item.H, W: item.W, H: item.H}

        if m.Disabled[item.Handle] || box.Y < 0 || box.Y + box.H > height {
            t.Fatalf("unavailable directory button %q at %+v", label, box)
        }

        if item.pushButton() && !slices.Contains(m.Browser().Buttons, box) {
            t.Fatalf("no press target for %q at %+v", label, box)
        }

        return item.Handle, box
    }

    t.Fatalf("missing directory button %q", label)

    return nullHandle, ControlBox{}
}

// TestDirectoryButtons exercises the guest's real Reset and Apply commands
// below the fold, including capture loss and a drag between the two buttons.
func TestDirectoryButtons(t *testing.T) {
    const (
        width  = 640 // Logical client pels, wide enough for the tree and form.
        height = 370 // Show icons and the command row are visible on the last page.
    )

    m := loadTest(t, "fbrowser.zip", "FBROWSER.EXE", "C:\\")

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    if err := m.Resize(width, height); err != nil {
        t.Fatal(err)
    }

    if err := m.EnterAddress("about:settings(directory)"); err != nil {
        t.Fatal(err)
    }

    if err := m.Scroll(true, true); err != nil {
        t.Fatal(err)
    }

    icons, checkbox := directoryButton(t, m, "Show icons")
    reset, first := directoryButton(t, m, "Reset")
    apply, second := directoryButton(t, m, "Apply")
    original := m.checks[icons]

    click := func(box ControlBox) {
        t.Helper()

        if err := m.Click(box.X + box.W / 2, box.Y + box.H / 2); err != nil {
            t.Fatal(err)
        }
    }

    click(checkbox)

    draft := m.checks[icons]

    if draft == original {
        t.Fatal("Show icons did not change")
    }

    for _, trial := range []struct {
        handle int
        box    ControlBox
    }{{reset, first}, {apply, second}} {
        x := trial.box.X + trial.box.W / 2
        y := trial.box.Y + trial.box.H / 2
        before := m.Browser().Marks
        changed, err := m.PressControl(x, y, noModifiers)

        if err != nil || !changed || m.pressed != trial.handle || slices.Equal(before, m.Browser().Marks) {
            t.Fatalf("no mouse-down feedback for %#x: %v", trial.handle, err)
        }

        if m.checks[icons] != draft {
            t.Fatal("the command ran before release")
        }

        if changed, err := m.TrackControl(checkbox.X, checkbox.Y); err != nil || !changed ||
            !slices.Equal(before, m.Browser().Marks) {
            t.Fatalf("leaving the button retained its pressed face: %v", err)
        }

        if changed, err := m.TrackControl(x, y); err != nil || !changed {
            t.Fatalf("returning to the button did not restore the press: %v", err)
        }

        if trial.handle == reset {
            click(second)

            if m.pressed != nullHandle || m.checks[icons] != draft {
                t.Fatal("cross-button release activated a command")
            }

            click(first)

            if m.checks[icons] != original {
                t.Fatal("Reset did not restore the original setting")
            }

            click(checkbox)
        } else {
            click(second)
            click(checkbox)
            click(first)

            if m.checks[icons] != draft || m.pressed != nullHandle {
                t.Fatal("Reset did not retrieve the applied setting")
            }
        }
    }
}

// TestDirectoryPointer transfers a splitter cursor to a form and animates
// the original tree folder while the other pane contains child controls.
func TestDirectoryPointer(t *testing.T) {
    const (
        splitterInset = 1  // Rightmost logical pel in the tree panel.
        treeRowY      = 55 // Client point below the tree title.
    )

    m := loadTest(t, "fbrowser.zip", "FBROWSER.EXE", "C:\\")

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    if _, err := m.MovePointer(m.Browser().TreeWidth - splitterInset, treeRowY); err != nil ||
        m.ResizeCursor() != "ew-resize" {
        t.Fatalf("missing splitter cursor: %v", err)
    }

    if err := m.EnterAddress("about:settings(directory)"); err != nil {
        t.Fatal(err)
    }

    _, box := directoryButton(t, m, "Show icons")

    if _, err := m.MovePointer(box.X, box.Y); err != nil || m.ResizeCursor() != "" {
        t.Fatalf("stale cursor on directory form: %q, %v", m.ResizeCursor(), err)
    }

    view := m.Browser()
    drive := browserTreeRow(t, view, "C:\\")

    for _, icon := range view.Icons {
        if icon.X >= view.TreeWidth || icon.Y < view.TreeTop ||
            drive.Y < icon.Y || drive.Y >= icon.Y + icon.H {
            continue
        }

        if _, err := m.MovePointer(icon.X + icon.W / 2, icon.Y + icon.H / 2); err != nil {
            t.Fatal(err)
        }

        hover := m.Browser()

        if hover.HoverWindow != icon.Window || hover.HoverSerial == 0 {
            t.Fatal("directory form intercepted folder animation")
        }

        if err := advanceTimer(t, m, hover.HoverWindow); err != nil {
            t.Fatal(err)
        }

        if slices.Equal(view.Icons, m.Browser().Icons) {
            t.Fatal("folder image did not advance")
        }

        if _, err := m.MovePointer(box.X, box.Y); err != nil || m.Browser().HoverWindow != nullHandle {
            t.Fatalf("folder timer survived return to the form: %v", err)
        }

        return
    }

    t.Fatal("missing drive folder")
}
