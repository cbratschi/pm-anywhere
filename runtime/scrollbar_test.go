package pm

import (
    "bytes"
    "image"
    "testing"
)

// TestScrollMessages verifies signed SHORT input, a clamped slider and
// the packing of both thumb units. Controls without a proportional thumb
// retain a fixed slider size.
func TestScrollMessages(t *testing.T) {
    const (
        h                = 77 // Test control handle.
        width            = 14 // Logical PM pels.
        height           = 160
        negativePosition = 0xfffc     // Signed -4.
        signedRange      = 0x0078fff6 // Signed -10 through 120.
        first            = 0          // SBM_SETSCROLLBAR substitutes zero for negative first bounds.
        last             = 120
        rangeResult      = first | last << wordBits
        visible          = 20 // Visible application units within the document.
        total            = 150
        thumbSize        = visible | total << wordBits
    )

    m := &Machine{Presentation: newPresentation()}
    m.frameFlags = fcfVertScroll
    m.children[pair{m.frameHWND, fidVertScroll}] = h
    m.sizes[h] = pair{width, height}
    m.scrollbars[h] = scrollbar{}

    if m.send(h, sbmSetScrollbar, negativePosition, signedRange) != pmTrue ||
        m.send(h, sbmQueryPos, unusedParam, unusedParam) != first ||
        m.send(h, sbmQueryRange, unusedParam, unusedParam) != rangeResult {
        t.Fatal("negative scroll position and lower bound were not clamped")
    }

    if fixed := m.frameBar(); fixed.length == 0 || fixed.length != fixed.arrow {
        t.Fatal("missing fixed-size slider", fixed)
    }

    if m.send(h, sbmSetThumbSize, thumbSize, unusedParam) != pmTrue {
        t.Fatal("proportional thumb rejected")
    }

    bar := m.frameBar()

    if bar.first != first || bar.last != last || bar.position != first ||
        bar.visible != visible || bar.total != total ||
        bar.length != bar.track * visible / total {
        t.Fatal("invalid scroll units", bar)
    }
}

// TestSubclassedScrollBar distinguishes a PMApp control using the system
// range from a custom-painted level meter with its own click procedure.
func TestSubclassedScrollBar(t *testing.T) {
    const (
        controlID  = 122     // Horizontal scrollbar in the PM Controls sample.
        subclass   = 0x10000 // Stand-in guest procedure, never invoked by the layout check.
        width      = 176     // Sample track width in PM pixels.
        height     = 16      // Sample track height in PM pixels.
        first      = 0       // Lower end of the inclusive sample range.
        last       = 100     // Upper end of the inclusive sample range.
        page       = 10      // Overshoot the final position by one page.
        emptyParam = 0       // SBM_SETPOS does not read MPARAM2.
    )

    m := &Machine{Presentation: newPresentation()}
    h := m.next()
    item := dialogItem{Handle: h, ID: controlID, Class: wcScrollbar, Style: wsVisible}
    m.children[pair{m.clientHWND, controlID}] = h
    m.parents[h] = m.clientHWND
    m.sizes[h] = pair{width, height}
    m.procs[h] = subclass
    m.scrollbars[h] = scrollbar{}

    if m.dialogBar(item).handle != nullHandle {
        t.Fatal("intercepted input on a custom scrollbar without a PM range")
    }

    m.send(h, sbmSetScrollbar, first, first | last << wordBits)
    m.send(h, sbmSetPos, last + page, emptyParam)

    if bar := m.dialogBar(item); bar.handle != h || bar.message != wmHScroll || bar.bar.position != last {
        t.Fatal("standard scrollbar lost its range or orientation", bar)
    }

    m.marks[h] = []Mark{{W: width, H: height}}

    if m.dialogBar(item).handle != nullHandle {
        t.Fatal("replaced the guest's own level meter")
    }
}

