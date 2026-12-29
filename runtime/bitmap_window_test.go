package pm

import (
    "image"
    "image/draw"
    "testing"
)

// The independent WinDrawBitmap flags select a POINTL or a RECTL.
const (
    surfaceNormal  = 0      // DBM_NORMAL
    surfaceStretch = 0x0004 // DBM_STRETCH uses a RECTL instead of POINTL.
)

// windowBitmapDraw exercises the published WinDrawBitmap argument order
// using color bitmaps for which PM ignores the two mono color arguments.
func windowBitmapDraw(t *testing.T, m *Machine, ps, bitmap, source, destination, flags int) int {
    t.Helper()

    return callOrdinal(t, m, "PMWIN.730", ps, bitmap, source, destination, clrBlack, clrWhite, flags)
}

// TestSurfaceBitmapClip checks retained output through a cached window PS.
// The two exposed bands have the same bounding box as the entire transfer.
// A label, pointer and an inverted rectangle in the middle must survive.
func TestSurfaceBitmapClip(t *testing.T) {
    const (
        extent       = apiSurfaceExtent
        stripe       = 8 // Visible pels at each edge of the device.
        noParts      = 0 // Empty HRGN.
        stripCount   = 2 // One visible stripe per side.
        strips       = rasterPage + rectBytes
        ink          = 0x123456
        white        = 0xffffff
        ropWhite     = 0xff // ROP_WHITENESS has no source or pattern.
        targetPoints = 2    // GpiBitBlt needs only the two target corners.
        labelX       = extent / 2
        labelY       = extent / 4
    )

    m := newAPIMachine(t)
    h := routingChild(m, m.clientHWND, pair{}, pair{extent, extent})
    ps := callOrdinal(t, m, "PMWIN.757", h)
    empty := callOrdinal(t, m, "PMGPI.370", ps, noParts, nullPointer)

    m.rectMark(h, 0, 0, extent, extent, ink)

    m.Labels = []TextRun{{Window: h, X: labelX, Y: labelY, Text: "X"}}
    m.icons = []IconRun{{Window: h, X: labelX, Y: labelY, W: stripe, H: stripe}}
    over := image.Rect(labelX, labelY, labelX + stripe, labelY + stripe)

    if ps == nullHandle || !m.inversions.replace(h, []image.Rectangle{over}) {
        t.Fatal("could not set up the clipped window")
    }

    m.words(rasterPage, 0, 0, extent, extent)

    before := m.paintSerial

    if callOrdinal(t, m, "PMGPI.516", ps, empty, nullPointer) != regionEmpty ||
        callOrdinal(t, m, "PMGPI.355", ps, nullHandle, targetPoints, rasterPage, ropWhite, bboOr) != pmTrue ||
        before != m.paintSerial {
        t.Fatal("a fully clipped GpiBitBlt changed the window")
    }

    m.putGPIRect(strips, image.Rect(0, 0, stripe, extent))
    m.putGPIRect(strips + rectBytes, image.Rect(extent - stripe, 0, extent, extent))

    clip := callOrdinal(t, m, "PMGPI.370", ps, stripCount, strips)

    if callOrdinal(t, m, "PMGPI.516", ps, clip, nullPointer) != regionComplex ||
        callOrdinal(t, m, "PMGPI.355", ps, nullHandle, targetPoints, rasterPage, ropWhite, bboOr) != pmTrue ||
        m.markColor(h, stripe - 1, labelY) != white || m.markColor(h, extent - stripe, labelY) != white ||
        m.markColor(h, stripe, labelY) != ink || m.markColor(h, labelX, labelY) != ink ^ rgbMask ||
        len(m.Labels) != 1 || len(m.icons) != 1 {
        t.Fatal("retaining clipped bands overwrote an excluded foreground or background")
    }
}

// TestSurfaceBitmapChild checks WinDrawBitmap from a normal application
// into a registered child. A selected clip must keep the sampling phase.
func TestSurfaceBitmapChild(t *testing.T) {
    const (
        area    = 16
        half    = area / 2
        samples = 2 // Contrasting corners of a small source.
        fuchsia = 0x930053
        blue    = 0x004097
        base    = 0x2d2d2d
    )

    m := newAPIMachine(t)
    m.workerFrame = false
    h := routingChild(m, m.clientHWND, pair{half, half}, pair{area, area})
    ps := callOrdinal(t, m, "PMWIN.757", h)
    source := m.next()
    clip := m.next()
    src := image.NewRGBA(image.Rect(0, 0, samples, samples))
    m.bitmaps[source] = src

    draw.Draw(src, src.Rect, image.NewUniform(rasterColor(fuchsia)), image.Point{}, draw.Src)
    src.SetRGBA(samples - 1, 0, rasterColor(blue))
    m.rectMark(h, 0, 0, area, area, base)
    m.replaceRegion(clip, []image.Rectangle{image.Rect(half - 1, half - 1, half + 1, half + 1)})
    m.words(rasterPage, 0, 0, area, area)

    if ps == nullHandle ||
        callOrdinal(t, m, "PMGPI.516", ps, clip, nullPointer) != regionRectangle ||
        windowBitmapDraw(t, m, ps, source, nullPointer, rasterPage, surfaceStretch) != pmTrue ||
        m.Drawing != nil || m.markColor(h, half, half) != blue ||
        m.markColor(h, half - 1, half - 1) != fuchsia || m.markColor(h, half + 1, half) != base {
        t.Fatal("WinDrawBitmap missed the clipped child or replaced the document")
    }

    view := m.Canvas()

    if view == nil {
        t.Fatal("the custom child lost its canvas")
    }

    pixels := image.NewRGBA(view.deviceClient(logicalDPI))
    x, y := half + half, apiSurfaceExtent - 1 - half - half

    view.PaintAtDPI(pixels, logicalDPI)

    if packedRGB(pixels.RGBAAt(x, y)) != blue || packedRGB(pixels.RGBAAt(x + 1, y)) != base {
        t.Fatal("client projection misplaced or stretched the clipped child")
    }
}

