package pm

import (
    "image"
    "os"
    "slices"
    "strings"
    "testing"

    "pmanywhere/program"
)

// TestPMView uses the English trial's own file reader, menu procedure,
// worker-driven bitmap strips and status bar on two distinct images.
func TestPMView(t *testing.T) {
    for _, file := range []string{"SPIRAL.BMP", "JULIA.BMP"} {
        t.Run(file, func(t *testing.T) {
            checkPMView(t, file)
        })
    }
}

// checkPMView verifies painting, an original image operation and shutdown.
// The initial window is smaller than the image, then large enough for 1:1.
func checkPMView(t *testing.T, file string) {
    t.Helper()

    m := loadTest(t, program.PMViewInstaller, "", "C:\\" + file)
    src, err := os.ReadFile("../apps/" + file)

    if err != nil {
        t.Fatal(err)
    }

    if _, err := m.Drive.Put(file, src); err != nil {
        t.Fatal(err)
    }

    if err := m.Run(); err != nil {
        t.Fatal(err)
    }

    if !strings.Contains(m.Title(), "Trial Version") || !strings.Contains(m.Title(), file) ||
        len(m.Menu) != 6 || m.Menu[0].Label != "~File" || m.Drawing == nil {
        t.Fatalf("unexpected startup %q, %d menus", m.Title(), len(m.Menu))
    }

    if len(m.Menu[1].Children) == 0 || !strings.Contains(m.Menu[1].Children[0].Label, "Undo") {
        t.Fatal("Edit menu has no initial Undo command")
    }

    if enabled, _ := m.MenuState(m.Menu[1].Children[0].ID); enabled {
        t.Fatal("Undo should be disabled before the first edit")
    }

    checkImagePosition(t, m)
    checkPMViewToolbar(t, m)

    if err := m.Resize(805, 601); err != nil {
        t.Fatal(err)
    }

    checkImagePosition(t, m)

    if m.Drawing.Image.Bounds().Size() != image.Pt(640, 420) {
        t.Fatal("natural bitmap size", m.Drawing.Image.Bounds())
    }

    status := m.Canvas()

    if status == nil || status.StatusHeight == 0 || len(status.StatusText) == 0 ||
        status.StatusText[0].Text != file {
        t.Fatal("missing guest status bar")
    }

    before := m.Drawing.Image

    if err := m.Command(1087); err != nil {
        t.Fatal(err)
    }

    checkImagePosition(t, m)

    for _, y := range []int{0, 32, 210, 419} {
        r, g, b, a := before.At(101, y).RGBA()
        nr, ng, nb, na := m.Drawing.Image.At(101, y).RGBA()

        if a != 0xffff || na != a ||
            nr + r != 0xffff ||
            ng + g != 0xffff ||
            nb + b != 0xffff {
            t.Fatalf("unexpected negative at row %d", y)
        }
    }

    for _, label := range []string{"Undo Negative", "Redo Negative"} {
        undo := m.Menu[1].Children[0]
        enabled, _ := m.MenuState(undo.ID)

        if !enabled || !strings.HasPrefix(undo.Label, label) {
            t.Fatalf("expected enabled %q, got %q", label, undo.Label)
        }

        if err := m.Command(undo.ID); err != nil {
            t.Fatal(err)
        }
    }

    checkPMViewDialogs(t, m)
    checkPMViewScreen(t, m)

    if err := m.Quit(); err != nil {
        t.Fatal(err)
    }

    if m.ExitCode != 0 {
        t.Fatalf("exit code %d", m.ExitCode)
    }
}

