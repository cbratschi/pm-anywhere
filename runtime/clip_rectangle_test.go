package pm

import (
    "image"
    "math"
    "slices"
    "testing"
)

// TestClipRectangle checks inclusive world pels and the persistent device
// region returned when the application deselects an implicitly created clip.
func TestClipRectangle(t *testing.T) {
    const (
        rect     = bitmapTestPoints
        previous = bitmapTestOut
        scale    = 2 // Two device pels per page unit.
        originX  = 4
        originY  = 6
        edge     = 3 // Both endpoints of a PM world rectangle are included.
    )

    m := newAPIMachine(t)
    h := m.clientHWND
    whole := image.Rect(0, 0, apiSurfaceExtent, apiSurfaceExtent)
    world := image.Rect(1, 1, edge, edge)
    want := image.Rect(originX + scale, originY + scale, originX + scale * edge + 1, originY + scale * edge + 1)

    m.words(rect, originX, originY, originX + apiSurfaceExtent * scale, originY + apiSurfaceExtent * scale)

    if callOrdinal(t, m, "PMGPI.540", h, rect) != pmTrue {
        t.Fatal("could not set the clip test viewport")
    }

    m.putGPIRect(rect, world)

    if callOrdinal(t, m, "PMGPI.396", h, rect) != regionRectangle {
        t.Fatal("first intersection did not create a rectangular clip")
    }

    id := callOrdinal(t, m, "PMGPI.436", h)

    m.putGPIRect(rect, whole)

    //after restoring the identity viewport the final pel is inclusive
    query := image.Rect(originX + scale, originY + scale, originX + scale * edge, originY + scale * edge)

    if id == nullHandle || callOrdinal(t, m, "PMGPI.540", h, rect) != pmTrue ||
        callOrdinal(t, m, "PMGPI.435", h, rect) != regionRectangle || m.gpiRect(rect) != query || m.regions[id] != want {
        t.Fatalf("changing the viewport moved the clip to %v, want %v", m.gpiRect(rect), query)
    }

    //keep only the top right corner of the previous region
    last := want.Max.Sub(image.Pt(1, 1))

    m.putGPIRect(rect, image.Rectangle{Min: last, Max: last})

    if callOrdinal(t, m, "PMGPI.396", h, rect) != regionRectangle ||
        callOrdinal(t, m, "PMGPI.436", h) != id {
        t.Fatal("a single-pel intersection lost the original clip handle")
    }

    m.putGPIRect(rect, whole)
    m.winFillRect(params{h, rect, clrRed})

    for y := range apiSurfaceExtent {
        for x := range apiSurfaceExtent {
            pixel := packedRGB(m.surface.image.At(x, apiSurfaceExtent - 1 - y))

            if (pixel == bitmapTestRed) != (image.Pt(x, y) == last) {
                t.Fatalf("unexpected clipped pixel %#x at (%d,%d)", pixel, x, y)
            }
        }
    }

    if callOrdinal(t, m, "PMGPI.516", h, nullHandle, previous) != regionRectangle ||
        m.word(previous) != id || m.regions[id] != (image.Rectangle{Min: last, Max: want.Max}) ||
        callOrdinal(t, m, "PMGPI.611", h, id) != pmTrue {
        t.Fatal("deselection did not preserve the application-owned region")
    }
}

// TestClipRectangleBands separates the actual device region from the
// visible portions limited by the graphics field and current paint damage.
func TestClipRectangleBands(t *testing.T) {
    const (
        rect  = bitmapTestPoints
        left  = 3
        right = 17
        edge  = 10
    )

    m := newAPIMachine(t)
    h := m.clientHWND
    id := m.next()
    parts := []image.Rectangle{image.Rect(left, left, edge, edge), image.Rect(right, left, right + edge, edge)}

    m.replaceRegion(id, parts)
    m.gpiSetClipRegion(params{h, id})
    m.words(rect, left, left, edge, edge)

    if callOrdinal(t, m, "PMGPI.526", h, rect) != pmTrue {
        t.Fatal("failed to install the page graphics field")
    }

    m.words(rect, 0, 0, apiSurfaceExtent, apiSurfaceExtent)

    if callOrdinal(t, m, "PMGPI.396", h, rect) != regionRectangle ||
        !slices.Equal(m.regionParts(id), parts) {
        t.Fatal("the graphics field was stored permanently in the application region")
    }

    if m.beginPaintClip(h, h, []image.Rectangle{parts[1]}) == nullHandle {
        t.Fatal("could not set the paint damage")
    }

    if callOrdinal(t, m, "PMGPI.396", h, rect) != regionEmpty ||
        callOrdinal(t, m, "PMGPI.435", h, rect) != regionEmpty || !m.gpiRect(rect).Empty() {
        t.Fatal("disjoint damage and field reported a visible device rectangle")
    }

    m.endPaintClip(h)
    m.putGPIRect(rect, unboundedField())

    if callOrdinal(t, m, "PMGPI.526", h, rect) != pmTrue ||
        callOrdinal(t, m, "PMGPI.435", h, rect) != regionComplex ||
        m.gpiRect(rect) != image.Rect(left, left, right + edge - 1, edge - 1) ||
        m.regions[id] != parts[0].Union(parts[1]) {
        t.Fatal("ending the paint operation lost part of the selected region")
    }

    m.words(rect, edge, left, right - 1, edge)

    if callOrdinal(t, m, "PMGPI.396", h, rect) != regionEmpty ||
        m.regionType(id) != regionEmpty || callOrdinal(t, m, "PMGPI.436", h) != id {
        t.Fatal("a disjoint intersection must leave a selected empty region")
    }
}

