package pm

import (
    "image"
    "math"
)

// HostScrollbarHeight returns the logical PM height that leaves room for
// both arrows, the minimum thumb and at least one pel of travel.
func HostScrollbarHeight() int {
    const (
        ends   = 2 // One arrow at each end of the vertical track.
        travel = 1 // Smallest positive thumb movement in PM pels.
    )

    return ends * (systemValue(svCyVScrollArrow) + shaftInset) + ChoiceBarWidth + travel
}

// HostScrollbar retains capture for a single host-owned vertical bar.
// Its zero value is ready to use without creating a guest or a PM window.
type HostScrollbar struct {
    drag *scrollDrag
}

// HostScrollFrame contains the device image and next repeat delay in
// milliseconds. The owner moves by lines, by pages or to a thumb fraction.
// Keeping those operations separate lets the owner handle wrapped lines.
type HostScrollFrame struct {
    Image        *image.RGBA
    Delay        int
    Lines, Pages int
    Position     *float64
}

// Update uses the shared PM list scrollbar for a host viewport expressed
// as fractions of its full document. Height and coordinates are PM pels.
// A wheel action supplies signed lines in x. Invalid dimensions or fractions
// release capture and return an empty frame.
func (b *HostScrollbar) Update(
    theme string,
    first, last float64,
    height, dpi int,
    action string,
    x, y int,
) HostScrollFrame {
    const (
        previousPage = -1 // Signed page steps relative to the first visible line.
        nextPage     = 1
        extent       = wordMask // Full unsigned SBM_SETTHUMBSIZE range.
        handle       = 1        // A permanent bar stays visible on a short document.
    )

    if !(first >= 0 && first <= last && last <= 1) {
        b.drag = nil

        return HostScrollFrame{}
    }

    view := ChoiceViewport{
        First:      int(math.Round(first * extent)),
        Visible:    max(1, int(math.Round((last - first) * extent))),
        Total:      extent,
        Height:     height,
        ListHandle: handle,
    }

    view.First = min(view.First, extent - view.Visible)

    p := Presentation{ecs: theme == "ecs", choiceDrag: b.drag}
    layer, next, delay := p.ChoiceBar(view, dpi, action, x, y)
    frame := HostScrollFrame{Image: layer, Delay: delay}

    b.drag = p.choiceDrag

    if next == view.First || layer == nil {
        return frame
    }

    switch action {
        case "wheel":
            frame.Lines = x

        case "drag", "release":
            position := float64(next) / extent
            frame.Position = &position

        case "press", "repeat":
            switch b.drag.code {
                case scrollLineUp, scrollLineDown:
                    frame.Lines = next - view.First

                case scrollPageUp, scrollPageDown:
                    if next < view.First {
                        frame.Pages = previousPage
                    } else {
                        frame.Pages = nextPage
                    }
            }
    }

    return frame
}
