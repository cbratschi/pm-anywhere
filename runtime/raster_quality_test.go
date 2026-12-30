package pm

import (
    "image"
    "image/color"
    "image/draw"
    "testing"
)

// rasterReadGuard counts every source sample to distinguish rejecting an
// over-budget transfer up front from allocating and then discarding a copy.
type rasterReadGuard struct {
    image.Image
    reads int
}

// At records a pel read before delegating to the real bitmap.
func (g *rasterReadGuard) At(x, y int) color.Color {
    g.reads++

    return g.Image.At(x, y)
}

// reserveRasterSlots publishes independent one-pel marks on the frame to
// leave exactly free slots for a transfer to the client.
func reserveRasterSlots(t *testing.T, m *Machine, free int) {
    t.Helper()

    const pel = 1 // A separate one-pel image occupies each picture slot.

    m.sizes[m.frameHWND] = pair{defaultClientWidth, defaultClientHeight}

    for x := range maxPictures - free {
        if !m.publishImage(m.frameHWND, image.NewRGBA(image.Rect(x, 0, x + pel, pel)), false) {
            t.Fatal("could not reserve the requested raster slots")
        }
    }
}

// rasterEdgeClip exposes the first and last columns with a gap between
// them, each wide enough to require retention as a separate raster.
func rasterEdgeClip(t *testing.T, m *Machine, ps int, bounds image.Rectangle) {
    t.Helper()

    const thirds = 3 // Left, obscured middle and right bands.

    width := bounds.Dx() / thirds
    clip := m.next()

    m.replaceRegion(clip, []image.Rectangle{
        image.Rect(bounds.Min.X, bounds.Min.Y, bounds.Min.X + width, bounds.Max.Y),
        image.Rect(bounds.Max.X - width, bounds.Min.Y, bounds.Max.X, bounds.Max.Y),
    })

    if m.gpiSetClipRegion(params{ps, clip}) != regionComplex {
        t.Fatal("could not select disjoint bands")
    }
}

// TestRasterReservation checks that an over-budget request fails before
// reading source data, including when only one of two bands would fit.
func TestRasterReservation(t *testing.T) {
    const (
        small  = 128 // A dense window below the reconstruction ceiling.
        none   = 0   // All retained images are in other windows.
        single = 1   // Only the first band would fit when counted separately.
    )

    for _, test := range []struct {
        name    string
        size    pair
        free    int
        clipped bool
    }{
        {"direct", pair{defaultClientWidth, defaultClientHeight}, none, false},
        {"small", pair{small, small}, none, false},
        {"partial", pair{small, small}, single, true},
    } {
        t.Run(test.name, func(t *testing.T) {
            m := newAPIMachine(t)

            rasterLoopFixture(t, m)
            reserveRasterSlots(t, m, test.free)

            h := m.clientHWND
            m.sizes[h] = test.size
            bounds := m.clientRect(h)
            ps := m.winGetPS(params{h})
            back, id := bitmapTestSpace(t, m, bitmapBGR)
            guard := &rasterReadGuard{Image: image.NewRGBA(bounds)}
            m.bitmaps[id] = guard

            if test.clipped {
                rasterEdgeClip(t, m, ps, bounds)
            }

            m.words(bitmapTestPoints, 0, 0, bounds.Dx(), bounds.Dy(), 0, 0)

            before := m.paintSerial
            result := copyFramePixels(t, m, ps, back, copyPointCount)

            if result != pmFalse || m.paintSerial != before || guard.reads != 0 || len(m.marks[h]) != 0 {
                t.Fatalf(
                    "rejected copy returned %d, read %d pels, retained %d marks",
                    result,
                    guard.reads,
                    len(m.marks[h]),
                )
            }
        })
    }
}

