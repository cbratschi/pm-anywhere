package pm

import (
    "image"
    "image/draw"
    "testing"
)

// TestGpiEraseWindow intersects the live child exclusion, update region,
// application region and inclusive field. A PS borrowed before the callback
// stays with its owner even while another dialog is active.
func TestGpiEraseWindow(t *testing.T) {
    const (
        rect      = bitmapTestPoints
        field     = rect + rectBytes
        oneRegion = 1        // A single rectangle for GpiCreateRegion.
        invert    = 12       // FM_INVERT must not change the reset operation.
        reset     = 0xbbeeff // Deliberately different from the pen and paper.
    )

    m := newAPIMachine(t)
    m.workerFrame = false
    window, child := m.clientHWND, m.next()
    hole := image.Rect(9, 12, 15, 16)
    damage := image.Rect(4, 3, 30, 20)
    clip := image.Rect(2, 9, 18, 25)
    pageField := image.Rect(1, 8, 16, 18)
    expected := image.Rect(4, 9, 17, 19) // Inclusive upper field limits.

    m.sizes[child] = pair{hole.Dx(), hole.Dy()}
    m.origins[child] = pair{hole.Min.X, hole.Min.Y}
    m.parents[child] = window
    m.values[pair{child, qwlStyle}] = wsVisible
    m.values[pair{window, qwlStyle}] = wsVisible | wsClipChildren
    m.windows.colors = map[int]int{sysClrWindow: reset}

    m.colorMark(window, 0, 0, apiSurfaceExtent, apiSurfaceExtent, bitmapTestBlue, false)
    m.putGPIRect(rect, damage)

    if callOrdinal(t, m, "PMWIN.765", window, rect, pmFalse) != pmTrue {
        t.Fatal("failed to mark a partial update")
    }

    h := callOrdinal(t, m, "PMWIN.703", window, nullHandle, nullPointer)

    m.putGPIRect(rect, clip)
    m.putGPIRect(field, pageField)

    region := callOrdinal(t, m, "PMGPI.370", h, oneRegion, rect)

    if h == nullHandle || region == nullHandle ||
        callOrdinal(t, m, "PMGPI.516", h, region) != regionRectangle ||
        callOrdinal(t, m, "PMGPI.526", h, field) != pmTrue {
        t.Fatal("failed to install the application clip")
    }

    //the micro PS permits explicit erase but ignores retained controls
    if m.space(h).options & microSpace == 0 ||
        callOrdinal(t, m, "PMGPI.521", h, eraseControl, drawControlOn) != pmTrue ||
        callOrdinal(t, m, "PMGPI.446", h, eraseControl) != drawControlOff {
        t.Fatal("a micro PS accepted erase-before-replay")
    }

    m.gpiSetBackColor(params{h, clrGreen})
    m.gpiSetColor(params{h, clrRed})
    m.gpiSetMix(params{h, invert})
    m.gpiSetDrawControl(params{h, displayControl, drawControlOff})
    m.gpiSetDrawControl(params{h, boundaryControl, drawControlOn})
    m.gpiMove(params{h, rect})

    ps := m.spaces[h]
    controls, position := ps.controls, m.positions[h]
    bounds := image.Rect(6, 2, 9, 4)
    owner := m.Presentation

    ps.boundary = bounds

    m.pushFrame()

    if callOrdinal(t, m, "PMGPI.389", h) != pmTrue || m.Presentation == owner {
        t.Fatal("erase lost its original target or activated the wrong frame")
    }

    if ps.controls != controls || ps.boundary != bounds || owner.positions[h] != position ||
        owner.inks[h] != clrRed || owner.values[pair{h, psBackColor}] != clrGreen ||
        owner.values[pair{h, psMix}] != invert {
        t.Fatal("erase changed draw controls, bounds or current attributes")
    }

    for y := range apiSurfaceExtent {
        for x := range apiSurfaceExtent {
            point := image.Pt(x, y)
            want := bitmapTestBlue

            if point.In(expected) && !point.In(hole) {
                want = reset
            }

            if got := owner.markColor(window, x, y); got != want {
                t.Fatalf("erase at %v got %#x, want %#x", point, got, want)
            }
        }
    }

    if callOrdinal(t, m, "PMWIN.738", h) != pmTrue {
        t.Fatal("erase damaged the paint bracket")
    }

    checkGPIError(t, m, callOrdinal(t, m, "PMGPI.389", h), pmFalse, pmerrInvHPS)
}

