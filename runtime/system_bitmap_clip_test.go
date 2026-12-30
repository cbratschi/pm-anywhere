package pm

import (
    "bytes"
    "image"
    "image/draw"
    "testing"
)

// checkArrowFragments compares the projected control with one complete
// vector rendered before the same device-pixel mask. The odd offset makes
// rounding errors at a fractional scale visible.
func checkArrowFragments(t *testing.T, marks []Mark, glyph Mark, shown []image.Rectangle) {
    t.Helper()

    const (
        offsetX    = 5 // Child offset in the parent client.
        offsetY    = 3
        fractional = logicalDPI * 3 / 2
        retina     = fractional * 2
    )

    view := ClientView{
        Width:  offsetX + comboCell,
        Height: offsetY + comboCell,
        Marks:  offsetMarks(nil, marks, offsetX, offsetY),
    }
    glyph.X += offsetX
    glyph.Y += offsetY

    for _, dpi := range []int{logicalDPI, fractional, retina} {
        actual := view.ControlLayer(dpi)

        if actual == nil {
            t.Fatalf("clipped glyph lost its vector at %d dpi", dpi)
        }

        full := image.NewRGBA(actual.Rect)
        want := image.NewRGBA(actual.Rect)

        glyph.paintArrow(full, dpi)

        for _, area := range shown {
            dest := image.Rect(
                textPixel(area.Min.X + offsetX, dpi),
                textPixel(area.Min.Y + offsetY, dpi),
                textPixel(area.Max.X + offsetX, dpi),
                textPixel(area.Max.Y + offsetY, dpi),
            )

            draw.Draw(want, dest, full, dest.Min, draw.Src)
        }

        if !bytes.Equal(actual.Pix, want.Pix) {
            t.Fatalf("clipping changed visible pixels at %d dpi for %+v", dpi, marks)
        }
    }
}

// TestBitmapComboClipRegion verifies empty and disjoint GpiSetClipRegion
// masks through WinDrawBitmap. Subsequent raster reads and WinFillRect
// must respect the exact same exposed areas as the vector painter.
func TestBitmapComboClipRegion(t *testing.T) {
    const (
        noParts     = 0 // An empty HRGN.
        origin      = 0 // Align POINTL to the client origin.
        center      = comboCell / 2
        gapHalf     = 1 // Exclude two central columns through the arrow.
        leftEnd     = center - gapHalf
        rightStart  = center + gapHalf
        sourceRects = rasterPage + pointBytes
        fillBounds  = sourceRects + 2 * rectBytes
    )

    m := newAPIMachine(t)
    m.workerFrame = false
    target := routingChild(m, m.clientHWND, pair{}, pair{comboCell, comboCell})
    ps := callOrdinal(t, m, "PMWIN.757", target)
    bitmap := callOrdinal(t, m, "PMWIN.760", hwndDesktop, sbmpComboDown)
    empty := callOrdinal(t, m, "PMGPI.370", ps, noParts, nullPointer)

    m.words(rasterPage, origin, origin)

    if ps == nullHandle || bitmap == nullHandle ||
        callOrdinal(t, m, "PMGPI.516", ps, empty, nullPointer) != regionEmpty ||
        windowBitmapDraw(t, m, ps, bitmap, nullPointer, rasterPage, flagsInvert) != pmTrue ||
        len(m.marks[target]) != 0 {
        t.Fatal("an empty clip retained part of an arrow")
    }

    visible := []image.Rectangle{
        image.Rect(origin, origin, leftEnd, comboCell),
        image.Rect(rightStart, origin, comboCell, comboCell),
    }

    for index, part := range visible {
        m.putGPIRect(sourceRects + index * rectBytes, part)
    }

    region := callOrdinal(t, m, "PMGPI.370", ps, len(visible), sourceRects)
    cell := image.Rect(origin, origin, comboCell, comboCell)
    paper := m.controlFace()

    m.rectMark(target, origin, origin, comboCell, comboCell, paper)

    if callOrdinal(t, m, "PMGPI.516", ps, region, nullPointer) != regionComplex ||
        windowBitmapDraw(t, m, ps, bitmap, nullPointer, rasterPage, flagsInvert) != pmTrue ||
        callOrdinal(t, m, "PMGPI.371", bitmap) != pmTrue {
        t.Fatal("failed to draw the exposed sides of the glyph")
    }

    glyph := systemArrow(center, center, true, false, false)
    glyph.RGB = pmColor(clrWhite)

    checkArrowFragments(t, m.marks[target][1:], glyph, visible)

    pixels := m.windowPixels(target, cell)

    for x := range comboCell {
        want := paper

        if x >= glyph.X && x < glyph.X + glyph.W && (x < leftEnd || x >= rightStart) {
            want = glyph.RGB
        }

        if m.markColor(target, x, comboCell - glyph.Y - 1) != want ||
            packedRGB(pixels.At(x, glyph.Y)) != want {
            t.Fatalf("raster read changed the retained arrow at x=%d", x)
        }
    }

    m.putGPIRect(fillBounds, cell)

    if callOrdinal(t, m, "PMWIN.743", ps, fillBounds, clrBlack) != pmTrue {
        t.Fatal("clipped background fill failed")
    }

    for _, mark := range m.marks[target] {
        if mark.arrow != noArrow {
            t.Fatal("an overwritten arrow fragment survived WinFillRect")
        }
    }
}