// TestRasterPartialSource checks that an off-bitmap source cannot erase
// a label in the unsampled area or make an empty WinPeekMsg yield a frame.
func TestRasterPartialSource(t *testing.T) {
    const (
        side   = 128           // Use the small readback path.
        half   = side / 2      // The source ends at the middle of the client.
        labelX = half + half / 2 // A label in the uncovered half.
        peek   = "PMWIN.918"   // WinPeekMsg
    )

    m := newAPIMachine(t)

    rasterLoopFixture(t, m)

    h := m.clientHWND
    m.sizes[h] = pair{side, side}
    ps := m.winGetPS(params{h})
    back, id := bitmapTestSpace(t, m, bitmapBGR)
    source := image.NewRGBA(m.clientRect(h))
    m.bitmaps[id] = source

    draw.Draw(source, source.Bounds(), image.NewUniform(rasterColor(bitmapTestRed)), image.Point{}, draw.Src)
    m.rectMark(h, 0, 0, side, side, bitmapTestBlue)

    m.Labels = []TextRun{{Window: h, X: labelX, Y: half, Text: "X"}}

    m.words(bitmapTestPoints, 0, 0, side, side, half, 0)

    if copyFramePixels(t, m, ps, back, copyPointCount) != pmTrue || m.markColor(h, half - 1, half) != bitmapTestRed ||
        m.markColor(h, half, half) != bitmapTestBlue {
        t.Fatal("unexpected sampling at the bitmap edge")
    }

    if callOrdinal(t, m, peek, pmAnchor, bitmapTestInfo) != pmFalse || m.rasterPending || len(m.Labels) != 1 {
        t.Fatalf("partial copy left pending=%t, labels=%d", m.rasterPending, len(m.Labels))
    }
}

// TestRasterDisjointFrame checks the two exposed edges of a large direct
// screen copy while preserving the excluded background and sampling phase.
func TestRasterDisjointFrame(t *testing.T) {
    m := newAPIMachine(t)

    rasterLoopFixture(t, m)

    h := m.clientHWND
    ps := m.winGetPS(params{h})
    back, id := bitmapTestSpace(t, m, bitmapBGR)
    bounds := m.clientRect(h)
    source := image.NewRGBA(bounds)
    m.bitmaps[id] = source
    right := bounds.Dx() - 1
    top := bounds.Dy() - 1

    rasterEdgeClip(t, m, ps, bounds)
    source.SetRGBA(0, 0, rasterColor(bitmapTestRed))
    source.SetRGBA(right, top, rasterColor(bitmapTestGreen))
    m.rectMark(h, 0, 0, bounds.Dx(), bounds.Dy(), bitmapTestBlue)
    m.words(bitmapTestPoints, 0, 0, bounds.Dx(), bounds.Dy(), 0, 0)

    if copyFramePixels(t, m, ps, back, copyPointCount) != pmTrue ||
        m.markColor(h, 0, top) != bitmapTestRed || m.markColor(h, right, 0) != bitmapTestGreen ||
        m.markColor(h, right / 2, top / 2) != bitmapTestBlue || m.rasterFrame != nil {
        t.Fatal("direct copy failed to preserve the two visible bands, their sampling phase or the gap")
    }
}

// TestRasterChildReservation checks WinDrawBitmap on a child with two
// visible strips. The second strip cannot evict the first or silently fail.
func TestRasterChildReservation(t *testing.T) {
    const (
        extent = apiSurfaceExtent
        single = 1 // One free slot for two disjoint images.
    )

    m := newAPIMachine(t)
    m.workerFrame = false
    h := routingChild(m, m.clientHWND, pair{}, pair{extent, extent})
    ps := m.winGetPS(params{h})
    bounds := m.clientRect(h)
    id := m.next()
    guard := &rasterReadGuard{Image: image.NewRGBA(bounds)}
    m.bitmaps[id] = guard

    reserveRasterSlots(t, m, single)
    rasterEdgeClip(t, m, ps, bounds)
    m.words(rasterPage, bounds.Min.X, bounds.Min.Y)

    serial := m.paintSerial
    result := windowBitmapDraw(t, m, ps, id, nullPointer, rasterPage, surfaceNormal)

    if result != pmFalse || serial != m.paintSerial || len(m.marks[h]) != 0 || guard.reads != 0 {
        t.Fatalf("child transfer returned %d, read %d pels, retained %d bands", result, guard.reads, len(m.marks[h]))
    }
}