// TestGpiEraseBitmap covers RGB zero, a loaded index zero, and a mono
// bitmap's nearest black or white reset color. The selected bitmap sets
// the device extent even when the PS page is larger.
func TestGpiEraseBitmap(t *testing.T) {
    const (
        first   = clrBackground
        entries = 1 // Change only logical index zero.
        pale    = 0xeeeeee
        dark    = 0x333333
        loaded  = 0x102030
        white   = 0xffffff
    )

    m := newAPIMachine(t)
    h, bitmap := bitmapTestSpace(t, m, bitmapBGR)
    mono, monoBitmap := bitmapTestSpace(t, m, bitmapMono)
    tests := []struct {
        h, id, format, color, want int
    }{
        {h, bitmap, defaultColorTable, bitmapTestBlack, white},
        {h, bitmap, directRGB, bitmapTestBlack, bitmapTestBlack},
        {h, bitmap, paletteRGB, loaded, loaded},
        {mono, monoBitmap, paletteRGB, pale, white},
        {mono, monoBitmap, paletteRGB, dark, bitmapTestBlack},
    }

    for _, test := range tests {
        options := params{test.h, resetColors, test.format}

        if test.format == paletteRGB {
            m.words(bitmapTestPoints, test.color)

            options = params{test.h, resetColors, test.format, first, entries, bitmapTestPoints}
        }

        if m.gpiCreateLogColorTable(options) != pmTrue ||
            callOrdinal(t, m, "PMGPI.389", test.h) != pmTrue {
            t.Fatalf("erase failed on logical table %d", test.format)
        }

        for y := range bitmapTestHeight {
            for x := range bitmapTestWidth {
                if got := packedRGB(m.bitmaps[test.id].At(x, y)); got != test.want {
                    t.Fatalf("color %#x at (%d,%d) got %#x, want %#x", test.color, x, y, got, test.want)
                }
            }
        }
    }
}

// TestGpiEraseBitmapClip keeps the untouched pels and palette of an
// indexed bitmap with a nonzero storage origin. Pointer plane copies
// must reflect the same damage without mutating published artwork.
func TestGpiEraseBitmapClip(t *testing.T) {
    const (
        clipCount  = 1             // Replace the first two pels of the bottom scan line.
        firstIndex = clrBackground // White in the PM palette.
        otherIndex = clrRed
    )

    m := newAPIMachine(t)
    h, id := bitmapTestSpace(t, m, bitmapVGA)
    palette := m.bitmaps[id].(*image.Paletted).Palette
    device := image.Rect(0, 0, bitmapTestWidth, bitmapTestHeight)
    storage := device.Add(image.Pt(11, 17))
    bitmap := image.NewPaletted(storage, palette)
    clip := image.Rect(0, 0, 2, 1)
    art := image.NewRGBA(device)
    red := image.NewUniform(rasterColor(bitmapTestRed))

    draw.Draw(art, device, red, image.Point{}, draw.Src)
    draw.Draw(bitmap, storage, red, image.Point{}, draw.Src)

    m.bitmaps[id] = bitmap

    m.paintIconPlane(id, device, IconRun{artwork: art, Source: device})
    m.putGPIRect(bitmapTestPoints, clip)

    region := m.gpiCreateRegion(params{h, clipCount, bitmapTestPoints})

    if m.gpiSetClipRegion(params{h, region}) != regionRectangle || m.gpiErase(params{h}) != pmTrue {
        t.Fatal("failed to clear a partial memory surface")
    }

    plane, found := m.planes[id]

    if !found || m.bitmaps[id] != bitmap {
        t.Fatal("a clipped erase discarded the palette or pointer plane")
    }

    visible := m.Image.PointerIcon(plane)

    if visible == nil {
        t.Fatal("the surviving pointer plane is not drawable")
    }

    for y := range bitmapTestHeight {
        for x := range bitmapTestWidth {
            index := byte(otherIndex)

            if image.Pt(x, y).In(clip) {
                index = firstIndex
            }

            row := bitmapTestHeight - 1 - y
            got := bitmap.ColorIndexAt(storage.Min.X + x, storage.Min.Y + row)

            if got != index || visible.At(x, row) != palette[index] ||
                art.RGBAAt(x, row) != rasterColor(bitmapTestRed) {
                t.Fatalf("wrong indexed or pointer pel at (%d,%d)", x, y)
            }
        }
    }

    if m.gpiSetClipRegion(params{h, nullHandle}) != regionRectangle || m.gpiErase(params{h}) != pmTrue {
        t.Fatal("failed to clear a complete memory device")
    }

    if _, found := m.planes[id]; found {
        t.Fatal("a complete erase left stale pointer artwork")
    }
}

