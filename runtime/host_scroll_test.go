package pm

import (
    "bytes"
    "testing"
)

// TestHostScrollbar compares high-density PM pixels and follows the same
// captured arrow, wheel, page and thumb gestures as a live PM list.
func TestHostScrollbar(t *testing.T) {
    const (
        height    = 160            // Logical PM viewport height.
        dpi       = logicalDPI * 3 // A 150% Retina surface.
        x         = ChoiceBarWidth / 2
        bottom    = height - 1 // Final row of the down arrow.
        visible   = 0.25       // One quarter of the document is visible.
        page      = height / 2 // Shaft below the topmost thumb.
        wheelRows = 3          // A conventional three-detent event.
    )

    var bar HostScrollbar

    initial := bar.Update("warp4", 0, visible, height, dpi, "open", x, bottom)
    view := ChoiceViewport{
        Total:   wordMask,
        Visible: (wordMask + 1) / 4,
        Height:  height,
    }

    reference, _, _ := newPresentation().ChoiceBar(view, dpi, "open", x, bottom)

    if initial.Image == nil || !bytes.Equal(initial.Image.Pix, reference.Pix) {
        t.Fatal("host and list scrollbar pixels differ")
    }

    down := bar.Update("warp4", 0, visible, height, dpi, "press", x, bottom)
    held := bar.Update("warp4", 0, visible, height, dpi, "repeat", x, bottom)
    release := bar.Update("warp4", 0, visible, height, dpi, "release", x, bottom)

    if down.Lines != 1 || held.Lines != 1 || down.Delay != scrollInitialDelay || held.Delay != scrollRepeatDelay ||
        release.Delay != noScrollRepeat || bar.drag != nil || bytes.Equal(initial.Image.Pix, down.Image.Pix) {
        t.Fatal("host arrow or repeat lifetime changed")
    }

    if wheel := bar.Update("ecs", 0, visible, height, dpi, "wheel", wheelRows, 0); wheel.Lines != wheelRows {
        t.Fatal("wheel lost its signed row count")
    }

    if shaft := bar.Update("warp4", 0, visible, height, dpi, "press", x, page); shaft.Pages != 1 {
        t.Fatal("the shaft did not request a complete page")
    }

    rows := scrollbar{last: view.Total - view.Visible, visible: view.Visible, total: view.Total}
    thumb := rows.layout(0, ChoiceBarWidth, height, svCyVScrollArrow, false)

    bar.Update("warp4", 0, visible, height, dpi, "press", x, thumb.top + thumb.length / 2)

    moved := bar.Update("warp4", 0, visible, height, dpi, "drag", x, height)

    if moved.Position == nil || *moved.Position != float64(rows.last) / wordMask {
        t.Fatal("drag did not reach the final viewport")
    }

    disabled := bar.Update("warp4", 0, 1, height, dpi, "wheel", wheelRows, 0)

    if disabled.Image == nil || disabled.Lines != 0 || bar.drag != nil {
        t.Fatal("a short document lost the disabled bar or retained capture")
    }
}