// denseWindowBitmap gives every destination pel a different RGB value.
// One opaque copy outgrows the per-window budget if converted to strokes.
func denseWindowBitmap(t *testing.T, m *Machine, window int) {
    t.Helper()

    const (
        extent = apiSurfaceExtent
        corner = extent - 1 // World destination includes the upper-right pel.
    )

    ps := callOrdinal(t, m, "PMWIN.757", window)
    source := m.next()
    src := image.NewRGBA(image.Rect(0, 0, extent, extent))
    m.bitmaps[source] = src

    for y := range extent {
        for x := range extent {
            src.SetRGBA(x, y, rasterColor(y * extent + x))
        }
    }

    m.words(rasterPage, 0, 0, corner, corner, 0, 0, extent, extent)

    copied := callOrdinal(t, m, "PMGPI.557", ps, source, bitmapPointCount, rasterPage, ropSourceCopy, bboIgnore)

    if ps == nullHandle || copied != pmTrue || callOrdinal(t, m, "PMWIN.848", ps) != pmTrue {
        t.Fatal("GpiWCBitBlt failed on the window PS")
    }
}

// TestSurfaceBitmapDense samples both right-hand corners of a child image.
func TestSurfaceBitmapDense(t *testing.T) {
    const (
        extent = apiSurfaceExtent
        corner = extent - 1
    )

    m := newAPIMachine(t)
    m.workerFrame = false
    h := routingChild(m, m.clientHWND, pair{}, pair{extent, extent})

    denseWindowBitmap(t, m, h)

    if m.markColor(h, corner, 0) != extent * extent - 1 || m.markColor(h, corner, corner) != corner {
        t.Fatal("a dense copy to an ordinary window lost part of its destination")
    }
}

// TestSurfaceBitmapClient uses the same lower-left source rectangle and
// device destination as the child path. Each clipped repaint preserves
// the untouched part of the preceding image and its published snapshot.
func TestSurfaceBitmapClient(t *testing.T) {
    const (
        side     = 4 // The two middle columns reproduce both source colors.
        lower    = 1
        width    = 2
        x        = 8
        y        = 6
        sourceAt = rasterPage
        destAt   = sourceAt + rectBytes
        row      = apiSurfaceExtent - y - 1
    )

    m := newAPIMachine(t)
    m.workerFrame = false
    ps := callOrdinal(t, m, "PMWIN.757", m.clientHWND)
    source := m.next()
    src := image.NewRGBA(image.Rect(0, 0, side, side))
    m.bitmaps[source] = src

    src.SetRGBA(lower, side - 1 - lower, rasterColor(bitmapTestRed))
    src.SetRGBA(lower + 1, side - 1 - lower, rasterColor(bitmapTestBlue))
    m.words(sourceAt, lower, lower, lower + width, lower + 1)
    m.words(destAt, x, y)

    if windowBitmapDraw(t, m, ps, source, sourceAt, destAt, surfaceNormal) != pmTrue {
        t.Fatal("WinDrawBitmap rejected the client source rectangle")
    }

    old := m.Drawing

    if old == nil || old.X != x || old.Y != row || old.W != width || old.H != 1 ||
        packedRGB(old.Image.At(0, 0)) != bitmapTestRed || packedRGB(old.Image.At(1, 0)) != bitmapTestBlue {
        t.Fatal("client image does not contain the requested bottom-left source crop")
    }

    clip := m.next()

    m.replaceRegion(clip, []image.Rectangle{image.Rect(x, y, x + 1, y + 1)})
    src.SetRGBA(lower, side - 1 - lower, rasterColor(bitmapTestGreen))
    src.SetRGBA(lower + 1, side - 1 - lower, rasterColor(bitmapTestGreen))

    if callOrdinal(t, m, "PMGPI.516", ps, clip, nullPointer) != regionRectangle ||
        windowBitmapDraw(t, m, ps, source, sourceAt, destAt, surfaceNormal) != pmTrue ||
        packedRGB(m.Drawing.Image.At(0, 0)) != bitmapTestGreen ||
        packedRGB(m.Drawing.Image.At(1, 0)) != bitmapTestBlue ||
        packedRGB(old.Image.At(0, 0)) != bitmapTestRed {
        t.Fatal("partial client repaint overwrote an unexposed pel or a published snapshot")
    }
}

