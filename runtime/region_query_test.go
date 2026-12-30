package pm

import (
    "image"
    "math"
    "slices"
    "testing"
)

// makeQueryRegion writes device RECTLs into the guest and creates their union.
func makeQueryRegion(t *testing.T, m *Machine, h int, parts ...image.Rectangle) int {
    t.Helper()

    for i, r := range parts {
        m.putGPIRect(rasterPage + i * rectBytes, r)
    }

    id := callOrdinal(t, m, "PMGPI.370", h, len(parts), rasterPage)

    if id == nullHandle {
        t.Fatal("could not create the query region")
    }

    return id
}

// TestRegionQueryGuest passes a hollow square through real import traps.
// Its top and bottom strips span the full width, leaving two shorter sides.
func TestRegionQueryGuest(t *testing.T) {
    //zero-based import slots in the guest
    const (
        equal = iota
        point
        box
        rect
    )

    const (
        outer = 8 // Half the outer width in device pels.
        inner = 2 // Half the width of the central hole.
    )

    m := newCallbackMachine(t, []byte{nearReturn})
    m.Image.Imports = []string{"PMGPI.388", "PMGPI.419", "PMGPI.481", "PMGPI.494"}

    m.bindImports(m.Image.Imports)

    h := m.winGetPS(params{m.clientHWND})
    bounds := image.Rect(-outer, -outer, outer, outer)
    hole := image.Rect(-inner, -inner, inner, inner)
    ring := makeQueryRegion(
        t,
        m,
        h,
        image.Rect(-outer, -outer, outer, -inner),
        image.Rect(-outer, inner, outer, outer),
        image.Rect(-outer, -inner, -inner, inner),
        image.Rect(inner, -inner, outer, inner),
    )
    solid := makeQueryRegion(t, m, h, bounds)
    empty := makeQueryRegion(t, m, h)

    //shift the viewport away from the region to expose accidental world transforms
    m.words(rasterPage, outer, outer, apiSurfaceExtent, apiSurfaceExtent)

    if m.gpiSetPageViewport(params{h, rasterPage}) != pmTrue {
        t.Fatal("could not move the page viewport")
    }

    if m.invoke(trapAddress(box), h, ring, rasterPage) != regionComplex || m.gpiRect(rasterPage) != bounds ||
        m.invoke(trapAddress(box), h, solid, rasterPage) != regionRectangle || m.gpiRect(rasterPage) != bounds ||
        m.invoke(trapAddress(box), h, empty, rasterPage) != regionEmpty || m.gpiRect(rasterPage) != (image.Rectangle{}) {
        t.Fatal("region bounds or complexity did not match the device rectangles")
    }

    if m.invoke(trapAddress(equal), h, solid, ring) != regionNotEqual ||
        m.invoke(trapAddress(equal), h, empty, empty) != regionEqual {
        t.Fatal("region equality ignored the hole or rejected the same empty handle")
    }

    for _, test := range []struct {
        pel  image.Point
        want int
    }{
        {bounds.Min, regionPointInside},
        {image.Pt(-outer, outer), regionPointOutside},
        {image.Pt(outer, -outer), regionPointOutside},
        {hole.Min, regionPointOutside},
        {hole.Max, regionPointInside},
    } {
        m.words(rasterPage, test.pel.X, test.pel.Y)

        if got := m.invoke(trapAddress(point), h, ring, rasterPage); got != test.want {
            t.Fatalf("point %v returned %d, want %d", test.pel, got, test.want)
        }
    }

    //the left side crosses all three horizontal bands
    side := image.Rect(-outer, -outer, -inner, outer)
    adjacent := bounds.Add(image.Pt(bounds.Dx(), 0))

    for _, test := range []struct {
        rect image.Rectangle
        want int
    }{
        {side, regionRectInside},
        {hole, regionRectOutside},
        {adjacent, regionRectOutside},
        {bounds, regionRectPartial},
    } {
        m.putGPIRect(rasterPage, test.rect)

        if got := m.invoke(trapAddress(rect), h, ring, rasterPage); got != test.want {
            t.Fatalf("rectangle %v returned %d, want %d", test.rect, got, test.want)
        }
    }
}

// TestRegionQueryEquality compares the same L shape tiled two ways and
// its mirror image, which has the same area and bounding rectangle.
func TestRegionQueryEquality(t *testing.T) {
    const (
        edge  = 12 // Outer size of the L in device pels.
        width = 3  // Thickness of either stroke.
    )

    m := newAPIMachine(t)
    h := m.clientHWND
    bottom := image.Rect(0, 0, edge, width)
    left := image.Rect(0, 0, width, edge)
    right := image.Rect(edge - width, 0, edge, edge)
    horizontal := makeQueryRegion(t, m, h, bottom, left)
    vertical := makeQueryRegion(t, m, h, left, bottom)
    mirror := makeQueryRegion(t, m, h, bottom, right)
    before := slices.Clone(m.regionParts(horizontal))

    if slices.Equal(before, m.regionParts(vertical)) ||
        m.gpiEqualRegion(params{h, horizontal, vertical}) != regionEqual ||
        m.gpiEqualRegion(params{h, horizontal, mirror}) != regionNotEqual ||
        !slices.Equal(before, m.regionParts(horizontal)) {
        t.Fatal("equality depended on tiling, ignored a reflection or changed the original region")
    }

    //both axes can span the full difference of two signed LONGs
    full := image.Rect(math.MinInt32, math.MinInt32, math.MaxInt32, math.MaxInt32)
    large := makeQueryRegion(t, m, h, full)

    m.putGPIRect(rasterPage, full)

    if m.gpiRectInRegion(params{h, large, rasterPage}) != regionRectInside ||
        m.gpiRectInRegion(params{h, horizontal, rasterPage}) != regionRectPartial {
        t.Fatal("full-range device coordinates lost rectangle coverage")
    }
}

