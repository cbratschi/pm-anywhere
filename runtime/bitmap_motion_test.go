package pm

import (
    "image"
    "testing"
)

// TestSurfaceBitmapMotion checks WM_MOUSEMOVE across a retained bitmap,
// its registered parent and the exposed client of a manually built frame.
func TestSurfaceBitmapMotion(t *testing.T) {
    const (
        firstProc = 0 // All three guest windows share one procedure.
        edge      = 8 // Inset of the pane and again of its image window, in PM pels.
        side      = apiSurfaceExtent
        paneSize  = side - 2 * edge
        pixels    = paneSize - 2 * edge
        inset     = edge / 2 // An exposed point in each of the three windows.
    )

    m := newCallbackMachine(t, nil)
    m.process.mainSuspended = true
    m.manualFrame = true
    m.imports = []boundImport{{flatExport: &flatExport{name: "GuestWindow", call: (*Machine).winDefWindowProc}}}
    client := m.clientHWND
    m.sizes[client] = pair{side, side}
    m.procs[client] = trapAddress(firstProc)
    pane := routingChild(m, client, pair{edge, edge}, pair{paneSize, paneSize})
    bitmap := routingChild(m, pane, pair{edge, edge}, pair{pixels, pixels})
    m.children[pair{client, fidClient}] = pane
    m.owners[bitmap] = pane
    m.bandTarget = bitmap
    m.Drawing = &Drawing{
        Image: image.NewRGBA(image.Rect(0, 0, pixels, pixels)),
        X:     2 * edge,
        Y:     2 * edge,
        W:     pixels,
        H:     pixels,
    }

    if !m.TracksImagePointer() || m.documentPane() != pane {
        t.Fatal("manual frame did not expose its image and parent pane")
    }

    for _, step := range []struct {
        window int
        offset int
    }{
        {bitmap, 2 * edge},
        {pane, edge},
        {client, 0},
        {bitmap, 2 * edge},
    } {
        x := step.offset + inset
        y := side - 1 - x

        if _, err := m.MovePointer(x, y); err != nil || m.hotWindow != step.window ||
            m.localPointer(step.window) != inset | inset << wordBits {
            t.Fatalf(
                "motion at (%d,%d) reached %#x, want %#x at (%d,%d): %v",
                x,
                y,
                m.hotWindow,
                step.window,
                inset,
                inset,
                err,
            )
        }
    }
}