// TestGpiEraseRaster verifies the worker's actual surface and empty clips.
// An erase neither advances the pen nor forces an invisible update.
func TestGpiEraseRaster(t *testing.T) {
    const (
        rect      = bitmapTestPoints
        oneRegion = 1 // Half-open clipping rectangle.
    )

    m := newAPIMachine(t)
    h := m.clientHWND
    dst := m.surface.image
    area := image.Rect(1, 3, 8, 7)
    paper := rasterColor(bitmapTestBlue)
    reset := rasterColor(pmColor(clrWhite))

    draw.Draw(dst, dst.Rect, image.NewUniform(paper), image.Point{}, draw.Src)
    m.putGPIRect(rect, area)

    clip := m.gpiCreateRegion(params{h, oneRegion, rect})

    if m.gpiSetClipRegion(params{h, clip}) != regionRectangle ||
        callOrdinal(t, m, "PMGPI.389", h) != pmTrue || !m.surface.dirty {
        t.Fatal("missing worker update")
    }

    for y := range apiSurfaceExtent {
        for x := range apiSurfaceExtent {
            want := paper

            if image.Pt(x, y).In(area) {
                want = reset
            }

            if got := dst.RGBAAt(x, apiSurfaceExtent - y - 1); got != want {
                t.Fatalf("worker at (%d,%d) got %v, want %v", x, y, got, want)
            }
        }
    }

    m.surface.dirty = false

    m.putGPIRect(rect, area.Add(image.Pt(apiSurfaceExtent, apiSurfaceExtent)))

    if m.gpiIntersectClipRectangle(params{h, rect}) != regionEmpty ||
        callOrdinal(t, m, "PMGPI.389", h) != pmTrue || m.surface.dirty {
        t.Fatal("an empty clip changed the device")
    }
}

// TestGpiEraseOwnerDraw checks that the icon buffer inside a container
// retains the owner's coordinates. Crossing the edge of the icon must
// leave the surrounding window and the worker frame unchanged.
func TestGpiEraseOwnerDraw(t *testing.T) {
    const oneRegion = 1 // One strip crossing the edge of the icon.

    m := newAPIMachine(t)
    size := pair{apiSurfaceExtent, apiSurfaceExtent}
    child := routingChild(m, m.clientHWND, pair{}, size)
    target := image.NewRGBA(image.Rect(11, 4, 17, 10))
    clip := image.Rect(9, 56, 13, 63)
    h := m.winGetPS(params{child})

    m.containers = map[int]*containerView{child: {target: target}}

    draw.Draw(target, target.Rect, image.Black, image.Point{}, draw.Src)
    m.putGPIRect(bitmapTestPoints, clip)

    region := m.gpiCreateRegion(params{h, oneRegion, bitmapTestPoints})

    if h == nullHandle || m.gpiSetClipRegion(params{h, region}) != regionRectangle ||
        m.gpiErase(params{h}) != pmTrue || m.surface.dirty || len(m.marks[child]) != 0 {
        t.Fatal("an owner draw escaped its target")
    }

    for y := target.Rect.Min.Y; y < target.Rect.Max.Y; y++ {
        for x := target.Rect.Min.X; x < target.Rect.Max.X; x++ {
            white := packedRGB(target.At(x, y)) == pmColor(clrWhite)

            if white != image.Pt(x, size[1] - 1 - y).In(clip) {
                t.Fatalf("incorrect owner-drawn pel at (%d,%d)", x, y)
            }
        }
    }
}

