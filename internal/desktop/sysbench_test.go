package desktop

import (
    "bytes"
    "fmt"
    "image"
    "image/draw"
    "os"
    "runtime"
    "slices"
    "strings"

    "pmanywhere/program"
    pm "pmanywhere/runtime"
)

// checkSysbenchWindow launches the local benchmark with its virtual tools,
// dismisses the startup notebook and verifies two resized result windows.
func checkSysbenchWindow() (err error) {
    const path = "../../apps/sysb095d.zip"

    if _, err := os.Stat(path); os.IsNotExist(err) {
        return nil
    }

    defer func() {
        if recovered := recover(); recovered != nil {
            err = fmt.Errorf("SysBench widget check failed, %v", recovered)
        }
    }()

    var archive, data []byte
    var name string
    var m *pm.Machine

    if archive, err = program.ReadFile(path); err != nil {
        return err
    }

    if name, data, err = program.Decode("sysb095d.zip", archive, "SYSBENCH.EXE"); err != nil {
        return err
    }

    if m, err = pm.New(name, data, ""); err != nil {
        return err
    }

    defer m.Close()

    m.Profile = pm.BenchmarkProfile()

    if m.Tools, err = program.SysbenchFiles(m.Drive, archive); err != nil {
        return err
    }

    if err := m.Run(); err != nil {
        return err
    }

    for m.Busy() {
        if err := m.Run(); err != nil {
            return err
        }
    }

    if !m.Modal() {
        return fmt.Errorf("SysBench startup notebook is missing")
    }

    w := window{
        Options: Options{
            Theme:    "warp4",
            Language: "en",
        },
        guest: m,
        dpi:   96,
    }

    defer w.closeSurfaces()
    defer w.closeOwners(0)
    defer call("wm", "withdraw", ".")

    call("setDensity", num(w.dpi))
    call("buildWindow")
    w.controls()
    w.refresh()

    if w.dialogHost() == nil {
        call("showWindow")
    }

    call("update")

    if checkWindowRoles != nil {
        if err := checkWindowRoles(&w); err != nil {
            return err
        }
    }

    if err := w.clickGuestLabel("OK"); err != nil {
        return err
    }

    if m.Modal() || !strings.Contains(m.Title(), "Ready") {
        return fmt.Errorf("SysBench did not show the main window after startup")
    }

    if err := m.Command(5108); err != nil {
        return err
    }

    for _, geometry := range []string{"814x594+44+41", "542x386+81+56"} {
        if err := w.checkResultDialogs(geometry); err != nil {
            return err
        }
    }

    return nil
}

// resultLineHeight is the guest's vertical increment per SysBench tree row.
const resultLineHeight = 16 // Logical PM pels.

// resultLineMoved follows a second visible row through a line scroll. A
// clipped first row disappears and a new label can occupy its old position.
func resultLineMoved(before, after []pm.TextRun, delta int) bool {
    if len(before) == 0 {
        return false
    }

    second := slices.IndexFunc(before, func(run pm.TextRun) bool {
        return run.Y > before[0].Y
    })

    if second < 0 {
        return false
    }

    anchor := before[second]

    return slices.ContainsFunc(after, func(run pm.TextRun) bool {
        return run.Window == anchor.Window && run.Text == anchor.Text &&
            run.X == anchor.X && run.Y == anchor.Y + delta
    })
}

// checkResultArrows tests that the corner grip leaves the bottom arrow
// clickable. Restore the initial row before scrolling down for dialog tests.
func (w *window) checkResultArrows() error {
    const arrowCenter = 10 // Logical pixels from the end of the bar.

    view := w.guest.Canvas()

    if view.ScrollWidth == 0 || len(view.Runs) == 0 {
        return fmt.Errorf("missing SysBench results or scrollbar")
    }

    x := view.Width - view.ScrollWidth / 2
    down := view.Height - arrowCenter
    before := view.Runs

    for _, y := range []int{down, arrowCenter, down} {
        if err := w.clickClient(x, y); err != nil {
            return err
        }

        rows := w.guest.Canvas().Runs
        delta := -resultLineHeight

        if y == arrowCenter {
            delta = resultLineHeight
        }

        if !resultLineMoved(before, rows, delta) {
            return fmt.Errorf("scrollbar did not respond at (%d, %d)", x, y)
        }

        before = rows
    }

    return nil
}

// checkResultDialogs scrolls the tree and compares the owner position,
// size and client pixels before and after Machine data and About.
func (w *window) checkResultDialogs(geometry string) error {
    const client = ".paper.view"

    call("wm", "geometry", ".", geometry)
    call("update")

    owner := call("wm", "geometry", ".")
    width := number(call("winfo", "width", client))
    height := number(call("winfo", "height", client))

    if err := w.guest.Resize(width, height); err != nil {
        return err
    }

    w.refresh()
    call("update")

    if err := w.checkResultArrows(); err != nil {
        return err
    }

    before := w.resultPixels(width, height)

    if len(before) == 0 {
        return fmt.Errorf("empty SysBench result area at %s", owner)
    }

    expected := owner

    //portable hosts retain only the client while a dialog is open
    if runtime.GOOS != "windows" && runtime.GOOS != "darwin" {
        expected = fmt.Sprintf(
            "%dx%d+%s+%s",
            width,
            height,
            call("winfo", "rootx", client),
            call("winfo", "rooty", client),
        )
    }

    for _, id := range []int{5260, 5103} {
        if err := w.guest.Command(id); err != nil {
            return err
        }

        w.refresh()
        call("update")

        if !w.guest.Modal() {
            return fmt.Errorf("SysBench dialog %d did not open", id)
        }

        if got := w.ownerGeometry(1); got != expected {
            return fmt.Errorf("SysBench dialog %d owner geometry %q, want %q", id, got, expected)
        }

        if err := w.checkDialogThemes(); err != nil {
            return err
        }

        if err := w.clickGuestLabel("OK"); err != nil {
            return err
        }

        if w.guest.Modal() || call("wm", "geometry", ".") != owner ||
            !bytes.Equal(before, w.resultPixels(width, height)) {
            return fmt.Errorf("SysBench dialog %d changed the results at %s", id, owner)
        }
    }

    return nil
}

// resultPixels captures the visible result pane without the title bar or
// its focus indicators. Portable hosts use the runtime's client renderer.
func (w *window) resultPixels(width, height int) []byte {
    const client = ".paper.view"

    if width < 1 || height < 1 || width * height > 16000000 ||
        call("winfo", "ismapped", client) != "1" ||
        number(call("winfo", "width", client)) != width ||
        number(call("winfo", "height", client)) != height {
        return nil
    }

    view := w.guest.Canvas()

    if view == nil || view.Width != width || view.Height != height || len(view.Runs) == 0 {
        return nil
    }

    dst := image.NewRGBA(image.Rect(0, 0, width, height))

    if runtime.GOOS != "windows" {
        view.PaintAtDPI(dst, w.dpi)

        return dst.Pix
    }

    frame := frameImage(16000000)
    x := number(call("winfo", "rootx", client)) - number(call("winfo", "rootx", "."))
    y := number(call("winfo", "rooty", client)) - number(call("winfo", "rooty", "."))
    origin := image.Pt(x, y)

    if frame == nil || !dst.Bounds().Add(origin).In(frame.Bounds()) {
        return nil
    }

    draw.Draw(dst, dst.Bounds(), frame, origin, draw.Src)

    //a blank capture would allow two failed draws to compare equal
    if bytes.Equal(dst.Pix[4:], dst.Pix[:len(dst.Pix) - 4]) {
        return nil
    }

    return dst.Pix
}
