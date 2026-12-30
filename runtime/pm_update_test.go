package pm

import (
    "image"
    "testing"
)

// TestUpdateRectLifecycle distinguishes an empty update, a clipped rectangle
// and the complete window. Dequeuing WM_PAINT must leave the region readable.
func TestUpdateRectLifecycle(t *testing.T) {
    const (
        invalidate = "PMWIN.765"            // WinInvalidateRect.
        query      = "PMWIN.831"            // WinQueryUpdateRect.
        geometry   = "PMWIN.840"            // WinQueryWindowRect.
        begin      = "PMWIN.703"            // WinBeginPaint.
        end        = "PMWIN.738"            // WinEndPaint.
        qmsg       = rasterPage + rectBytes // Scratch space beyond RECTL.
    )

    m := newAPIMachine(t)
    h := m.clientHWND
    bounds := image.Rect(0, 0, apiSurfaceExtent, apiSurfaceExtent)

    //straddle the left and top edges to exercise clipping on both axes
    rect := image.Rect(-5, 4, 17, 86)
    clipped := rect.Intersect(bounds)

    if callOrdinal(t, m, query, h, rasterPage) != pmFalse || !m.gpiRect(rasterPage).Empty() {
        t.Fatal("a new window has no outstanding damage")
    }

    m.putGPIRect(rasterPage, rect)

    //two invalidations must coalesce into one WM_PAINT
    for range 2 {
        if callOrdinal(t, m, invalidate, h, rasterPage, pmFalse) != pmTrue {
            t.Fatal("could not invalidate a rectangle")
        }
    }

    if len(m.queue) != 1 || m.nextMessage(params{nullHandle, qmsg}, true) != pmTrue ||
        m.word(qmsg) != h || m.word(qmsg + dwordBytes) != paint {
        t.Fatal("expected exactly one WM_PAINT")
    }

    if callOrdinal(t, m, query, h, rasterPage) != pmTrue || m.gpiRect(rasterPage) != clipped {
        t.Fatalf("update after WinGetMsg: %v", m.gpiRect(rasterPage))
    }

    if callOrdinal(t, m, geometry, h, rasterPage) != pmTrue || m.gpiRect(rasterPage) != bounds {
        t.Fatal("damage changed the window geometry")
    }

    ps := callOrdinal(t, m, begin, h, nullHandle, rasterPage)

    if ps == nullHandle || m.drawingWindow(ps) != h ||
        m.gpiRect(rasterPage) != clipped {
        t.Fatal("WinBeginPaint lost the clipped extent")
    }

    if callOrdinal(t, m, query, h, rasterPage) != pmFalse ||
        callOrdinal(t, m, end, ps) != pmTrue || len(m.queue) != 0 {
        t.Fatal("the completed paint was still pending")
    }
}

// TestUpdateRegionValidation uses a disjoint region to check that the runtime
// copies the input, returns exact parts and cancels only fully validated paints.
func TestUpdateRegionValidation(t *testing.T) {
    const (
        invalidate = "PMWIN.766" // WinInvalidateRegion.
        query      = "PMWIN.832" // WinQueryUpdateRegion.
        validate   = "PMWIN.895" // WinValidateRect.
    )

    m := newAPIMachine(t)
    h, region := m.clientHWND, m.next()
    left, right := image.Rect(1, 2, 9, 12), image.Rect(13, 8, 27, 30)

    m.replaceRegion(region, []image.Rectangle{left, right})

    if callOrdinal(t, m, invalidate, h, region, pmFalse) != pmTrue {
        t.Fatal("valid input region rejected")
    }

    m.replaceRegion(region, nil)

    if callOrdinal(t, m, query, h, region) != regionComplex ||
        len(m.regionParts(region)) != 2 || m.regions[region] != left.Union(right) {
        t.Fatal("two separate rectangles became a solid box")
    }

    m.putGPIRect(rasterPage, left)

    if callOrdinal(t, m, validate, h, rasterPage, pmFalse) != pmTrue ||
        callOrdinal(t, m, query, h, region) != regionRectangle ||
        m.regions[region] != right || len(m.queue) != 1 {
        t.Fatal("partial validation removed the wrong area")
    }

    m.post(event{h, wmMouseMove})

    if callOrdinal(t, m, validate, h, nullPointer, pmFalse) != pmTrue ||
        callOrdinal(t, m, query, h, region) != regionEmpty ||
        len(m.queue) != 1 || m.queue[0].event[1] != wmMouseMove {
        t.Fatal("validation failed to cancel exactly the pending paint")
    }
}