// TestRasterPeekResume runs a real x86 caller through PM. A completed
// WinPeekMsg must resume at RET exactly once. A subsequent WinGetMsg must
// block at its own import until the missing message becomes available.
func TestRasterPeekResume(t *testing.T) {
    const (
        copySlot = iota
        peekSlot
        waitSlot
    )

    const (
        qmsg       = rasterPage + page / 2 // Above the guest code and below the initial stack.
        observed   = qmsg + qmsgBytes    // WinPeekMsg return value stored by the guest.
        corners    = observed + dwordBytes
        guard      = 0x55aa55aa // Distinguish a stored FALSE from untouched memory.
        unfiltered = 0          // No first or last message number.
        storeEAX   = 0xa3       // MOV moffs32,EAX.
    )

    m := newCallbackMachine(t, []byte{nearReturn})

    rasterLoopFixture(t, m)
    m.bindImports([]string{"PMGPI.355", "PMWIN.918", "PMWIN.915"})

    h := m.clientHWND
    ps := m.winGetPS(params{h})
    back, id := bitmapTestSpace(t, m, bitmapBGR)
    bounds := m.clientRect(h)
    m.bitmaps[id] = image.NewRGBA(bounds)

    code := glTestAppendFastCall(nil, copySlot, ps, back, copyPointCount, corners, ropSourceCopy, bboIgnore)
    code = glTestAppendFastCall(code, peekSlot, pmAnchor, qmsg, nullHandle, unfiltered, unfiltered, pmRemove)
    code = le.AppendUint32(append(code, storeEAX), observed)
    code = glTestAppendFastCall(code, waitSlot, pmAnchor, qmsg, nullHandle, unfiltered, unfiltered)

    m.write(rasterPage, append(code, nearReturn))
    m.words(corners, 0, 0, bounds.Dx(), bounds.Dy(), 0, 0)
    m.words(observed, guard)
    m.words(qmsg, guard)
    m.words(m.reg(sp), traps)
    m.set(ip, rasterPage)

    if err := m.Run(); err != nil || m.WakeDelay() != nextTurn ||
        m.reg(ip) != trapAddress(peekSlot) + breakpointBytes || m.reg(ax) != pmFalse ||
        m.word(qmsg) != guard || m.word(observed) != guard {
        t.Fatalf("empty peek stopped at %#x, wake=%d: %v", m.reg(ip), m.WakeDelay(), err)
    }

    if err := m.Run(); err != nil || m.WakeDelay() != noWake ||
        m.reg(ip) != trapAddress(waitSlot) || m.word(observed) != pmFalse || m.word(qmsg) != guard {
        t.Fatalf("WinGetMsg stopped at %#x, wake=%d: %v", m.reg(ip), m.WakeDelay(), err)
    }

    m.post(event{h, wmUser})

    if err := m.Run(); err != nil || !m.stopped || m.word(qmsg) != h || m.word(qmsg + dwordBytes) != wmUser {
        t.Fatalf("WinGetMsg did not resume on a posted message: %v", err)
    }
}

// TestRasterSampledTarget compares clipping against the source samples
// used by each raster mode for both enlarged and reduced axes. The backing
// image and the destination intentionally have nonzero, different origins.
func TestRasterSampledTarget(t *testing.T) {
    const (
        edge = 5 // An odd extent exercises fractional cell boundaries.
        span = 2 * edge
    )

    cells := image.Rect(0, 0, edge, edge)
    src := image.NewRGBA(cells.Add(image.Pt(edge, span)))

    for _, mode := range []int{bboIgnore, bboOr, bboAnd} {
        for low := -span; low <= span; low++ {
            for input := 1; input <= span; input++ {
                for output := 1; output <= span; output++ {
                    op := bitmapTransfer{
                        src:  src,
                        mode: mode,
                        from: image.Rect(low, low, low + input, low + input),
                        to:   image.Rect(0, 0, output, output).Add(image.Pt(-edge, edge)),
                    }

                    covered := op.sampledTarget()

                    for i := range output {
                        at := op.to.Min.Add(image.Pt(i, i))
                        _, valid := op.sample(at.X, at.Y)

                        if at.In(covered) != valid {
                            t.Fatalf(
                                "mode %d, source %v, target %v, pel %v: clipped to %v",
                                mode,
                                op.from,
                                op.to,
                                at,
                                covered,
                            )
                        }
                    }
                }
            }
        }
    }
}

