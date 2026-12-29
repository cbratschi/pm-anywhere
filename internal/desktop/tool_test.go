package desktop

import (
    "fmt"
    "strings"
)

// checkToolWindow exercises the two painted client origins, unpressed
// motion over a spin control and an accepted caption move at native DPI.
func (w *window) checkToolWindow() error {
    const (
        view   = ".pmTool.view"
        spinX  = 88 // First coordinate spin control in Selection Info, in PM pels.
        spinY  = 74
        shiftX = 26 // Caption drag in PM pels, away from the lower edge.
        shiftY = -22
        move   = `
set ::pending {}
set x [winfo rootx .pmTool]
set y [winfo rooty .pmTool]
toolOffset $x $y
moveTool [expr {$x+[px %d]}] [expr {$y+[px %d]}]
commitToolMove
`
    )

    tool := w.guest.FloatingWindow()

    if tool == nil {
        return fmt.Errorf("missing modeless frame for native motion")
    }

    session := nativeSession{documentWindow: documentWindow{window: w}}
    drawing := w.guest.DisplayDrawing()
    focus := call("focus")
    left := number(call("winfo", "rootx", view)) - number(call("winfo", "rootx", ".paper.view"))
    top := number(call("winfo", "rooty", view)) - number(call("winfo", "rooty", ".paper.view"))

    if left != pixels(tool.Left, w.dpi) || top != pixels(tool.Top, w.dpi) {
        return fmt.Errorf("tool client at (%d,%d), requested (%d,%d) PM pels", left, top, tool.Left, tool.Top)
    }

    call("set", "::pending", "")
    call(
        "event",
        "generate",
        view,
        "<Motion>",
        "-x",
        num(pixels(spinX, w.dpi)),
        "-y",
        num(pixels(spinY, w.dpi)),
    )

    event := strings.Fields(call("nextEvent", "0"))

    if len(event) == 0 || event[0] != "toolPointer" {
        return fmt.Errorf("missing native tool motion, got %v", event)
    }

    if _, _, err := session.step(event, noSession, noSessionSlots); err != nil {
        return err
    }

    if w.guest.SystemCursor() != "default" || call(view, "cget", "-cursor") != "arrow" ||
        w.guest.DisplayDrawing() != drawing || call("focus") != focus {
        return fmt.Errorf("hover changed focus, image or cursor over the spin control")
    }

    if _, err := evalScript(fmt.Sprintf(move, shiftX, shiftY)); err != nil {
        return err
    }

    event = strings.Fields(call("nextEvent", "0"))

    if len(event) == 0 || event[0] != "toolPlace" {
        return fmt.Errorf("missing committed tool position, got %v", event)
    }

    if err := w.dispatch(event); err != nil {
        return err
    }

    geometry := call("wm", "geometry", ".pmTool")

    w.refresh()
    call("update")

    moved := w.guest.FloatingWindow()

    if moved == nil || moved.Left != tool.Left + shiftX || moved.Top != tool.Top + shiftY ||
        call("wm", "geometry", ".pmTool") != geometry || w.guest.DisplayDrawing() != drawing {
        return fmt.Errorf("repaint changed the committed tool position or selection")
    }

    return nil
}