// TestNewDamageSurvivesValidation checks a fresh invalidation between a query
// and validation, followed by a nested invalidation during an active paint.
func TestNewDamageSurvivesValidation(t *testing.T) {
    m := newAPIMachine(t)
    h := m.clientHWND
    first := image.Rect(1, 2, 7, 8)
    second := image.Rect(2, 3, 6, 7)

    m.putGPIRect(rasterPage, first)
    m.winInvalidateRect(params{h, rasterPage})
    m.winQueryUpdateRect(params{h, rasterPage})
    m.putGPIRect(rasterPage, second)
    m.winInvalidateRect(params{h, rasterPage})
    m.winValidateRect(params{h, nullPointer})

    if m.winQueryUpdateRect(params{h, rasterPage}) != pmTrue ||
        m.gpiRect(rasterPage) != first {
        t.Fatal("a stale validation cleared a newer invalidation")
    }

    ps := m.winBeginPaint(params{h})

    m.putGPIRect(rasterPage, second)
    m.winInvalidateRect(params{h, rasterPage})
    m.winValidateRect(params{h, nullPointer})
    m.winEndPaint(params{ps})

    if m.winQueryUpdateRect(params{h, rasterPage}) != pmTrue ||
        m.gpiRect(rasterPage) != second || len(m.queue) != 1 {
        t.Fatal("WinEndPaint consumed the next paint")
    }
}

// TestPaintPixelIsolation fills the entire backing store with a complex paint
// clip active. Only the intersection with the independent application clip
// may change. The Y conversion is independent of the renderer.
func TestPaintPixelIsolation(t *testing.T) {
    const (
        extent = 12       // Small square surface in guest pixels.
        ink    = clrBlack // Opaque even on a transparent initial bitmap.
    )

    m := newRasterMachine(t, extent, extent)
    h, dirty, app := m.clientHWND, m.next(), m.next()
    left, right := image.Rect(1, 1, 4, 6), image.Rect(6, 4, 10, 9)
    limit := image.Rect(2, 3, 8, 8)
    bounds := image.Rect(0, 0, extent, extent)

    m.replaceRegion(dirty, []image.Rectangle{left, right})
    m.replaceRegion(app, []image.Rectangle{limit})
    m.winInvalidateRegion(params{h, dirty})

    ps := m.winBeginPaint(params{h})

    m.gpiSetClipRegion(params{ps, app})
    m.putGPIRect(rasterPage, bounds)
    m.winFillRect(params{ps, rasterPage, ink})

    if m.gpiQueryClipBox(params{ps, rasterPage}) != regionComplex ||
        m.gpiRect(rasterPage) != image.Rect(2, 3, 7, 7) || m.regions[app] != limit {
        t.Fatal("wrong bounds for the visible parts of the paint clip")
    }

    m.winEndPaint(params{ps})

    for y := range extent {
        for x := range extent {
            pt := image.Pt(x, y)
            want := pt.In(limit) && (pt.In(left) || pt.In(right))
            actual := m.surface.image.RGBAAt(x, extent - y - 1).A != 0

            if actual != want {
                t.Fatalf("pixel %v changed=%t, want %t", pt, actual, want)
            }
        }
    }

    if _, clipped := m.drawingClip(h); clipped {
        t.Fatal("temporary paint clip leaked into the next drawing call")
    }
}

