//go:build !js

package vp

import (
    "image"
    "slices"
    "testing"

    pm "pmanywhere/runtime"
)

// TestPascalControls builds the real example, drives it at idle boundaries
// and checks what its OS/2 window procedure reported after each interaction.
func TestPascalControls(t *testing.T) {
    exe := compileExample(t, testInstallation(t), "web/demos/pascal/CONTROLS.PAS")
    m, err := pm.New("CONTROLS.EXE", exe, "")

    if err != nil {
        t.Fatal(err)
    }

    defer m.Close()

    m.StandardDialogs = true

    if _, err := m.Drive.Put("TEST1.TXT", []byte("Document")); err != nil {
        t.Fatal(err)
    }

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    if m.Title() != "PM Controls 1.0" || m.Modal() || m.Image.Icon(m.FrameIconID()) == nil {
        t.Fatal("missing PM frame or miniature", m.Title())
    }

    const dialogRGB = 0xcccccc // SYSCLR_DIALOGBACKGROUND in the default PM color scheme.

    view := m.Canvas()

    if view == nil || !slices.Contains(view.Marks, pm.Mark{W: view.Width, H: view.Height, RGB: dialogRGB}) {
        t.Fatal("PM Controls did not paint its client with the dialog background")
    }

    for _, label := range []string{
        "Entry field", "Drop-down list", "Editable combo box", "List box",
        "Spin button", "Slider", "Value set", "Horizontal scroll bar",
        "Notebook style", "Multiline entry", "Container", "Disabled button",
    } {
        controlLabel(t, m, label)
    }

    checkControlMenus(t, m)
    checkControlButtons(t, m)
    checkControlFields(t, m)
    checkControlPages(t, m)
    checkControlDialogs(t, m)

    const success = 0 // Guest exit status.

    clickControlLabel(t, m, "Close")

    if m.ExitCode != success {
        t.Fatal("close did not exit cleanly", m.ExitCode)
    }
}

// checkControlMenus exercises the action bar and the menu windows created
// entirely by the guest, with no resource file or host command shortcuts.
func checkControlMenus(t *testing.T, m *pm.Machine) {
    t.Helper()

    const (
        tests       = 302 // ID of Menu tests in CONTROLS.PAS.
        submenu     = 304
        conditional = 305
        toggle      = 310
        inactive    = 311
        first       = 312
        second      = 313
        headings    = 3 // File, Menu tests and Help.
        rows        = 5 // Includes the separator between commands and cascades.
        actions     = 2 // Commands in each nested menu.
    )

    if len(m.Menu) != headings || m.Menu[1].ID != tests ||
        m.Menu[2].Label != "~Help" || !m.Menu[2].RightAligned() {
        t.Fatalf("unexpected PM Controls action bar %+v", m.Menu)
    }

    items, err := m.TrackSubmenu(tests, true)

    if err != nil {
        t.Fatal(err)
    }

    if len(items) != rows || items[2].Label != "" || items[3].ID != submenu ||
        items[4].ID != conditional || items[4].DefaultID != first {
        t.Fatalf("incorrect cascade or separator %+v", items)
    }

    for _, id := range []int{submenu, conditional} {
        children, err := m.TrackSubmenu(id, true)

        if err != nil {
            t.Fatal(err)
        }

        if len(children) != actions {
            t.Fatalf("submenu %d has %d entries", id, len(children))
        }

        if _, err := m.TrackSubmenu(id, false); err != nil {
            t.Fatal(err)
        }
    }

    if _, err := m.TrackSubmenu(tests, false); err != nil {
        t.Fatal(err)
    }

    if enabled, _ := m.MenuState(inactive); enabled {
        t.Fatal("MIA_DISABLED was lost when attaching the menu")
    }

    for _, step := range []struct {
        command  int
        feedback string
        checked  bool
    }{
        {first, "Menu: first command (default)", true},
        {toggle, "Menu check mark: off", false},
        {second, "Menu: second command", false},
        {toggle, "Menu check mark: on", true},
    } {
        if err := m.Command(step.command); err != nil {
            t.Fatal(err)
        }

        controlLabel(t, m, step.feedback)

        if enabled, checked := m.MenuState(toggle); !enabled || checked != step.checked {
            t.Fatalf("wrong state after %q", step.feedback)
        }
    }
}

// controlLabel returns the visible PM text run for a control or status label.
func controlLabel(t *testing.T, m *pm.Machine, label string) pm.TextRun {
    t.Helper()

    for _, run := range m.Canvas().Runs {
        if run.Text == label {
            return run
        }
    }

    t.Fatalf("missing label %q in %s", label, m.Title())

    return pm.TextRun{}
}

// clickControlLabel clicks the center of the requested PM label.
func clickControlLabel(t *testing.T, m *pm.Machine, label string) {
    t.Helper()

    run := controlLabel(t, m, label)

    if err := m.Click(run.Left() + run.Width() / 2, run.Y + run.Font.Metrics().Height() / 2); err != nil {
        t.Fatal(err)
    }
}