// TestScrollFrame uses the client size of the eCS reference. It checks the
// inactive shaft, both arrows, page clicks, slider capture and clipped text.
func TestScrollFrame(t *testing.T) {
    const (
        width       = 628
        height      = 819
        barWidth    = 14
        x           = width - barWidth / 2
        arrowCenter = 8  // Pixels from the nearest edge.
        line        = 16 // One row of SysBench results.
    )

    m := loadSysbench(t)

    confirmSysbench(t, m)

    if err := m.Resize(width, height); err != nil {
        t.Fatal(err)
    }

    bar := m.frameBar()

    if bar.left != width - barWidth || bar.width != barWidth ||
        bar.arrow != 17 || bar.length != 0 {
        t.Fatal("inactive scrollbar did not fit the reference frame", bar)
    }

    if err := m.Click(x, height - arrowCenter); err != nil || m.frameBar().position != 0 {
        t.Fatal("inactive scrollbar moved", err)
    }

    if err := m.Command(sysbenchExpandAll); err != nil {
        t.Fatal(err)
    }

    bar = m.frameBar()

    if bar.top != 18 || bar.length != 256 || bar.visible != height ||
        bar.last != 1677 || bar.total != 2496 {
        t.Fatal("incorrect expanded scroll geometry", bar)
    }

    size := pair{width, height}
    original := sysbenchPixels(t, m, size)

    for _, step := range []struct {
        y        int
        position int
    }{{
        y:        height - arrowCenter,
        position: line,
    }, {
        y:        arrowCenter,
        position: 0,
    }, {
        y:        650, // Shaft below the slider.
        position: height,
    }, {
        y:        40, // Shaft above the slider.
        position: 0,
    }} {
        if err := m.Click(x, step.y); err != nil {
            t.Fatal(err)
        }

        if got := m.frameBar().position; got != step.position {
            t.Fatalf("click at y=%d set position %d, want %d", step.y, got, step.position)
        }
    }

    if err := m.BeginDrag(x, 112, 0); err != nil {
        t.Fatal(err)
    }

    if err := m.DragTo(width + 1, 375, false); err != nil {
        t.Fatal(err)
    }

    if got := m.frameBar(); got.top != 281 || got.position != 837 {
        t.Fatal("lost the slider grab point", got)
    }

    if err := m.DragTo(width + 30, height + 20, true); err != nil {
        t.Fatal(err)
    }

    if m.thumbDrag != nil || m.frameBar().position != bar.last ||
        bytes.Equal(original, sysbenchPixels(t, m, size)) {
        t.Fatal("drag did not reach the end of the document")
    }

    if err := m.BeginDrag(x, 717, 0); err != nil {
        t.Fatal(err)
    }

    if err := m.DragTo(x, -10, true); err != nil {
        t.Fatal(err)
    }

    if !bytes.Equal(original, sysbenchPixels(t, m, size)) {
        t.Fatal("returning to the top changed results or scrollbar pixels")
    }

    if err := m.Resize(365, 157); err != nil {
        t.Fatal(err)
    }

    view := m.Canvas()

    for _, run := range view.Runs {
        if run.Left() + run.Width() > view.Width - view.ScrollWidth {
            t.Fatal("text intrudes on the scrollbar", run.Text)
        }
    }
}

// TestScrollGrip checks the actual slider pixels at consecutive positions.
// A row shared by two frames must retain its color at fractional DPI too.
func TestScrollGrip(t *testing.T) {
    const (
        width      = 14 // PM vertical frame bar width.
        margin     = 2  // Logical pixels reserved for each end bevel.
        face       = 0xcccccc
        first      = 18
        steps      = 48
        fullLength = 64 // Long enough for all six pairs of ridges.
    )

    for _, dpi := range []int{96, 108, 120, 144, 168, 192, 240, 384} {
        for _, length := range []int{width, width + 1, fullLength} {
            var previous []Mark

            bar := verticalBar{
                width:  width,
                height: first * 2 + length + steps,
                arrow:  first - 1,
                track:  length + steps,
                length: length,
            }

            for i := range steps {
                bar.top = first + i
                view := &ClientView{Width: width, Height: bar.height}

                view.drawFrameBar(bar, face)

                parts := view.scrollGrip(dpi)
                start := ((bar.top + margin) * dpi + 48) / 96
                end := ((bar.top + length - margin) * dpi + 48) / 96

                if len(parts) == 0 || length == fullLength && len(parts) != 12 ||
                    previous != nil && len(parts) != len(previous) {
                    t.Fatalf("unstable grip at %d DPI, length %d, top %d", dpi, length, bar.top)
                }

                for j, part := range parts {
                    if part.Y < start || part.Y + part.H > end || part.H < 1 ||
                        j % 2 == 0 && part.RGB != 0 || j % 2 == 1 && part.RGB != scrollHighlight {
                        t.Fatal("invalid slider band", dpi, length, part)
                    }

                    if previous != nil && part.H != previous[j].H {
                        t.Fatal("ridge changed thickness", dpi, length, part)
                    }

                    for _, old := range previous {
                        if old.Y < part.Y + part.H && part.Y < old.Y + old.H && old.RGB != part.RGB {
                            t.Fatal("ridge changed polarity", dpi, length, old, part)
                        }
                    }
                }

                previous = parts
            }
        }
    }
}