// checkPMViewScreen checks the guest's transition to a client-only frame,
// redistribution of image bands on resize and restoration through Escape.
func checkPMViewScreen(t *testing.T, m *Machine) {
    t.Helper()

    previous := m.sizes[m.clientHWND]

    if err := m.Command(1118); err != nil {
        t.Fatal(err)
    }

    if !m.FullScreen() || !m.PointerHidden() || len(m.Buttons) != 0 ||
        m.sizes[m.clientHWND] != (pair{systemValue(20), systemValue(21)}) {
        t.Fatal("full-screen frame was not installed")
    }

    if err := m.Resize(1440, 900); err != nil {
        t.Fatal(err)
    }

    checkImagePosition(t, m)

    if err := m.Key(0, 15, 0); err != nil {
        t.Fatal(err)
    }

    if m.FullScreen() || m.PointerHidden() || len(m.Buttons) != 13 ||
        m.sizes[m.clientHWND] != previous {
        t.Fatal("Escape did not restore the original PM frame", m.sizes[m.clientHWND])
    }

    checkPMViewToolbarEdges(t, m)
    checkImagePosition(t, m)
}

// checkPMViewToolbarEdges verifies the guest-painted group on startup and
// after the frame has attached the same group to a new parent.
func checkPMViewToolbarEdges(t *testing.T, m *Machine) {
    t.Helper()

    //the trial paints a single raised group around its buttons, ending
    //at x=322 even if the rest of the client is much wider
    marks := m.ToolbarMarks()
    borders := []Mark{
        {X: 1, Y: 1, W: 322, H: 1, RGB: 0xffffff},
        {X: 1, Y: 28, W: 322, H: 1, RGB: 0x808080},
        {X: 322, Y: 1, W: 1, H: 28, RGB: 0x808080},
    }

    for _, edge := range borders {
        if !slices.Contains(marks, edge) {
            t.Fatalf("missing guest toolbar edge %+v", edge)
        }
    }
}

// checkPMViewToolbar exercises guest-painted buttons and the View menu.
// Restoring the bar must repaint the original controls with their gaps.
func checkPMViewToolbar(t *testing.T, m *Machine) {
    t.Helper()

    if len(m.Buttons) != 13 || m.ToolbarHeight() != 30 {
        t.Fatal("missing toolbar", len(m.Buttons), m.ToolbarHeight())
    }

    checkPMViewToolbarEdges(t, m)

    open := m.Buttons[0]

    if open.Command != 1003 || open.X != 4 || open.Y != 4 || open.Face == nil ||
        open.Face.Bounds().Size() != image.Pt(23, 22) || m.Buttons[7].X != 173 {
        t.Fatal("incorrect toolbar layout")
    }

    if err := m.Command(1122); err != nil {
        t.Fatal(err)
    }

    if len(m.Buttons) != 0 || m.ToolbarHeight() != 0 || len(m.ToolbarMarks()) != 0 {
        t.Fatal("hidden toolbar still occupies space")
    }

    if err := m.Command(1122); err != nil {
        t.Fatal(err)
    }

    if len(m.Buttons) != 13 || m.Buttons[0].Command != open.Command ||
        m.Buttons[0].Face == nil || m.Buttons[0].Face == open.Face {
        t.Fatal("toolbar did not repaint")
    }
}

// checkImagePosition allows the extra pixel on either side for odd margins.
func checkImagePosition(t *testing.T, m *Machine) {
    t.Helper()

    d := m.Drawing
    area := m.sizes[m.clientHWND]

    if d == nil {
        t.Fatal("missing image")
    }

    dx := area[0] - d.W - 2 * d.X
    dy := area[1] - d.H - 2 * d.Y

    if dx < -1 || dx > 1 || dy < -1 || dy > 1 {
        t.Fatalf("image %dx%d at (%d,%d) in %v", d.W, d.H, d.X, d.Y, area)
    }
}

// checkAboutParagraph compares every word of the guest's original static
// control with the visible lines. Word breaks depend on the screen font.
func checkAboutParagraph(t *testing.T, m *Machine, view *ClientView) {
    t.Helper()

    const ending = "for more information."

    for _, item := range m.dialogItems {
        text := m.titles[item.Handle]

        if item.Class != wcStatic || !strings.HasSuffix(text, ending) {
            continue
        }

        var lines []string

        for _, run := range view.Runs {
            if run.Window != item.Handle {
                continue
            }

            if run.Left() < item.X || run.Left() + run.Font.Metrics().Width(run.Text) > item.X + item.W ||
                run.Y < view.Height - item.Y - item.H ||
                run.Y + run.Font.Metrics().Height() > view.Height - item.Y {
                t.Fatalf("About label outside its original control: %+v", run)
            }

            lines = append(lines, run.Text)
        }

        if !slices.Equal(strings.Fields(text), strings.Fields(strings.Join(lines, " "))) {
            t.Fatalf("incomplete About label: %q", lines)
        }

        return
    }

    t.Fatal("missing About paragraph")
}