// TestClipRectangleShear verifies the inclusive outline of a world rectangle
// after a shear. A bounding box would incorrectly include the corner gaps.
func TestClipRectangleShear(t *testing.T) {
    const (
        rect     = bitmapTestPoints
        replace  = 0 // TRANSFORM_REPLACE
        fixedOne = 1 << wordBits
    )

    m := newAPIMachine(t)
    h := m.clientHWND

    //MATRIXLF for x' = x + y and y' = y
    m.words(rect, fixedOne, 0, 0, fixedOne, fixedOne, 0, 0, 0, 1)

    if callOrdinal(t, m, "PMGPI.538", h, matrixEntries, rect, replace) != pmTrue {
        t.Fatal("failed to set shear transform")
    }

    m.words(rect, 1, 1, 3, 3)

    if callOrdinal(t, m, "PMGPI.396", h, rect) != regionComplex {
        t.Fatal("a sheared clip unexpectedly collapsed to a rectangle")
    }

    id := callOrdinal(t, m, "PMGPI.436", h)
    want := []image.Rectangle{image.Rect(2, 1, 5, 2), image.Rect(3, 2, 6, 3), image.Rect(4, 3, 7, 4)}

    if !slices.Equal(m.regionParts(id), want) {
        t.Fatalf("sheared clip %v, want %v", m.regionParts(id), want)
    }
}

// TestClipRectangleFailures keeps the active clip unchanged after an
// invalid handle, unreadable rectangle, reversed coordinates or overflow.
func TestClipRectangleFailures(t *testing.T) {
    const rect = bitmapTestPoints

    m := newAPIMachine(t)
    h := m.clientHWND
    initial := image.Rect(2, 3, 7, 9)

    m.putGPIRect(rect, initial)

    if callOrdinal(t, m, "PMGPI.396", h, rect) != regionRectangle {
        t.Fatal("failed to create initial region")
    }

    id := callOrdinal(t, m, "PMGPI.436", h)
    before := m.regions[id]

    checkGPIError(t, m, m.gpiIntersectClipRectangle(params{nullHandle, rect}), regionError, pmerrInvHPS)
    checkGPIError(t, m, m.gpiIntersectClipRectangle(params{h, bitmapTestInvalid}), regionError, pmerrInvRect)
    checkGPIError(t, m, m.gpiQueryClipBox(params{h, bitmapTestInvalid}), regionError, pmerrInvRect)
    m.words(rect, initial.Max.X, initial.Min.Y, initial.Min.X, initial.Max.Y)
    checkGPIError(t, m, m.gpiIntersectClipRectangle(params{h, rect}), regionError, pmerrInvRect)
    m.words(rect, 0, 0, math.MaxInt32, initial.Max.Y)
    checkGPIError(t, m, m.gpiIntersectClipRectangle(params{h, rect}), regionError, pmerrInvCoordinate)

    if m.regions[id] != before || callOrdinal(t, m, "PMGPI.436", h) != id {
        t.Fatal("invalid clip request changed the active region")
    }
}

// TestClipRectangleLifetime requires the original API calls to release
// clips with discarded PS states, a detached device and a destroyed PS.
func TestClipRectangleLifetime(t *testing.T) {
    const rect = bitmapTestPoints

    m := newAPIMachine(t)
    h, _ := bitmapTestSpace(t, m, bitmapBGR)
    dc := m.spaces[h].device

    m.words(rect, 0, 0, bitmapTestWidth, bitmapTestHeight)

    create := func() int {
        t.Helper()

        if callOrdinal(t, m, "PMGPI.396", h, rect) != regionRectangle {
            t.Fatal("failed to intersect the memory bitmap")
        }

        return callOrdinal(t, m, "PMGPI.436", h)
    }
    saved := callOrdinal(t, m, "PMGPI.501", h)
    first := create()

    if callOrdinal(t, m, "PMGPI.499", h, saved) != pmTrue ||
        callOrdinal(t, m, "PMGPI.436", h) != nullHandle || m.regionType(first) != regionError {
        t.Fatal("an implicit clip outlived its discarded presentation space")
    }

    retained := create()
    depth := callOrdinal(t, m, "PMGPI.501", h)

    if callOrdinal(t, m, "PMGPI.499", h, depth) != pmTrue ||
        callOrdinal(t, m, "PMGPI.436", h) != retained || m.regionType(retained) != regionRectangle {
        t.Fatal("restoring a reference destroyed its selected clip")
    }

    if callOrdinal(t, m, "PMGPI.604", dc) != rcOK || m.regionType(retained) != regionError ||
        callOrdinal(t, m, "PMGPI.436", h) != nullHandle {
        t.Fatal("closing a device left its old clip selected")
    }

    final := create()

    if callOrdinal(t, m, "PMGPI.379", h) != pmTrue || m.regionType(final) != regionError {
        t.Fatal("destroying the PS leaked an implicit clip")
    }
}
