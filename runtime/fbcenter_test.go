package pm

import (
    "image"
    "os"
    "slices"
    "testing"

    "pmanywhere/program"
)

// centerSession opens the unmodified File Browser Center 1.00 and its
// sibling modules inside the virtual drive, just like a ZIP member launch.
func centerSession(t *testing.T) *Machine {
    t.Helper()
    useTestEngine(t)

    const (
        archive = "../apps/fbrowser.zip"
        member  = "FBCENTER.EXE"
    )

    packed, err := program.ReadFile(archive)

    if os.IsNotExist(err) {
        t.Skip("missing local fixture " + archive)
    }

    if err != nil {
        t.Fatal(err)
    }

    name, data, err := program.Decode(archive, packed, member)

    if err != nil {
        t.Fatal(err)
    }

    inputs, err := program.ArchiveInputs(packed, member)

    if err != nil {
        t.Fatal(err)
    }

    m, err := NewWithDirectory(name, data, "", inputs.Libraries, inputs.Directory)

    if err != nil {
        t.Fatal(err)
    }

    t.Cleanup(m.Close)
    m.SetSessionPrograms(inputs.SessionImages)
    inputs.Times.Apply(m.Drive)

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    return m
}

// centerStart locates the guest-painted Start label on any desktop edge.
func centerStart(t *testing.T, m *Machine) image.Point {
    t.Helper()

    view := m.Canvas()
    strip, screen, style := m.DesktopBounds()

    if view == nil || style & wsVisible == 0 || !strip.In(screen) || m.Title() != "FBCenter" ||
        strip.Dx() != view.Width || strip.Dy() != view.Height {
        t.Fatal("missing desktop bar", strip, screen, style)
    }

    for _, run := range view.Runs {
        if run.Text == "Start" {
            return image.Pt(run.Left() + run.Width() / 2, run.Y + run.Font.Metrics().Height() / 2)
        }
    }

    t.Fatal("missing Start label")

    return image.Point{}
}

// centerAction opens the original context menu and selects a live command.
func centerAction(t *testing.T, m *Machine, label string) {
    t.Helper()

    at := centerStart(t, m)

    if err := m.ContextAt(at.X, at.Y); err != nil {
        t.Fatal(err)
    }

    if m.Context == nil {
        t.Fatal("missing context menu")
    }

    for _, item := range m.Context.Items {
        if item.Label == label {
            if err := m.Command(item.ID); err != nil {
                t.Fatal(err)
            }

            return
        }
    }

    t.Fatalf("missing menu entry %q", label)
}

// checkCenterPopup checks both the original menu text and the desktop
// placement reconstructed from the host's top-left client coordinates.
func checkCenterPopup(t *testing.T, m *Machine) {
    t.Helper()

    const barID = 100 // The bar and StartMenu both use this WinCreateWindow ID.

    at := centerStart(t, m)

    if err := m.Click(at.X, at.Y); err != nil {
        t.Fatal(err)
    }

    strip, screen, _ := m.DesktopBounds()
    popup := m.Canvas().Popup

    if popup == nil || popup.Handle == m.clientHWND ||
        !slices.ContainsFunc(popup.Runs, func(run TextRun) bool { return run.Text == "Programs" }) {
        t.Fatal("Start did not open the guest's menu")
    }

    left := strip.Min.X + popup.X
    top := strip.Max.Y - popup.Y
    bounds := image.Rect(left, top - popup.H, left + popup.W, top)

    if !bounds.In(screen) || bounds != m.windowRect(popup.Handle) {
        t.Fatal("popup did not stay at its PM desktop position", strip, bounds, screen)
    }

    if err := m.PopupKey(vkEsc); err != nil {
        t.Fatal(err)
    }

    if m.winQueryWindowUShort(params{m.clientHWND, qwsID}) != barID ||
        m.winWindowFromID(params{hwndDesktop, barID}) != m.clientHWND {
        t.Fatal("the temporary menu displaced the desktop window's identity")
    }

    if m.Canvas().Popup != nil {
        t.Fatal("Escape did not close the popup")
    }
}

// TestFBCenter moves a frameless application through all desktop edges
// using its original dialog. The URL remains a draft throughout the test.
func TestFBCenter(t *testing.T) {
    const draft = "C:\\test"

    m := centerSession(t)
    root := m.clientHWND

    centerStart(t, m)
    checkCenterPopup(t, m)

    fields := m.Canvas().Fields

    if len(fields) != 1 {
        t.Fatal("missing URL entry", fields)
    }

    field := fields[0]

    if err := m.Click(field.X + field.W / 2, field.Y + field.H / 2); err != nil {
        t.Fatal(err)
    }

    if err := m.SetEditor(field.Handle, draft, len(draft), len(draft)); err != nil {
        t.Fatal(err)
    }

    centerAction(t, m, "~About...")

    if !m.FixedDialog() || m.DesktopClient() || m.Title() != "About FBCenter" {
        t.Fatal("About did not suspend the bar", m.Title())
    }

    pressDialogButton(t, m, didOK)

    if m.clientHWND != root || m.titles[field.Handle] != draft {
        t.Fatal("dialog dismissal lost the bar or its entry")
    }

    for _, position := range []string{"Right", "Left", "Top", "Bottom"} {
        centerAction(t, m, "~Settings...")

        view := m.Canvas()

        if !m.FixedDialog() || view == nil || len(view.Fields) != 1 {
            t.Fatal("missing Position control")
        }

        choice := view.Fields[0]
        row := slices.Index(choice.Choices, position)

        if row < 0 {
            t.Fatal("missing position", position)
        }

        if err := m.SetField(choice.Handle, position, row); err != nil {
            t.Fatal(err)
        }

        pressDialogButton(t, m, didOK)

        bar, screen, _ := m.DesktopBounds()
        vertical := position == "Left" || position == "Right"

        if m.clientHWND != root || bar.Empty() ||
            vertical && bar.Dy() != screen.Dy() ||
            !vertical && bar.Dx() != screen.Dx() ||
            position == "Top" && bar.Max.Y != screen.Max.Y ||
            position == "Bottom" && bar.Min.Y != screen.Min.Y ||
            position == "Right" && bar.Max.X != screen.Max.X ||
            position == "Left" && bar.Min.X != screen.Min.X {
            t.Fatal("settings failed to reposition the same bar", position, bar, screen)
        }

        checkCenterPopup(t, m)
    }

    centerAction(t, m, "~Exit")

    if m.ExitCode != rcOK {
        t.Fatal("guest failed to exit cleanly", m.ExitCode)
    }
}