// checkPMViewDialogs clicks the original OK controls and checks that the
// guest's Solarize filter produces a different image at the same size.
func checkPMViewDialogs(t *testing.T, m *Machine) {
    t.Helper()

    before := m.Drawing.Image

    for _, test := range []struct {
        id    int
        title string
    }{
        {1139, "About PMView"},
        {1138, "System Information"},
        {1086, "Solarize"},
    } {
        if err := m.Command(test.id); err != nil {
            t.Fatal(err)
        }

        v := m.Canvas()

        if !m.Modal() || m.Title() != test.title || v == nil || !v.Dialog {
            t.Fatalf("dialog %q missing", test.title)
        }

        if test.id == 1139 &&
            (v.Picture == nil || v.Picture.Image.Bounds().Size() != image.Pt(124, 96)) {
            t.Fatal("missing original PMView logo")
        }

        if test.id == 1139 {
            checkAboutParagraph(t, m, v)
        }

        if test.id == 1086 {
            for _, label := range []string{"Darken", "Brighten"} {
                found := false

                for _, run := range v.Runs {
                    if run.Text != label {
                        continue
                    }

                    for _, item := range m.dialogItems {
                        if item.Handle == run.Window {
                            right := run.X + run.Font.Metrics().Width(label)
                            found = run.X > item.X && right <= item.X + item.W

                            break
                        }
                    }
                }

                if !found {
                    t.Fatalf("Solarize radio label %q does not fit", label)
                }
            }
        }

        if test.id == 1138 {
            expectedLimit := "512 MB"

            if nativeHeap {
                expectedLimit = "3072 MB"
            }

            product, memory, high, boot := false, false, false, false

            for _, run := range v.Runs {
                if run.X < 0 || run.Y < 0 || run.Y + run.Font.Metrics().Height() > v.Height {
                    continue
                }

                switch {
                    case strings.Contains(run.Text, "Product name"):
                        product = run.Font.Mono && run.Font.Metrics().Width(run.Text) <= run.clipWidth

                    case strings.Contains(run.Text, "Virtual address limit"):
                        memory = strings.HasSuffix(run.Text, expectedLimit) &&
                            run.Font.Metrics().Width(run.Text) <= run.clipWidth

                    case strings.Contains(run.Text, "High memory support"):
                        //PMView recognizes the API even with a 512 MiB address limit
                        high = strings.HasSuffix(run.Text, "Yes") &&
                            run.Font.Metrics().Width(run.Text) <= run.clipWidth

                    case strings.Contains(run.Text, "Boot drive"):
                        boot = true
                }
            }

            if !product || !memory || !high || !boot {
                t.Fatal("missing, misaligned or clipped system information")
            }
        }

        for _, item := range m.dialogItems {
            if item.Class == 3 && m.titles[item.Handle] == "OK" {
                x, y := item.X + item.W / 2, v.Height - item.Y - item.H / 2

                if !m.PressButton(x, y) ||
                    m.pressed != item.Handle ||
                    !m.PressButton(-1, -1) {
                    t.Fatal("OK press and release did not update the button")
                }

                if err := m.Click(x, y); err != nil {
                    t.Fatal(err)
                }

                break
            }
        }

        if m.Modal() || m.Drawing == nil || !strings.Contains(m.Title(), "Trial Version") {
            t.Fatal("owner did not resume after", test.title)
        }
    }

    after := m.Drawing.Image

    if before.Bounds() != after.Bounds() {
        t.Fatal("Solarize changed the image dimensions")
    }

    for y := 0; y < before.Bounds().Dy(); y += 7 {
        if before.At(101, y) != after.At(101, y) {
            return
        }
    }

    t.Fatal("Solarize did not affect the sampled column")
}
