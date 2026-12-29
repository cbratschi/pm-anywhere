package desktop

import (
    "bytes"
    "fmt"
    "image/jpeg"
    "os"
    "strings"

    "pmanywhere/program"
    pm "pmanywhere/runtime"
)

// checkThumbnailWindow starts the optional dialog and its sibling libraries
// with the same directory and samples as the local command-line launcher.
func checkThumbnailWindow() error {
    const (
        archive   = "../../apps/fbrowser.zip"
        member    = "FBTHUMB.EXE"
        directory = "PHOTOS"
    )

    for _, name := range []string{archive, "../../apps/JULIA.BMP", "../../apps/SPIRAL.BMP"} {
        if _, err := os.Stat(name); os.IsNotExist(err) {
            return nil
        }
    }

    packed, err := program.ReadFile(archive)

    if err != nil {
        return err
    }

    name, data, err := program.Decode(archive, packed, member)

    if err != nil {
        return err
    }

    inputs, err := program.ArchiveInputs(packed, member)

    if err != nil {
        return err
    }

    m, err := pm.NewWithDirectory(name, data, "C:\\" + directory, inputs.Libraries, inputs.Directory)

    if err != nil {
        return err
    }

    defer m.Close()

    inputs.Times.Apply(m.Drive)

    for _, name := range []string{"JULIA.BMP", "SPIRAL.BMP"} {
        if _, err := program.ImportInto(m.Drive, "../../apps/" + name, directory); err != nil {
            return err
        }
    }

    return checkPMWindow(m, (*window).checkThumbnailOutput)
}

// checkThumbnailOutput uses actual pointer events for the nested settings
// dialog and verifies the guest files after the worker returns.
func (w *window) checkThumbnailOutput() error {
    for _, caption := range []string{"Image settings...", "Ok", "Proceed"} {
        x, y, ok := w.samplePoint(caption)

        if !ok {
            return fmt.Errorf("missing %s in %s", caption, w.guest.Title())
        }

        if err := w.clickClient(x, y); err != nil {
            return err
        }
    }

    picture, err := w.guest.Drive.CopyFile("C:\\PHOTOS\\index.jpg")

    if err != nil {
        return err
    }

    if _, err := jpeg.Decode(bytes.NewReader(picture)); err != nil {
        return err
    }

    html, err := w.guest.Drive.CopyFile("C:\\PHOTOS\\index.html")

    if err != nil {
        return err
    }

    if !bytes.Contains(html, []byte("href=\"JULIA.BMP\"")) || !bytes.Contains(html, []byte("href=\"SPIRAL.BMP\"")) {
        return fmt.Errorf("thumbnail index does not link both sample images")
    }

    return w.checkMultilineScroll()
}

// checkMultilineScroll follows the status log to the final insertion,
// presses the upper arrow and returns to the bottom with a wheel event.
func (w *window) checkMultilineScroll() error {
    const (
        arrowInset = 4      // Logical pels inside the upper arrow.
        down       = "-120" // One native mouse-wheel notch.
        axes       = 2      // The guest requests MLS_VSCROLL and MLS_HSCROLL.
    )

    view := w.guest.Canvas()
    log := view.Fields[len(view.Fields) - 1]

    if len(view.ScrollControls) != axes || log.Viewport == nil || log.Viewport.TopRow <= 0 {
        return fmt.Errorf("multiline log has no final scroll position")
    }

    bar := view.ScrollControls[0]
    field := ".paper.view.f" + num(log.Handle)
    initial := call(field, "index", "@0,0")

    if err := w.clickClient(bar.X + bar.W / 2, bar.Y + arrowInset); err != nil {
        return err
    }

    if moved := call(field, "index", "@0,0"); moved == initial {
        return fmt.Errorf("upper arrow left the editor at %s", initial)
    }

    call("set", "::pending", "")
    call("event", "generate", field, "<MouseWheel>", "-delta", down)
    call("update")

    event := strings.Fields(call("nextEvent"))

    if len(event) == 0 || event[0] != "scroll" {
        return fmt.Errorf("missing wheel event on the MLE, got %v", event)
    }

    if err := w.dispatch(event); err != nil {
        return err
    }

    w.refresh()
    call("update")

    if end := call(field, "index", "@0,0"); end != initial {
        return fmt.Errorf("wheel ended at %s, expected %s", end, initial)
    }

    return nil
}