// TestRegionQueryFailures checks selection in a different PS, stale handles,
// reversed bounds and page-crossing buffers without partial output.
func TestRegionQueryFailures(t *testing.T) {
    const (
        truncated = bitmapTestInvalid - dwordBytes // Only one LONG remains mapped.
        marker    = 0x12345678                     // Detect a partial RECTL write.
    )

    m := newAPIMachine(t)
    h := m.winGetPS(params{m.clientHWND})
    other := m.winGetPS(params{m.clientHWND})
    bounds := image.Rect(1, 2, 3, 4) // Distinct edges expose a reordered or partial write.
    id := makeQueryRegion(t, m, h, bounds)
    empty := makeQueryRegion(t, m, h)

    if h == other || m.gpiSetClipRegion(params{other, id}) != regionRectangle {
        t.Fatal("could not select the region into a second PS")
    }

    m.words(rasterPage, marker)

    checkGPIError(t, m, m.gpiPtInRegion(params{h, id, rasterPage}), regionError, pmerrRegionIsClip)
    checkGPIError(t, m, m.gpiRectInRegion(params{h, id, rasterPage}), regionError, pmerrRegionIsClip)
    checkGPIError(t, m, m.gpiQueryRegionBox(params{h, id, rasterPage}), regionError, pmerrRegionIsClip)
    checkGPIError(t, m, m.gpiEqualRegion(params{h, id, empty}), regionError, pmerrRegionIsClip)
    checkGPIError(t, m, m.gpiEqualRegion(params{h, empty, id}), regionError, pmerrRegionIsClip)

    if m.word(rasterPage) != marker || m.gpiSetClipRegion(params{other, nullHandle}) != regionRectangle ||
        m.gpiQueryRegionBox(params{h, id, rasterPage}) != regionRectangle || m.gpiRect(rasterPage) != bounds {
        t.Fatal("querying a selected region changed its bounds or the output buffer")
    }

    m.words(truncated, marker)
    m.words(rasterPage, bounds.Max.X, bounds.Min.Y, bounds.Min.X, bounds.Max.Y)

    checkGPIError(t, m, m.gpiPtInRegion(params{nullHandle, id, rasterPage}), regionError, pmerrInvHPS)
    checkGPIError(t, m, m.gpiPtInRegion(params{h, id, truncated}), regionError, pmerrParameterRange)
    checkGPIError(t, m, m.gpiRectInRegion(params{h, id, truncated}), regionError, pmerrInvRect)
    checkGPIError(t, m, m.gpiRectInRegion(params{h, id, rasterPage}), regionError, pmerrInvRect)
    checkGPIError(t, m, m.gpiQueryRegionBox(params{h, id, truncated}), regionError, pmerrInvRect)

    if m.word(truncated) != marker || m.gpiDestroyRegion(params{h, id}) != pmTrue {
        t.Fatal("a failing query partially wrote the box or destroyed the region")
    }

    checkGPIError(t, m, m.gpiEqualRegion(params{h, empty, id}), regionError, pmerrInvRegion)
    checkGPIError(t, m, m.gpiQueryRegionBox(params{h, id, rasterPage}), regionError, pmerrInvRegion)
}

// TestRegionQueryOwner checks that a dialog can compare device regions
// from two windows without activating or modifying the owner.
func TestRegionQueryOwner(t *testing.T) {
    m := newAPIMachine(t)
    owner := m.winGetPS(params{m.clientHWND})
    bounds := m.clientRect(m.clientHWND)
    original := makeQueryRegion(t, m, owner, bounds)

    m.pushFrame()

    dialog := m.Presentation
    h := m.winGetPS(params{m.clientHWND})
    copyID := makeQueryRegion(t, m, h, bounds)

    if callOrdinal(t, m, "PMGPI.388", h, original, copyID) != regionEqual ||
        callOrdinal(t, m, "PMGPI.481", owner, copyID, rasterPage) != regionRectangle ||
        m.gpiRect(rasterPage) != bounds || m.Presentation != dialog {
        t.Fatal("a cross-window query lost a region or activated its owner")
    }

    if callOrdinal(t, m, "PMGPI.516", owner, original, nullPointer) != regionRectangle {
        t.Fatal("could not select the original region in the owner")
    }

    result := callOrdinal(t, m, "PMGPI.388", h, copyID, original)

    checkGPIError(t, m, result, regionError, pmerrRegionIsClip)
}
