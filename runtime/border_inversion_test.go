package pm

import (
    "image"
    "slices"
    "testing"
)

// TestBorderInversion checks two destination colors on the same edge.
// Releasing capture has no effect on either the GPI query or rendered pixels.
func TestBorderInversion(t *testing.T) {
    const (
        extent = apiSurfaceExtent
        split  = extent / 2
        edge   = 2 // PM pels.
        inset  = 4
        left   = 0x215372
        right  = 0x420fc4
        sides  = 4
    )

    m := newRasterMachine(t, extent, extent)
    h := m.clientHWND
    bounds := m.clientRect(h).Inset(inset)
    request := params{h, rasterPage, edge, edge, clrWhite, clrBlack, dbDestInvert}

    m.rectMark(h, 0, 0, split, extent, left)
    m.rectMark(h, split, 0, extent, extent, right)
    m.putGPIRect(rasterPage, bounds)

    retained := slices.Clone(m.marks[h])

    if m.winDrawBorder(request) != pmTrue {
        t.Fatal("draw without capture failed")
    }

    m.winSetCapture(params{hwndDesktop, h})
    m.winSetCapture(params{hwndDesktop, nullHandle})

    view := m.Canvas()

    if view == nil || len(view.Outline) != sides {
        t.Fatal("releasing capture erased a guest-drawn border")
    }

    screen := image.NewRGBA(m.clientRect(h))

    view.PaintAtDPI(screen, logicalDPI)

    for _, x := range []int{bounds.Min.X, split - 1, split, bounds.Max.X - 1} {
        want := left ^ rgbMask

        if x >= split {
            want = right ^ rgbMask
        }

        if m.markColor(h, x, inset) != want ||
            packedRGB(screen.RGBAAt(x, extent - inset - 1)) != want {
            t.Fatalf("wrong destination inversion at column %d", x)
        }
    }

    if m.winDrawBorder(request) != pmTrue || len(m.Canvas().Outline) != 0 ||
        !slices.Equal(m.marks[h], retained) || m.markColor(h, split, inset) != right {
        t.Fatal("a second DB_DESTINVERT failed to restore the original paint")
    }
}

// TestBorderPaintOrder checks clipping, overlap, interior filling and
// overwriting an existing inverse with a later opaque GPI operation.
func TestBorderPaintOrder(t *testing.T) {
    const (
        extent    = apiSurfaceExtent
        center    = extent / 2
        thickness = 3 // PM pels on either side.
        paper     = 0x3a7282
        fill      = 0x187763
    )

    m := newRasterMachine(t, extent, extent)
    h := m.clientHWND
    bounds := m.clientRect(h)
    clip := image.Rect(0, 0, center, extent)
    horizontal := params{h, rasterPage, 0, thickness, clrWhite, clrBlack, dbDestInvert}
    solid := params{h, rasterPage, 0, 0, clrWhite, clrBlack, dbDestInvert | dbInterior}

    m.rectMark(h, 0, 0, extent, extent, paper)
    m.putGPIRect(rasterPage, bounds)

    if m.beginPaintClip(h, h, []image.Rectangle{clip}) == nullHandle ||
        m.winDrawBorder(horizontal) != pmTrue || !m.endPaintClip(h) {
        t.Fatal("clipped horizontal border failed")
    }

    if m.markColor(h, 0, 0) != paper ^ rgbMask || m.markColor(h, center, 0) != paper ||
        m.markColor(h, 0, center) != paper {
        t.Fatal("the selected clip or zero-width vertical side was ignored")
    }

    m.winDrawBorder(solid)

    if m.markColor(h, 0, 0) != paper || m.markColor(h, center, 0) != paper ^ rgbMask {
        t.Fatal("the intersection was inverted twice instead of restored")
    }

    m.rectMark(h, 0, 0, extent, thickness, fill)

    if m.markColor(h, center, 0) != fill || m.markColor(h, center, center) != paper ^ rgbMask {
        t.Fatal("a later opaque fill did not replace just its destination")
    }

    m.clearPaintSurface(h)

    if m.inversions.count != 0 || len(m.inversions.windows) != 0 {
        t.Fatal("complete repaint retained an earlier inversion")
    }

    //overlapping opposite sides must draw the covered rectangle only once
    narrow := image.Rect(0, 0, thickness + 1, extent)

    if !slices.Equal(borderParts(narrow, thickness, thickness), []image.Rectangle{narrow}) {
        t.Fatal("a narrow rectangle was split into overlapping sides")
    }
}

// TestFileBrowserSelectionRelease follows three real drag motions. The
// guest releases capture before removing its final inverted rectangle.
func TestFileBrowserSelectionRelease(t *testing.T) {
    const (
        width    = 740 // Logical client size shared by the directory tests.
        height   = 408
        anchorX  = 164 // Empty space to the right of the test filename.
        anchorY  = 30
        above    = 10
        blank    = 111
        pastIcon = -29
        inside   = 44
        sides    = 4
    )

    for _, release := range []int{inside, pastIcon} {
        m := loadTest(t, "fbrowser.zip", "FBROWSER.EXE", "C:\\")

        if _, err := m.Drive.Put("NOTES.TXT", []byte("some text")); err != nil {
            t.Fatal(err)
        }

        if err := m.Run(); err != nil {
            t.Fatal(err)
        }

        if err := m.Resize(width, height); err != nil {
            t.Fatal(err)
        }

        row := browserLine(t, m, "NOTES.TXT")
        x, y := row.X + anchorX, row.Y + anchorY
        top := row.Y - above
        edge := image.Pt(x - 1, row.Y)

        if _, err := m.MovePointer(x, y); err != nil {
            t.Fatal(err)
        }

        //the right edge lies over a blank region outside the file details
        atEdge := func(mark Mark) bool {
            return edge.In(image.Rect(mark.X, mark.Y, mark.X + mark.W, mark.Y + mark.H))
        }
        before := m.Browser()
        previous := slices.DeleteFunc(before.Marks, func(mark Mark) bool { return !atEdge(mark) })

        if err := m.BeginDrag(x, y, noModifiers); err != nil {
            t.Fatal(err)
        }

        for _, offset := range []int{blank, pastIcon, inside} {
            if err := m.DragTo(row.X + offset, top, false); err != nil {
                t.Fatal(err)
            }

            if outline := m.Browser().Outline; len(outline) != sides || !slices.ContainsFunc(outline, atEdge) {
                t.Fatalf("moving to %d left a missing or stale selection edge", offset)
            }
        }

        if err := m.DragTo(row.X + release, top, true); err != nil {
            t.Fatal(err)
        }

        after := m.Browser()
        current := slices.DeleteFunc(after.Marks, func(mark Mark) bool { return !atEdge(mark) })

        if m.capture != nullHandle || len(after.Outline) != 0 || !slices.Equal(previous, current) {
            t.Fatalf("release at %d retained an inverted edge", release)
        }

        if release != inside {
            continue
        }

        if !slices.Contains(after.Status, "1 file/9 bytes selected") {
            t.Fatal("the last real motion lost the guest selection", after.Status)
        }

        if _, err := m.MovePointer(x, y); err != nil {
            t.Fatal(err)
        }

        if err := m.ClickWithModifiers(x, y, noModifiers); err != nil {
            t.Fatal(err)
        }

        if blank := m.Browser(); !slices.Equal(blank.Status, before.Status) ||
            !slices.Equal(blank.Icons, before.Icons) || len(blank.Outline) != 0 {
            t.Fatal("a stationary click in empty space did not clear the selection", blank.Status)
        }
    }
}