// TestScrollLayer checks that vector arrow edges have partial coverage.
// The live strip and the same area in an owner snapshot must be identical.
func TestScrollLayer(t *testing.T) {
    const (
        width     = 125 // Odd logical width exposes independent rounding errors.
        height    = 164
        strip     = 14
        arrow     = 17
        face      = 0xcccccc
        faceLevel = 0xcc
    )

    bar := verticalBar{
        scrollbar: scrollbar{first: 0, position: 1, last: 2},
        left:      width - strip,
        width:     strip,
        height:    height,
        arrow:     arrow,
        track:     height - 2 * (arrow + 1),
        top:       52,
        length:    60,
    }
    view := &ClientView{
        Width:       width,
        Height:      height,
        ScrollWidth: strip,
        scroll:      &ClientView{Width: strip, Height: height},
    }

    view.scroll.drawFrameBar(bar, face)

    for _, dpi := range []int{96, 120, 144, 168, 192} {
        layer := view.ScrollLayer(dpi)

        if layer == nil || !layer.Opaque() || view.ControlLayer(dpi) != nil {
            t.Fatal("expected an isolated opaque frame control", dpi)
        }

        px := func(n int) int {
            return (n * dpi + 48) / 96
        }
        bounds := image.Rect(px(bar.left), 0, px(width), px(height))
        picture := image.NewRGBA(image.Rect(0, 0, px(width), px(height)))

        view.PaintAtDPI(picture, dpi)

        if layer.Bounds() != bounds {
            t.Fatal("scrollbar offset or size changed", dpi, layer.Bounds(), bounds)
        }

        for y := range bounds.Dy() {
            start := picture.PixOffset(bounds.Min.X, y)

            if !bytes.Equal(
                picture.Pix[start:start + layer.Stride],
                layer.Pix[y * layer.Stride:(y + 1) * layer.Stride],
            ) {
                t.Fatal("suspended owner and client differ", dpi, y)
            }
        }

        for _, center := range []int{1 + arrow / 2, height - 2 - arrow / 2} {
            smooth := false

            for y := px(center - 2); y < px(center + 2); y++ {
                for x := px(bar.left + 4); x < px(width - 4); x++ {
                    level := layer.RGBAAt(x, y).R
                    smooth = smooth || level > 0 && level < faceLevel
                }
            }

            if dpi == logicalDPI {
                const arrowPels = 2 + 4 + 6 // Three rows in the original Warp 4 screenshot.

                black := 0

                for y := center - 1; y <= center + 1; y++ {
                    for x := bar.left + 4; x < width - 4; x++ {
                        if layer.RGBAAt(x, y) == rasterColor(pmColor(clrBlack)) {
                            black++
                        }
                    }
                }

                if smooth || black != arrowPels {
                    t.Fatalf("original arrow contains %d black pels, smoothed %t", black, smooth)
                }
            } else if !smooth {
                t.Fatal("arrow is missing its antialiased edge", dpi, center)
            }
        }
    }
}

// TestScrollCapture keeps held arrows, page repeats and thumb releases
// synchronized with the original SysBench window procedure.
func TestScrollCapture(t *testing.T) {
    const (
        width  = 640
        height = 420
        inset  = 10 // Distance from the bottom edge to the arrow center.
        line   = 16 // One SysBench result row.
    )

    m := loadSysbench(t)

    confirmSysbench(t, m)

    if err := m.Resize(width, height); err != nil {
        t.Fatal(err)
    }

    if err := m.Command(sysbenchExpandAll); err != nil {
        t.Fatal(err)
    }

    bar := m.frameBar()
    x, y := bar.left + bar.width / 2, height - inset

    if err := m.BeginDrag(x, y, 0); err != nil {
        t.Fatal(err)
    }

    held := m.frameBar()

    if held.pressed != scrollLineDown || held.delay <= 0 || held.position != line {
        t.Fatal("missing immediate line or pressed arrow", held)
    }

    if err := m.RepeatScroll(); err != nil {
        t.Fatal(err)
    }

    repeated := m.frameBar()

    if repeated.delay <= 0 || repeated.delay >= held.delay || repeated.position != 2 * line {
        t.Fatal("held arrow did not repeat", repeated)
    }

    if err := m.DragTo(-1, y, false); err != nil {
        t.Fatal(err)
    }

    if err := m.RepeatScroll(); err != nil {
        t.Fatal(err)
    }

    if away := m.frameBar(); away.delay != 0 || away.pressed != 0 || away.position != 2 * line {
        t.Fatal("arrow repeated outside the button", away)
    }

    if err := m.DragTo(x, y, false); err != nil {
        t.Fatal(err)
    }

    if err := m.RepeatScroll(); err != nil {
        t.Fatal(err)
    }

    if err := m.DragTo(x, y, true); err != nil {
        t.Fatal(err)
    }

    if err := m.RepeatScroll(); err != nil {
        t.Fatal(err)
    }

    bar = m.frameBar()

    if bar.position != 3 * line || bar.pressed != 0 || bar.delay != 0 {
        t.Fatal("stale repeat or extra click on release", bar)
    }

    y = bar.top + bar.length / 2

    if err := m.BeginDrag(x, y, 0); err != nil {
        t.Fatal(err)
    }

    if thumb := m.frameBar(); thumb.pressed != scrollTrack || thumb.delay != 0 {
        t.Fatal("thumb did not stay pressed", thumb)
    }

    if err := m.DragTo(x, y, true); err != nil {
        t.Fatal(err)
    }

    if got := m.frameBar(); got.position != bar.position || got.pressed != 0 {
        t.Fatal("stationary thumb changed the scroll position", got)
    }

    y = bar.top + bar.length + inset

    if err := m.BeginDrag(x, y, 0); err != nil {
        t.Fatal(err)
    }

    if err := m.RepeatScroll(); err != nil {
        t.Fatal(err)
    }

    if err := m.DragTo(x, y, true); err != nil {
        t.Fatal(err)
    }

    if got := m.frameBar(); got.position != bar.position + height || got.delay != 0 {
        t.Fatal("page repeat passed the original pointer", got)
    }
}