// TestGpiEraseSegments keeps erasure immediate during capture. The draw
// control must clear just once before a successful replay, so a second
// segment cannot erase the first. A missing start must not clear anything.
func TestGpiEraseSegments(t *testing.T) {
    const (
        flags   = associateDevice | longFormat | pagePixels
        first   = 12 // Each ID also supplies the x and y origin of its retained square.
        last    = 18
        missing = 91
        side    = 4 // Two disjoint squares in device pels.
        white   = 0xffffff
    )

    m := newAPIMachine(t)
    m.workerFrame = false
    window := m.clientHWND
    dc := callOrdinal(t, m, "PMWIN.794", window)
    h := callOrdinal(t, m, "PMGPI.369", pmAnchor, dc, nullPointer, flags)

    if dc == nullHandle || h == nullHandle || m.gpiSetDrawingMode(params{h, retainOnly}) != pmTrue {
        t.Fatal("could not create a retained PS")
    }

    for _, origin := range []int{first, last} {
        m.words(rasterPage, origin, origin, origin + side, origin + side)
        m.gpiSetColor(params{h, clrRed})

        if m.gpiOpenSegment(params{h, origin}) != pmTrue ||
            m.gpiMove(params{h, rasterPage}) != pmTrue ||
            m.gpiBox(params{h, drawFill, rasterPage + pointBytes}) != pmTrue {
            t.Fatal("failed to open a retained box")
        }

        orders := m.pictureBudget.orders

        if m.gpiErase(params{h}) != pmTrue || m.pictureBudget.orders != orders ||
            m.gpiCloseSegment(params{h}) != pmTrue {
            t.Fatal("erase modified an open segment")
        }
    }

    m.colorMark(window, 0, 0, apiSurfaceExtent, apiSurfaceExtent, bitmapTestBlue, false)

    if callOrdinal(t, m, "PMGPI.380", h) != pmTrue || m.markColor(window, 0, 0) != bitmapTestBlue ||
        m.markColor(window, first, first) != bitmapTestRed {
        t.Fatal("retained replay unexpectedly cleared the background")
    }

    m.gpiSetDrawControl(params{h, eraseControl, drawControlOn})

    if m.gpiDrawFrom(params{h, missing, last}) != pmFalse ||
        m.gpiDrawSegment(params{h, missing}) != pmFalse ||
        m.markColor(window, 0, 0) != bitmapTestBlue {
        t.Fatal("failed replay erased earlier work")
    }

    for _, op := range []string{"PMGPI.380", "PMGPI.382", "PMGPI.383"} {
        m.colorMark(window, 0, 0, apiSurfaceExtent, apiSurfaceExtent, bitmapTestBlue, false)

        if callOrdinal(t, m, op, h, first, last) != pmTrue || m.markColor(window, 0, 0) != white ||
            m.markColor(window, first, first) != bitmapTestRed {
            t.Fatal(op, "did not erase exactly once before the first box")
        }

        want := bitmapTestRed

        if op == "PMGPI.383" {
            want = white
        }

        if got := m.markColor(window, last, last); got != want {
            t.Fatalf("%s second box got %#x, want %#x", op, got, want)
        }
    }

    m.gpiSetDrawControl(params{h, displayControl, drawControlOff})

    if m.gpiDrawChain(params{h}) != pmTrue || m.markColor(window, first, first) != white {
        t.Fatal("suppressing display also suppressed the implicit erase")
    }

    if view := m.Canvas(); view == nil || len(view.Marks) == 0 {
        t.Fatal("a blank frame after an erase was never published")
    }
}

// TestGpiEraseErrors preserves selected resources when a caller supplies
// an invalid handle, an open path or a space without a drawable device.
func TestGpiEraseErrors(t *testing.T) {
    m := newAPIMachine(t)
    h, id := bitmapTestSpace(t, m, bitmapBGR)
    dc := m.gpiQueryDevice(params{h})

    checkGPIError(t, m, m.gpiErase(params{nullHandle}), pmFalse, pmerrInvHPS)

    if m.gpiBeginPath(params{h, pathIdentifier}) != pmTrue {
        t.Fatal("failed to open a path")
    }

    checkGPIError(t, m, m.gpiErase(params{h}), pmFalse, pmerrInPath)

    if m.gpiEndPath(params{h}) != pmTrue || m.gpiSetBitmap(params{h, nullHandle}) != id {
        t.Fatal("failed erase modified the path or selected bitmap")
    }

    checkGPIError(t, m, m.gpiErase(params{h}), pmFalse, pmerrNoBitmapSelected)

    if m.devCloseDC(params{dc}) != rcOK {
        t.Fatal("failed to detach the memory device")
    }

    checkGPIError(t, m, m.gpiErase(params{h}), pmFalse, pmerrPSNotAssociated)
}