// TestBitmapComboSource compares a negative destination with cropping
// the matching half of the source first. Both leave the same triangle tip.
func TestBitmapComboSource(t *testing.T) {
    const (
        origin      = 0 // The cell begins at the client origin.
        center      = comboCell / 2
        destination = rasterPage + rectBytes
    )

    cell := image.Rect(origin, origin, comboCell, comboCell)
    cases := []struct {
        crop image.Rectangle
        to   image.Point
    }{
        {image.Rectangle{}, image.Pt(-center, origin)},
        {image.Rectangle{}, image.Pt(origin, center)},
        {image.Rect(center, origin, comboCell, comboCell), image.Pt(origin, origin)},
        {image.Rect(origin, origin, comboCell, center), image.Pt(origin, center)},
    }

    for _, tc := range cases {
        m := newRasterMachine(t, comboCell, comboCell)
        m.workerFrame = false
        target := m.clientHWND
        bitmap := callOrdinal(t, m, "PMWIN.760", hwndDesktop, sbmpComboDown)
        source := nullPointer
        offset := tc.to.Sub(tc.crop.Min)
        glyph := systemArrow(center + offset.X, center - offset.Y, true, false, false)

        if !tc.crop.Empty() {
            source = rasterPage

            m.putGPIRect(source, tc.crop)
        }

        m.words(destination, tc.to.X, tc.to.Y)

        if windowBitmapDraw(t, m, target, bitmap, source, destination, surfaceNormal) != pmTrue ||
            callOrdinal(t, m, "PMGPI.371", bitmap) != pmTrue {
            t.Fatal("clipped system bitmap failed")
        }

        checkArrowFragments(t, m.marks[target], glyph, []image.Rectangle{cell})

        m.putGPIRect(rasterPage, cell)

        if callOrdinal(t, m, "PMWIN.743", target, rasterPage, clrWhite) != pmTrue ||
            len(m.marks[target]) != 1 || m.marks[target][0].arrow != noArrow {
            t.Fatal("partially off-screen arrow outlived a complete repaint")
        }
    }
}