// TestUpdateDescendants checks WS_CLIPCHILDREN and an explicit request to
// include a child with a different origin. The hidden frame owns the events.
func TestUpdateDescendants(t *testing.T) {
    m := newAPIMachine(t)
    owner := m.Presentation
    parent, child := owner.clientHWND, owner.next()
    owner.parents[child] = parent

    //the child overlaps the parent update by six columns and seven rows
    owner.origins[child] = pair{11, 7}
    owner.sizes[child] = pair{10, 8}
    owner.values[pair{parent, qwlStyle}] = wsClipChildren

    m.pushFrame()
    m.putGPIRect(rasterPage, image.Rect(8, 8, 17, 24))
    m.winInvalidateRect(params{parent, rasterPage, pmFalse})

    if len(owner.queue) != 1 || len(m.queue) != 0 {
        t.Fatal("implicit invalidation crossed a clip or frame boundary")
    }

    m.winInvalidateRect(params{parent, rasterPage, pmTrue})

    if m.winQueryUpdateRect(params{child, rasterPage}) != pmTrue ||
        m.gpiRect(rasterPage) != image.Rect(0, 1, 6, 8) || len(owner.queue) != 2 {
        t.Fatal("incorrect child-relative update")
    }

    m.winValidateRect(params{parent, nullPointer, pmTrue})

    if len(owner.queue) != 0 {
        t.Fatal("a descendant remained queued after full validation")
    }
}

// TestUpdateBoundaries rejects invalid region handles, ignores reversed or
// out-of-bounds rectangles and still coalesces an invalidation at queue capacity.
func TestUpdateBoundaries(t *testing.T) {
    m := newAPIMachine(t)
    h, region := m.clientHWND, m.next()

    if m.winInvalidateRegion(params{h, region}) != pmFalse ||
        m.winQueryUpdateRegion(params{h, region}) != regionError ||
        m.winInvalidateRect(params{nullHandle}) != pmFalse {
        t.Fatal("accepted an invalid handle")
    }

    m.regions[region] = image.Rectangle{}

    m.winInvalidateRegion(params{h, region})

    //an inverted rectangle followed by one entirely outside the client
    m.words(rasterPage, 6, 7, 5, 3)
    m.winInvalidateRect(params{h, rasterPage})
    m.putGPIRect(rasterPage, image.Rect(-10, -15, -5, -6))
    m.winInvalidateRect(params{h, rasterPage})

    if len(m.queue) != 0 {
        t.Fatal("queued a paint for an empty update")
    }

    m.winInvalidateRegion(params{h, nullHandle})

    for len(m.queue) < maxQueuedMessages {
        m.post(event{h, wmMouseMove})
    }

    m.winInvalidateRect(params{h, nullPointer})

    if m.winQueryUpdateRegion(params{h, region}) != regionRectangle ||
        m.regions[region] != image.Rect(0, 0, apiSurfaceExtent, apiSurfaceExtent) ||
        len(m.queue) != maxQueuedMessages {
        t.Fatal("a full invalidation duplicated the pending paint")
    }
}

// TestSynchronousUpdate checks direct delivery even after the event left
// the queue. A PM-managed control without a guest procedure completes the paint.
func TestSynchronousUpdate(t *testing.T) {
    const (
        class  = systemClassPrefix | wcStatic
        style  = wsVisible | wsClipChildren
        extent = 12 // Size in guest pixels.
        origin = 0  // Flush with the lower-left corner of the parent.
    )

    m := newAPIMachine(t)
    child := m.winCreateWindow(params{
        m.clientHWND, class, nullPointer, style, origin, origin, extent, extent,
    })

    if m.winQueryWindowULong(params{child, qwlStyle}) != style {
        t.Fatal("creation did not preserve the supplied style")
    }

    m.winInvalidateRect(params{child})
    m.nextMessage(params{nullHandle, rasterPage}, true)

    if callOrdinal(t, m, "PMWIN.892", child) != pmTrue ||
        m.winQueryUpdateRect(params{child, rasterPage}) != pmFalse ||
        len(m.queue) != 0 {
        t.Fatal("synchronous update left a stale paint")
    }

    m.winInvalidateRect(params{child})
    m.winDestroyWindow(params{child})

    if _, pending := m.updates[child]; pending || len(m.queue) != 0 {
        t.Fatal("destroyed control retained a paint")
    }
}