// checkControlButtons checks ordinary and three-state buttons, radio groups,
// single-selection records, a pressed spin arrow and the horizontal scrollbar.
func checkControlButtons(t *testing.T, m *pm.Machine) {
    t.Helper()

    for _, step := range []struct {
        label    string
        feedback string
    }{
        {"Check box", "Check box: checked"},
        {"Three-state check box", "Three-state check box: unchecked"},
        {"Radio button B", "Radio button B: checked"},
        {"Push button", "Push button: default action"},
        {"Disabled button", "Push button: default action"},
        {"Document", "Container selection: Document"},
        {"Picture", "Container selection: Picture"},
    } {
        clickControlLabel(t, m, step.label)
        controlLabel(t, m, step.feedback)
    }

    // Logical positions inside CONTROLS.PAS. The two spin halves share a
    // diagonal. Crossing it before release must cancel the original press.
    up := image.Pt(595, 52)
    down := image.Pt(604, 61)
    idle := m.Canvas().ControlMarks()

    if !m.PressButton(up.X, up.Y) || slices.Equal(idle, m.Canvas().ControlMarks()) {
        t.Fatal("spin arrow did not depress")
    }

    if !m.TrackButton(down.X, down.Y) || !slices.Equal(idle, m.Canvas().ControlMarks()) {
        t.Fatal("spin arrow remained pressed across the diagonal")
    }

    if err := m.Click(down.X, down.Y); err != nil {
        t.Fatal(err)
    }

    controlLabel(t, m, "25")

    //sample the slider track, a value cell and the right scroll arrow in guest client pixels
    for _, step := range []struct {
        point    image.Point
        feedback string
    }{
        {up, "Spin button: 26"},
        {down, "Spin button: 25"},
        {image.Pt(555, 106), "Slider step: 7"},
        {image.Pt(582, 175), "Value set: row 2, column 4"},
        {image.Pt(599, 230), "Horizontal scroll bar: 26"},
    } {
        m.PressButton(step.point.X, step.point.Y)

        if err := m.Click(step.point.X, step.point.Y); err != nil {
            t.Fatal(err)
        }

        controlLabel(t, m, step.feedback)
    }
}

// checkControlFields distinguishes list selections from free-form edits.
// Mixed newline styles must count as separate lines in the guest MLE.
func checkControlFields(t *testing.T, m *pm.Machine) {
    t.Helper()

    const (
        edit  = -1 // Commit text without a list selection.
        earth = 2  // Third item in the example's zero-based planet list.
        mars  = 3  // Fourth planet.
    )

    for _, field := range m.Canvas().Fields {
        text, index := "", edit

        switch {
            case field.Multiline:
                text = "First\nSecond\r\nThird"

            case field.List:
                index = mars

            case field.Choices == nil:
                text = "Grüsse aus Basel"

            case field.Editable:
                text = "Luna"

            case slices.Contains(field.Choices, "Earth"):
                index = earth

            default:
                continue
        }

        if err := m.SetField(field.Handle, text, index); err != nil {
            t.Fatal(err)
        }
    }

    for _, field := range m.Canvas().Fields {
        switch field.Text {
            case "Grüsse aus Basel", "Luna", "Earth", "Mars", "First\nSecond\nThird", "Classic, right tabs":
                continue

            default:
                t.Fatalf("unexpected field value %q", field.Text)
        }
    }

    controlLabel(t, m, "Multiline entry: 3 lines")
}

// checkControlPages switches the active book in place. A click on the
// relocated tab must reach the same PM page as its original position.
func checkControlPages(t *testing.T, m *pm.Machine) {
    t.Helper()

    var selector pm.FieldView

    for _, field := range m.Canvas().Fields {
        if field.Text == "Classic, right tabs" {
            selector = field

            break
        }
    }

    styles := []string{
        "Classic, right tabs", "Classic, left tabs", "Warp 4, top tabs",
        "Warp 4, bottom tabs", "Spiral binding",
    }

    if !slices.Equal(selector.Choices, styles) {
        t.Fatal("missing notebook style selector", selector.Choices)
    }

    for i, style := range styles {
        if err := m.SetField(selector.Handle, style, i); err != nil {
            t.Fatal(err)
        }

        one := controlLabel(t, m, "One")
        two := controlLabel(t, m, "Two")
        page := controlLabel(t, m, "First page")

        switch style {
            case "Classic, left tabs":
                if one.X >= page.X || one.Y >= two.Y {
                    t.Fatal("tabs are not on the left")
                }

            case "Warp 4, top tabs":
                if one.Y >= page.Y || one.X >= two.X {
                    t.Fatal("tabs are not at the top")
                }

            case "Warp 4, bottom tabs":
                if one.Y <= page.Y || one.X >= two.X {
                    t.Fatal("tabs are not at the bottom")
                }

            default:
                if one.X <= page.X || one.Y >= two.Y {
                    t.Fatal("tabs are not on the right")
                }
        }

        clickControlLabel(t, m, "Two")
        controlLabel(t, m, "Second page")
        controlLabel(t, m, "Notebook page: 2")
        clickControlLabel(t, m, "One")
        controlLabel(t, m, "First page")
    }
}

// checkControlDialogs confirms the default action of all four system
// dialogs and checks the values reported by the Pascal code on return.
func checkControlDialogs(t *testing.T, m *pm.Machine) {
    t.Helper()

    const (
        enter       = 30 // OS/2 VK_ENTER.
        noCharacter = 0
        noModifiers = 0
        document    = "C:\\TEST1.TXT"
    )

    for _, step := range []struct {
        button   string
        feedback string
    }{
        {"Open...", "Selected path: " + document},
        {"Save as...", "Selected path: C:\\SAMPLE.TXT"},
        {"Font...", "Font: Workplace Sans"},
        {"Message...", "Message box: No"},
    } {
        clickControlLabel(t, m, step.button)

        if !m.Modal() || m.DialogOwner() == nil {
            t.Fatal("missing standard dialog", step.button)
        }

        if step.button == "Open..." && !m.SelectImportedFile(document) {
            t.Fatal("could not select virtual document")
        }

        if err := m.Key(noCharacter, enter, noModifiers); err != nil {
            t.Fatal(err)
        }

        if m.Modal() || m.Title() != "PM Controls 1.0" {
            t.Fatal("failed to restore the controls sample", step.button)
        }

        controlLabel(t, m, step.feedback)
    }
}
