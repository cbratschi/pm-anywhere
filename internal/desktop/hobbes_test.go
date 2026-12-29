package desktop

import (
    "fmt"
    "os"
    "path/filepath"
    "strings"

    pm "pmanywhere/runtime"
)

// checkCalculator enters a multiplication through Tk using the positions of
// the guest's captions. The right-aligned result comes from the LX program.
func (w *window) checkCalculator() error {
    for _, key := range []string{"7", "x", "6", "="} {
        x, y, ok := w.samplePoint(key)

        if !ok {
            return fmt.Errorf("missing calculator key %q", key)
        }

        if err := w.clickClient(x, y); err != nil {
            return err
        }
    }

    return w.requireControlText("42.")
}

// samplePoint finds the center of a rendered string in logical client pels.
func (w *window) samplePoint(caption string) (int, int, bool) {
    for _, run := range w.guest.Canvas().Runs {
        if run.Text == caption {
            x := run.Left() + run.Width() / 2
            y := run.Y + run.Font.Metrics().Height() / 2

            return x, y, true
        }
    }

    return 0, 0, false
}

// checkTreeWindow attaches the original sibling extension before opening
// the optional PMTree fixture. The DLL never leaves the guest loader.
func checkTreeWindow(path string) error {
    if path == "" {
        return nil
    }

    const extension = "PMTREEX.DLL" // PMTree's guest hook library.

    binary, err := os.ReadFile(path)

    if err != nil {
        return err
    }

    library, err := os.ReadFile(filepath.Join(filepath.Dir(path), extension))

    if err != nil {
        return err
    }

    m, err := pm.NewWithLibraries(filepath.Base(path), binary, "", map[string][]byte{extension: library})

    if err != nil {
        return err
    }

    defer m.Close()

    return checkPMWindow(m, (*window).checkWindowTree)
}

// checkWindowTree selects Window > Desktop using the real menu mnemonics,
// then sends a double-click through the application canvas and Tk bindings.
func (w *window) checkWindowTree() error {
    const desktop = `
if {![pmMenu::shortcut w]} {error "no Window heading"}
update
pmMenu::key d
update
`

    if _, err := evalScript(desktop); err != nil {
        return err
    }

    if err := w.dispatchClientInput(); err != nil {
        return err
    }

    x, y, ok := w.samplePoint("PMTREE 3.0")

    if !ok {
        return fmt.Errorf("desktop tree has no program frame")
    }

    const (
        firstPress = 30000 // Synthetic Tk timestamp in ms, after earlier fixture clicks.
        interval   = 40    // Milliseconds between successive button transitions.
    )

    stamp := firstPress

    for _, phase := range []string{"ButtonPress", "ButtonRelease", "ButtonPress", "ButtonRelease"} {
        call(
            "event", "generate", ".paper.view", "<" + phase + "-1>",
            "-time", num(stamp),
            "-x", num(pixels(x, w.dpi)),
            "-y", num(pixels(y, w.dpi)),
        )
        call("update")

        if err := w.dispatchClientInput(); err != nil {
            return err
        }

        stamp += interval
    }

    for _, run := range w.guest.Canvas().Runs {
        if strings.HasSuffix(run.Text, " Tree Window") {
            return w.checkTreeLabels()
        }
    }

    return fmt.Errorf("no client after double-clicking the PMTree frame")
}

// checkTreeLabels checks both a node and a line of window details using
// the complete PM string and the same device pixels as ordinary labels.
func (w *window) checkTreeLabels() error {
    var node, details bool

    for _, run := range w.guest.Canvas().Runs {
        isNode := strings.HasSuffix(run.Text, " Tree Window")
        isDetails := strings.HasPrefix(run.Text, "HWND: ")

        if isNode || isDetails {
            if err := w.checkTextImage(".paper.view", run); err != nil {
                return err
            }

            node = node || isNode
            details = details || isDetails
        }
    }

    if !node || !details {
        return fmt.Errorf("missing PMTree label, node %t, details %t", node, details)
    }

    return nil
}

// checkHelpViewer opens the original PMTree book without loading the EXE.
func checkHelpViewer(path string) error {
    if path == "" {
        return nil
    }

    const library = "PMTREE.HLP" // Original IPFC library alongside the optional test program.

    data, err := os.ReadFile(filepath.Join(filepath.Dir(path), library))

    if err != nil {
        return err
    }

    m, err := pm.NewHelpViewer(library, data)

    if err != nil {
        return err
    }

    defer m.Close()

    return checkPMWindow(m, (*window).checkHelpNavigation)
}

// checkHelpNavigation uses the native link, history and entry field bindings
// in an independent book window at the same zoom as the guest fixtures.
func (w *window) checkHelpNavigation() error {
    const (
        searchFields = 1   // The standalone reader has one query field.
        insideX      = "8" // Tk pixels inside the entry bevel at 150 percent.
        insideY      = "6"
    )

    for _, caption := range []string{"PMTREE Main Window", "Previous", "Index"} {
        x, y, ok := w.samplePoint(caption)

        if !ok {
            return fmt.Errorf("missing help link or button %q", caption)
        }

        if err := w.clickClient(x, y); err != nil {
            return err
        }
    }

    if err := w.requireControlText("Enter Metafile Name Dialog"); err != nil {
        return err
    }

    if err := w.clickGuestLabel("Search..."); err != nil {
        return err
    }

    fields := w.guest.Canvas().Fields

    if len(fields) != searchFields {
        return fmt.Errorf("unexpected help field count %d", len(fields))
    }

    path := ".paper.view.f" + num(fields[0].Handle)

    for _, event := range []string{"<ButtonPress-1>", "<ButtonRelease-1>"} {
        call("event", "generate", path, event, "-x", insideX, "-y", insideY)
        call("update")
    }

    call(path, "insert", "end", "Desktop")
    call("event", "generate", path, "<KeyPress-Return>")
    call("update")

    if err := w.dispatchClientInput(); err != nil {
        return err
    }

    if w.guest.Modal() {
        return fmt.Errorf("Return did not activate the Search dialog's default button")
    }

    return w.requireControlText("Search results (3) - Desktop")
}