// TestBitmapComboStretch draws a wider cell, a taller one and a
// proportionally enlarged one. A RECTL scales the full triangle before
// display scaling. GPI reads must observe the same logical image.
func TestBitmapComboStretch(t *testing.T) {
    const (
        opaqueAlpha      = 0xff // Each ink pel in the one-bit mask is fully covered.
        transparentAlpha = 0    // A blank source pel leaves the destination unchanged.
        origin           = 0    // Use the full destination client.
        center           = comboCell / 2
        unit             = 1 // An unchanged bitmap dimension.
        doubled          = 2
        fractional       = logicalDPI * 3 / 2
        retina           = fractional * 2
    )

    for _, zoom := range []pair{{doubled, unit}, {unit, doubled}, {doubled, doubled}} {
        width, height := comboCell * zoom[0], comboCell * zoom[1]
        m := newRasterMachine(t, width, height)
        m.workerFrame = false
        h := m.clientHWND
        ps := callOrdinal(t, m, "PMWIN.757", h)
        id := callOrdinal(t, m, "PMWIN.760", hwndDesktop, sbmpComboDown)
        client := image.Rect(origin, origin, width, height)

        m.putGPIRect(rasterPage, client)

        if ps == nullHandle ||
            callOrdinal(t, m, "PMGPI.592", ps, noColorOptions, directRGB) != pmTrue ||
            windowBitmapDraw(t, m, ps, id, nullPointer, rasterPage, surfaceStretch) != pmTrue ||
            callOrdinal(t, m, "PMGPI.371", id) != pmTrue {
            t.Fatal("stretched system bitmap failed")
        }

        view := ClientView{Width: width, Height: height, Marks: m.marks[h]}
        glyph := systemArrow(center, center, true, false, false)
        path := controlPath{rgb: glyph.RGB, points: glyph.Triangle()}

        for i := range path.points {
            path.points[i].X *= zoom[0]
            path.points[i].Y *= zoom[1]
        }

        for _, dpi := range []int{fractional, retina} {
            actual := view.ControlLayer(dpi)

            if actual == nil {
                t.Fatalf("stretch %v lost the triangle at %d dpi", zoom, dpi)
            }

            expected := image.NewRGBA(actual.Rect)

            path.paint(expected, dpi)

            if !bytes.Equal(expected.Pix, actual.Pix) {
                t.Fatalf("stretch %v changed the triangle at %d dpi", zoom, dpi)
            }
        }

        //DBM_STRETCH replicates the one-bit source pels at integral scales
        original := systemBitmapGlyph(comboDown)
        logical := view.ControlLayer(logicalDPI)
        pixels := m.windowPixels(h, client)

        if logical == nil {
            t.Fatal("lost the logical bitmap mask")
        }

        for y := range height {
            for x := range width {
                ink := packedRGB(original.At(x / zoom[0], y / zoom[1])) == pmColor(clrBlack)
                alpha := logical.RGBAAt(x, y).A

                if ink && alpha != opaqueAlpha || !ink && alpha != transparentAlpha {
                    t.Fatalf("stretch %v mixed the one-bit source at (%d,%d)", zoom, x, y)
                }

                m.words(rasterPage, x, height - y - 1)

                if callOrdinal(t, m, "PMGPI.476", ps, rasterPage) != packedRGB(pixels.At(x, y)) {
                    t.Fatalf("stretch %v read back differently at (%d,%d)", zoom, x, y)
                }
            }
        }

        if callOrdinal(t, m, "PMWIN.848", ps) != pmTrue {
            t.Fatal("could not release the window PS")
        }
    }
}