// TestGpiEraseMetafile replays one clipped erase between untouched pels.
// A reset recorded with display off must still reach the target.
func TestGpiEraseMetafile(t *testing.T) {
    const (
        flags     = longFormat | pagePixels | associateDevice
        oneRegion = 1 // Half-open rectangle, including a one-pel edge.
        noOptions = 0 // Use the original view and current caller state.
    )

    m := newAPIMachine(t)
    dc := m.devOpenDC(params{pmAnchor, metafileDevice})
    h := m.gpiCreatePS(params{pmAnchor, dc, nullPointer, flags})
    area := image.Rect(2, 4, 12, 5)

    m.putGPIRect(bitmapTestPoints, area)

    clip := m.gpiCreateRegion(params{h, oneRegion, bitmapTestPoints})

    if m.gpiSetClipRegion(params{h, clip}) != regionRectangle ||
        m.gpiSetDrawControl(params{h, displayControl, drawControlOff}) != pmTrue ||
        m.gpiErase(params{h}) != pmTrue {
        t.Fatal("failed to record erase")
    }

    file := m.devCloseDC(params{dc})

    if file == deviceError || m.gpiPlayMetaFile(params{m.clientHWND, file, noOptions}) != pmTrue {
        t.Fatalf("could not replay erase, PM error %#x", m.takePMError(false))
    }

    for y := range apiSurfaceExtent {
        for x := range apiSurfaceExtent {
            drawn := m.surface.image.RGBAAt(x, apiSurfaceExtent - y - 1) == rasterColor(pmColor(clrWhite))

            if image.Pt(x, y).In(area) != drawn {
                t.Fatalf("metafile erase incorrect at (%d,%d)", x, y)
            }
        }
    }
}

// TestGpiErasePublishedBitmap checks the same partial erase against an
// already published client, child and dialog bitmap. The previous host
// snapshot must remain immutable and the untouched rows must survive.
func TestGpiErasePublishedBitmap(t *testing.T) {
    const (
        inset     = 3 // Offset of the child, independent of the local erase.
        side      = 8 // Deliberately larger than the damaged rectangle.
        oneRegion = 1 // Rectangular application clip.
    )

    cases := []struct {
        child, dialog bool
    }{
        {},
        {child: true},
        {child: true, dialog: true},
    }

    for _, test := range cases {
        m := newAPIMachine(t)
        m.workerFrame = false
        window := m.clientHWND
        bounds := image.Rect(0, 0, side, side)
        clip := image.Rect(2, 1, 5, 4)

        if test.child {
            m.manualFrame = true
            window = routingChild(m, window, pair{inset, inset}, pair{side, side})
        }

        if test.dialog {
            m.modal = &modalDialog{}
        }

        id := m.next()
        src := image.NewRGBA(bounds)
        ink, reset := rasterColor(bitmapTestRed), rasterColor(pmColor(clrWhite))
        h := m.winGetPS(params{window})

        draw.Draw(src, bounds, image.NewUniform(ink), image.Point{}, draw.Src)

        m.bitmaps[id] = src

        m.words(rasterPage, 0, 0)

        if h == nullHandle ||
            windowBitmapDraw(t, m, h, id, nullPointer, rasterPage, surfaceNormal) != pmTrue {
            t.Fatal("could not paint the bitmap", test)
        }

        before := m.DisplayDrawing()

        if test.dialog {
            before = m.modal.pictures[window]
        }

        m.putGPIRect(rasterPage, clip)

        region := m.gpiCreateRegion(params{h, oneRegion, rasterPage})

        if before == nil || m.gpiSetClipRegion(params{h, region}) != regionRectangle ||
            m.gpiErase(params{h}) != pmTrue {
            t.Fatal("could not erase over a published image", test)
        }

        m.words(rasterPage, clip.Min.X, clip.Min.Y)

        if got := callOrdinal(t, m, "PMGPI.476", h, rasterPage); got != clrBackground {
            t.Fatalf("GpiQueryPel after the erase got %d, want CLR_BACKGROUND in %+v", got, test)
        }

        m.words(rasterPage, 0, 0)

        if m.gpiSetClipRegion(params{h, nullHandle}) != regionRectangle ||
            callOrdinal(t, m, "PMGPI.476", h, rasterPage) != clrRed {
            t.Fatal("the unmodified corner disappeared from GpiQueryPel", test)
        }

        after := m.DisplayDrawing()

        if test.dialog {
            after = m.modal.pictures[window]
        }

        if after == nil || before.Image == after.Image || before.X != after.X || before.Y != after.Y {
            t.Fatal("erase failed to publish a fresh image in place", test)
        }

        for y := range side {
            for x := range side {
                want := ink

                if image.Pt(x, y).In(clip) {
                    want = reset
                }

                row := side - 1 - y

                if after.Image.At(x, row) != want || before.Image.At(x, row) != ink ||
                    src.At(x, row) != ink {
                    t.Fatalf("incorrect erase at (%d,%d) in %+v", x, y, test)
                }
            }
        }
    }
}