// TestSurfaceBitmapBand draws a whole source onto a nested bitmap child
// of a manual frame with an active WinBeginPaint damage rectangle.
func TestSurfaceBitmapBand(t *testing.T) {
    const (
        side        = 8
        inset       = 2
        parentSize  = side + 2 * inset
        ink         = 0x215243
        transparent = 0 // Unpainted backing outside the damage.
    )

    m := newAPIMachine(t)
    m.workerFrame = false
    m.manualFrame = true
    pane := routingChild(m, m.clientHWND, pair{inset, inset}, pair{parentSize, parentSize})
    child := routingChild(m, pane, pair{inset, inset}, pair{side, side})
    source := m.next()
    src := image.NewRGBA(image.Rect(0, 0, side, side))
    m.bitmaps[source] = src

    draw.Draw(src, src.Rect, image.NewUniform(rasterColor(ink)), image.Point{}, draw.Src)

    damage := image.Rect(inset, inset, side - inset, side - inset)

    m.putGPIRect(rasterPage, damage)

    if callOrdinal(t, m, "PMWIN.765", child, rasterPage, pmFalse) != pmTrue {
        t.Fatal("could not invalidate part of the bitmap child")
    }

    ps := callOrdinal(t, m, "PMWIN.703", child, nullHandle, rasterPage)

    if ps == nullHandle || m.gpiRect(rasterPage) != damage {
        t.Fatal("WinBeginPaint lost the damaged rectangle")
    }

    m.words(rasterPage, 0, 0)

    if windowBitmapDraw(t, m, ps, source, nullPointer, rasterPage, surfaceNormal) != pmTrue ||
        callOrdinal(t, m, "PMWIN.738", ps) != pmTrue {
        t.Fatal("whole bitmap paint failed")
    }

    d := m.Drawing

    if d == nil || m.bandTarget != child || d.X != 2 * inset || d.Y != apiSurfaceExtent - 2 * inset - side ||
        packedRGB(d.Image.At(inset, inset)) != ink {
        t.Fatal("whole-source copy did not reach the nested bitmap child")
    }

    if _, _, _, alpha := d.Image.At(inset - 1, inset).RGBA(); alpha != transparent {
        t.Fatal("bitmap replaced pixels outside the WinBeginPaint clip")
    }
}

// TestSurfaceBitmapCanvas projects a single GPI image on an otherwise
// empty client. Keeping it as a raster must preserve the whole picture.
func TestSurfaceBitmapCanvas(t *testing.T) {
    const (
        extent   = apiSurfaceExtent
        enlarged = logicalDPI * 3 / 2 // 150 percent
    )

    m := newAPIMachine(t)
    m.workerFrame = false

    denseWindowBitmap(t, m, m.clientHWND)

    v := m.Canvas()

    if v == nil {
        t.Fatal("a lone raster disappeared from the client projection")
    }

    for _, dpi := range []int{logicalDPI, enlarged} {
        pixels := image.NewRGBA(v.deviceClient(dpi))
        end := pixels.Bounds().Max.Sub(image.Pt(1, 1))

        v.PaintAtDPI(pixels, dpi)

        if packedRGB(pixels.RGBAAt(end.X, end.Y)) != extent * extent - 1 {
            t.Fatalf("client image lost its bottom right corner at %d dpi", dpi)
        }
    }
}

// TestSurfaceBitmapBounds rejects unreadable POINTL and RECTL buffers,
// invalid crops and excessive destination spans before any visible write.
func TestSurfaceBitmapBounds(t *testing.T) {
    const (
        short = bitmapTestInvalid - pointBytes // Enough for a POINTL but not a RECTL.
        over  = maxSurfaceAxis + 1
    )

    m := newAPIMachine(t)
    m.workerFrame = false
    ps := callOrdinal(t, m, "PMWIN.757", m.clientHWND)
    bitmap := m.next()
    m.bitmaps[bitmap] = image.NewRGBA(image.Rect(0, 0, bitmapTestWidth, bitmapTestHeight))

    m.words(rasterPage, 0, 0, over, bitmapTestHeight)

    for _, test := range []struct {
        source, destination, flags int
    }{
        {short, rasterPage, surfaceNormal},
        {nullPointer, short, surfaceStretch},
        {nullPointer, bitmapTestInvalid, surfaceNormal},
        {nullPointer, nullPointer, surfaceNormal},
        {rasterPage, short, surfaceNormal},
        {nullPointer, rasterPage, surfaceStretch},
    } {
        result := windowBitmapDraw(t, m, ps, bitmap, test.source, test.destination, test.flags)

        if result != pmFalse || m.Drawing != nil {
            t.Fatalf("invalid bitmap geometry accepted: %+v", test)
        }
    }
}