// TestBitmapComboDamage exercises a nested child's WinBeginPaint clip
// through the actual PM entry points. The fallback adapters accept only
// plain geometry and must not resurrect ink beyond the damaged strip.
func TestBitmapComboDamage(t *testing.T) {
    const (
        inset       = 2 // Child margin in each parent.
        origin      = 0 // POINTL at the client origin.
        parentSide  = comboCell + 2 * inset
        center      = comboCell / 2
        bandWidth   = 1 // A single pel through the middle of the ink.
        transparent = 0 // No mark may alter this destination pel.
    )

    m := newAPIMachine(t)
    m.workerFrame = false
    m.manualFrame = true
    pane := routingChild(m, m.clientHWND, pair{inset, inset}, pair{parentSide, parentSide})
    child := routingChild(m, pane, pair{inset, inset}, pair{comboCell, comboCell})
    source := callOrdinal(t, m, "PMWIN.760", hwndDesktop, sbmpComboDown)
    damage := image.Rect(center, origin, center + bandWidth, comboCell)

    m.putGPIRect(rasterPage, damage)

    if callOrdinal(t, m, "PMWIN.765", child, rasterPage, pmFalse) != pmTrue {
        t.Fatal("could not invalidate the narrow strip")
    }

    ps := callOrdinal(t, m, "PMWIN.703", child, nullHandle, rasterPage)

    if ps == nullHandle || m.gpiRect(rasterPage) != damage {
        t.Fatal("lost the paint region")
    }

    m.words(rasterPage, origin, origin)

    if windowBitmapDraw(t, m, ps, source, nullPointer, rasterPage, surfaceNormal) != pmTrue ||
        callOrdinal(t, m, "PMWIN.738", ps) != pmTrue ||
        callOrdinal(t, m, "PMGPI.371", source) != pmTrue {
        t.Fatal("could not finish the partial paint")
    }

    view := ClientView{Width: comboCell, Height: comboCell, Marks: m.marks[child]}
    layer := view.ControlLayer(logicalDPI)

    if layer == nil || layer.RGBAAt(center, center).A == transparent ||
        layer.RGBAAt(center - bandWidth, center).A != transparent {
        t.Fatal("the shared painter lost the WinBeginPaint clip")
    }

    marks := view.ControlMarks()

    if len(marks) == 0 {
        t.Fatal("clipping erased the whole fallback glyph")
    }

    for _, mark := range marks {
        bounds := image.Rect(mark.X, mark.Y, mark.X + mark.W, mark.Y + mark.H)

        if !bounds.In(damage) || !mark.clip.Empty() {
            t.Fatal("fallback geometry escaped the WinBeginPaint clip")
        }
    }
}

// TestBitmapComboSampling compares nonintegral magnification and
// compression with the ordinary WinDrawBitmap sampler. Each retained
// fragment must keep the sampling phase of the original source.
func TestBitmapComboSampling(t *testing.T) {
    const (
        origin      = 0  // Align the bitmap and client origins.
        side        = 13 // A prime dimension avoids whole-source replication.
        reduced     = 5  // Fewer destination pels than source columns.
        inset       = 2  // Crop through the ink on two sides.
        destination = rasterPage + rectBytes
        transparent = 0 // A pel outside the logical ink mask.
    )

    full := image.Rect(origin, origin, comboCell, comboCell)
    crop := image.Rect(inset, origin, comboCell, comboCell - inset)
    m := newRasterMachine(t, side, side)
    m.workerFrame = false
    target := m.clientHWND
    bitmap := callOrdinal(t, m, "PMWIN.760", hwndDesktop, sbmpComboDown)
    source := m.bitmaps[bitmap]

    if source == nil {
        t.Fatal("missing arrow bitmap")
    }

    for _, area := range []image.Rectangle{full, crop} {
        for _, width := range []int{reduced, side} {
            dest := image.Rect(origin, origin, width, side)
            expected := image.NewRGBA(dest)

            copyBitmapPart(expected, dest, source, bitmapRows(area, comboCell), dest)
            m.putGPIRect(rasterPage, area)
            m.putGPIRect(destination, dest)

            before := len(m.marks[target])

            if windowBitmapDraw(t, m, target, bitmap, rasterPage, destination, surfaceStretch) != pmTrue {
                t.Fatal("could not draw the resized source")
            }

            view := ClientView{Width: width, Height: side, Marks: m.marks[target][before:]}
            layer := view.ControlLayer(logicalDPI)

            for y := range side {
                for x := range width {
                    want := packedRGB(expected.At(x, y)) == pmColor(clrBlack)
                    got := layer != nil && layer.RGBAAt(x, y).A != transparent

                    if got != want {
                        t.Fatalf("area %v width %d differs at (%d,%d)", area, width, x, y)
                    }
                }
            }
        }
    }
}