// TestGpiEraseBudget rejects a disjoint erase when only one mark remains.
// A full erase can reuse the marks it removes from this window.
func TestGpiEraseBudget(t *testing.T) {
    const room = 1 // Fewer available marks than the two disjoint strips.

    m := newAPIMachine(t)
    m.workerFrame = false
    window := m.clientHWND
    h := m.winGetPS(params{window})
    id := m.next()
    bounds := m.clientRect(window)
    parts := []image.Rectangle{image.Rect(0, 0, 10, 4), image.Rect(0, 9, 10, 12)}

    m.recordMark(window, bounds, bitmapTestRed, false)
    m.replaceRegion(id, parts)

    m.markCount = maxSessionMarks - room

    if m.gpiSetClipRegion(params{h, id}) != regionComplex {
        t.Fatal("could not install both strips")
    }

    checkGPIError(t, m, m.gpiErase(params{h}), pmFalse, pmerrResourceDepletion)

    if m.markColor(window, 0, 0) != bitmapTestRed || m.markCount != maxSessionMarks - room {
        t.Fatal("rejected erase left a partial update")
    }

    m.markCount = maxSessionMarks

    if m.gpiSetClipRegion(params{h, nullHandle}) != regionRectangle ||
        m.gpiErase(params{h}) != pmTrue || m.markCount != maxSessionMarks ||
        m.markColor(window, 0, 0) != pmColor(clrWhite) {
        t.Fatal("full erase failed to release the old stroke before allocating its replacement")
    }
}

// TestGpiEraseFirstPaint starts with a single clipped operation and no
// other retained drawing. Both adapters must receive the reset rectangle.
func TestGpiEraseFirstPaint(t *testing.T) {
    const (
        oneRegion = 1   // A single visible clip band.
        oneMark   = 1   // No strokes other than the first erase.
        scaledDPI = 144 // Same GPI rectangle displayed at 150 percent.
        entries   = 1   // A selected palette overrides the direct RGB table.
        color     = 0x1a5c7b
    )

    m := newAPIMachine(t)
    m.workerFrame = false
    h := m.winGetPS(params{m.clientHWND})
    area := image.Rect(4, 3, 10, 11)

    m.putGPIRect(bitmapTestPoints, area)
    m.words(bitmapTestOut, color)

    clip := m.gpiCreateRegion(params{h, oneRegion, bitmapTestPoints})
    palette := m.gpiCreatePalette(params{pmAnchor, noColorOptions, paletteRGB, entries, bitmapTestOut})

    if palette == nullHandle || m.gpiSetClipRegion(params{h, clip}) != regionRectangle ||
        m.gpiCreateLogColorTable(params{h, resetColors, directRGB}) != pmTrue ||
        m.gpiSelectPalette(params{h, palette}) != nullHandle || m.gpiErase(params{h}) != pmTrue {
        t.Fatal("failed to erase the application clip with the selected palette")
    }

    view := m.Canvas()

    if view == nil || len(view.Marks) != oneMark || view.Marks[0].RGB != color ||
        view.Marks[0].visibleBounds() != bitmapRows(area, apiSurfaceExtent) {
        t.Fatal("a clipped first erase was lost from the shared client snapshot")
    }

    cases := []struct {
        dpi  int
        want image.Rectangle
    }{
        {logicalDPI, image.Rect(4, 53, 10, 61)},
        {scaledDPI, image.Rect(6, 80, 15, 92)},
    }

    for _, test := range cases {
        full := image.NewRGBA(view.deviceClient(test.dpi))

        view.PaintAtDPI(full, test.dpi)

        for y := range full.Rect.Dy() {
            for x := range full.Rect.Dx() {
                filled := packedRGB(full.RGBAAt(x, y)) == color

                if filled != image.Pt(x, y).In(test.want) {
                    t.Fatalf("incorrect client pel at (%d,%d) for %d DPI", x, y, test.dpi)
                }
            }
        }
    }
}