// TestRasterResize preserves the old pixels around a genuine subrectangle.
// A later full copy must retire both layers even if the prior front exceeds
// the current client after a shrink. Expanding must replace the smaller front.
func TestRasterResize(t *testing.T) {
    const (
        available = 2 // Room for the first image and a smaller patch only.
        inset     = 8 // Leave visible pels at every edge of the patch.
        single    = 1 // Exactly one complete image after a full replacement.
    )

    m := newAPIMachine(t)

    rasterLoopFixture(t, m)
    reserveRasterSlots(t, m, available)

    h := m.clientHWND
    ps := m.winGetPS(params{h})
    back, id := bitmapTestSpace(t, m, bitmapBGR)
    original := m.clientRect(h)
    source := image.NewRGBA(original)
    m.bitmaps[id] = source

    copyArea := func(area image.Rectangle, rgb int) {
        t.Helper()

        draw.Draw(source, source.Bounds(), image.NewUniform(rasterColor(rgb)), image.Point{}, draw.Src)
        m.words(bitmapTestPoints, area.Min.X, area.Min.Y, area.Max.X, area.Max.Y, 0, 0)

        if copyFramePixels(t, m, ps, back, copyPointCount) != pmTrue {
            t.Fatalf("copy to %v failed with %d retained images", area, len(m.marks[h]))
        }
    }

    copyArea(original, bitmapTestRed)

    first := m.marks[h][0].pixels

    m.resize(original.Dx() - inset, original.Dy() - inset)

    smaller := m.clientRect(h)
    patch := smaller.Inset(inset)

    copyArea(patch, bitmapTestBlue)

    if m.markColor(h, patch.Min.X, patch.Min.Y) != bitmapTestBlue ||
        m.markColor(h, patch.Min.X - 1, patch.Min.Y) != bitmapTestRed ||
        m.markColor(h, patch.Max.X, patch.Max.Y) != bitmapTestRed {
        t.Fatal("a partial copy discarded visible pixels around the patch")
    }

    copyArea(smaller, bitmapTestGreen)

    if len(m.marks[h]) != single || m.marks[h][0].pixels.Bounds() != smaller ||
        m.markColor(h, patch.Max.X, patch.Max.Y) != bitmapTestGreen {
        t.Fatal("a full copy left an obsolete frame retained after shrinking")
    }

    m.resize(original.Dx(), original.Dy())
    copyArea(original, bitmapTestBlue)

    if len(m.marks[h]) != single || m.marks[h][0].pixels.Bounds() != original ||
        m.markColor(h, original.Max.X - 1, original.Max.Y - 1) != bitmapTestBlue ||
        packedRGB(first.At(original.Min.X, original.Min.Y)) != bitmapTestRed {
        t.Fatal("expansion lost the outer pels or changed an earlier snapshot")
    }
}

// TestRasterPlanLimits checks the retained pixel and stroke limits without
// allocating full-sized source or destination buffers.
func TestRasterPlanLimits(t *testing.T) {
    const (
        width  = 2000 // A rectangular frame exactly at the retained pel limit.
        height = maxPicturePixels / width
        extra  = 1 // A further disjoint pel or mark exceeds the limit.
    )

    p := newPresentation()
    h := p.clientHWND
    frame := image.Rect(0, 0, width, height)
    plan := rasterPlan{images: []image.Rectangle{frame}}

    if !p.canPublishRaster(h, plan) {
        t.Fatal("a raster at the pixel limit was rejected")
    }

    plan.images = append(plan.images, image.Rect(width, 0, width + extra, extra))

    if p.canPublishRaster(h, plan) {
        t.Fatal("a second band exceeded the retained pixel limit")
    }

    plan.images = plan.images[:1]
    plan.runs = maxWindowMarks - len(plan.images)

    if !p.canPublishRaster(h, plan) {
        t.Fatal("a combined raster at the window mark limit was rejected")
    }

    plan.runs += extra

    if p.canPublishRaster(h, plan) {
        t.Fatal("the window mark limit was exceeded")
    }

    plan.runs -= extra
    p.markCount = maxSessionMarks - maxWindowMarks + extra

    if p.canPublishRaster(h, plan) {
        t.Fatal("the presentation mark limit was exceeded")
    }
}
