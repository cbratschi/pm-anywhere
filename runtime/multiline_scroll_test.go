package pm

import (
    "image"
    "strings"
    "testing"
)

// multilineScrollFixture creates a proportionally spaced editor with more
// text than fits on either axis. Suspend the owner to inspect WM_CONTROL.
func multilineScrollFixture(t *testing.T) (*Machine, int) {
    t.Helper()

    const (
        line   = "Élan and a sufficiently long line for horizontal scrolling\r\n"
        lines  = 32                   // Several pages in the small guest client.
        extent = apiSurfaceExtent * 2 // Both arrows and a movable thumb must fit.
    )

    m, h := multilineFixture(t, strings.Repeat(line, lines))
    m.sizes[m.clientHWND] = pair{extent, extent}
    m.sizes[h] = m.sizes[m.clientHWND]
    m.process.mainSuspended = true

    m.setWindowStyle(h, mlsScrollbars, mlsScrollbars)

    return m, h
}

// TestMultilineScroll checks that the visible host area excludes the PM
// strips and that an arrow, a held repeat and a wheel retain selection.
func TestMultilineScroll(t *testing.T) {
    const (
        axes       = 2 // One horizontal and one vertical strip.
        inset      = 3 // Logical pels inside an enabled arrow.
        first      = 1 // Keep a short backward selection on the first line.
        last       = 4
        fractional = logicalDPI * 3 / 2 // 150 percent UI scale.
        retina     = logicalDPI * 2
    )

    m, h := multilineScrollFixture(t)

    m.send(h, mlmSetSel, last, first)

    view := m.Canvas()
    field := view.Fields[0]
    page := field.Viewport

    if page == nil || page.Width + systemValue(svCxVScroll) != field.W ||
        page.Height + systemValue(svCyHScroll) != field.H || len(view.ScrollControls) != axes {
        t.Fatal("missing PM scroll strips on an MLE", field, view.ScrollControls)
    }

    for _, dpi := range []int{logicalDPI, fractional, retina} {
        layers := view.ScrollImages(dpi)

        if len(layers) != axes {
            t.Fatalf("found %d MLE scroll layers at %d dpi", len(layers), dpi)
        }

        for index, layer := range layers {
            strip := view.ScrollControls[index]
            want := image.Pt(strip.W * dpi / logicalDPI, strip.H * dpi / logicalDPI)

            if layer.Image.Bounds().Size() != want {
                t.Fatalf("MLE strip has physical size %v, want %v", layer.Image.Bounds().Size(), want)
            }
        }
    }

    vertical := view.ScrollControls[0]
    x, y := vertical.X + vertical.W / 2, vertical.Y + vertical.H - inset

    if err := m.BeginDrag(x, y, noModifiers); err != nil {
        t.Fatal(err)
    }

    moved := m.Canvas().Fields[0]
    row, _, _ := strings.Cut(field.Text, "\n")
    line := len([]rune(row)) + 1

    if moved.Viewport.First != line || m.send(h, mlmQueryFirstChar, 0, 0) != line + 1 ||
        m.Canvas().ScrollDelay != scrollInitialDelay {
        t.Fatal("vertical scroll lost the PM CRLF offset or repeat timer", moved.Viewport)
    }

    if err := m.RepeatScroll(); err != nil {
        t.Fatal(err)
    }

    if m.Canvas().Fields[0].Viewport.First != line * 2 || m.Canvas().ScrollDelay != scrollRepeatDelay {
        t.Fatal("held arrow did not advance one more row")
    }

    if err := m.DragTo(x, y, true); err != nil {
        t.Fatal(err)
    }

    if m.thumbDrag != nil || m.Canvas().ScrollDelay != noScrollRepeat {
        t.Fatal("release retained the captured MLE strip")
    }

    if err := m.Scroll(false, false); err != nil {
        t.Fatal(err)
    }

    if err := m.ScrollAxis(true, false, true); err != nil {
        t.Fatal(err)
    }

    moved = m.Canvas().Fields[0]

    if moved.Viewport.First != line || moved.Viewport.Left <= 0 ||
        moved.Anchor != last || moved.Cursor != first || moved.Text != field.Text {
        t.Fatal("wheel changed text, selection or the other axis", moved)
    }

    for _, code := range []int{mlnVScroll, mlnHScroll} {
        found := false

        for _, msg := range queuedEvents(m.queue) {
            if msg[0] == m.clientHWND && msg[1] == wmControl &&
                msg[2] == m.controls[h].ID | code << wordBits && msg[3] == h {
                found = true
            }
        }

        if !found {
            t.Fatalf("missing MLE scroll notification %d in %v", code, m.queue)
        }
    }
}

// TestMultilineScrollTrack captures each thumb independently on the same
// editor. A wrapped field has no horizontal travel. A covered field keeps
// neither its host editing surface nor a floating scrollbar.
func TestMultilineScrollTrack(t *testing.T) {
    m, h := multilineScrollFixture(t)

    for _, horizontal := range []bool{false, true} {
        target := m.wheelBar(horizontal)
        box, bar := target.bounds, target.bar
        x, y := box.X + box.W / 2, box.Y + bar.top + bar.length / 2

        if horizontal {
            x, y = box.X + bar.top + bar.length / 2, box.Y + box.H / 2
        }

        if err := m.BeginDrag(x, y, noModifiers); err != nil {
            t.Fatal(err)
        }

        if m.thumbDrag == nil || m.thumbDrag.message != target.message || m.thumbDrag.code != scrollTrack {
            t.Fatal("incorrect captured axis", target, m.thumbDrag)
        }

        if err := m.DragTo(box.X + box.W, box.Y + box.H, true); err != nil {
            t.Fatal(err)
        }

        if got := m.wheelBar(horizontal).bar.position; got != bar.last || got <= 0 {
            t.Fatalf("thumb ended at %d, wanted %d", got, bar.last)
        }
    }

    m.send(h, mlmSetWrap, pmTrue, 0)

    view := m.Canvas()
    field := view.Fields[0]

    if !field.Wrap || field.Viewport.Left != 0 || m.wheelBar(true).handle != nullHandle ||
        len(m.entries[h].rows.starts) <= strings.Count(field.Text, "\n") + 1 {
        t.Fatal("word wrapping retained horizontal travel or lost wrapped rows")
    }

    view.coverFrame(image.Rect(field.X, field.Y, field.X + field.W, field.Y + field.H))

    if len(view.Fields) != 0 || len(view.ScrollControls) != 0 || len(view.ScrollImages(logicalDPI)) != 0 {
        t.Fatal("a covered MLE left an active editor or scrollbar")
    }
}

// TestMultilineDisableUndo checks the MLS_DISABLEUNDO style independently
// of whether the entry is being edited by the guest or a host overlay.
func TestMultilineDisableUndo(t *testing.T) {
    m, h := multilineFixture(t, "before")

    m.setWindowStyle(h, mlsDisableUndo, mlsDisableUndo)
    m.putText(rasterPage, "after", page)
    m.send(h, mlmSetSel, 0, mleTextEnd)
    m.send(h, mlmInsert, rasterPage, 0)

    if m.entries[h].text != "after" || m.send(h, mlmQueryUndo, 0, 0) != pmFalse ||
        m.send(h, mlmUndo, 0, 0) != pmFalse {
        t.Fatal("MLS_DISABLEUNDO retained an edit snapshot")
    }
}
