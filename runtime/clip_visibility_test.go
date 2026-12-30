package pm

import (
    "image"
    "math"
    "slices"
    "testing"
)

// pointVisibilityError and rectVisibilityError are the failed LONG
// results for the two distinct PMGPI.H visibility queries.
const (
    pointVisibilityError = 0 // PVIS_ERROR
    rectVisibilityError  = 0 // RVIS_ERROR
)

// TestClipVisibilityGuest checks inclusive world edges, a sheared exclusion
// and a translated device origin through the guest's actual import traps.
func TestClipVisibilityGuest(t *testing.T) {
    //zero-based slots in the guest import table
    const (
        exclude = iota
        offset
        point
        rectangle
    )

    const (
        origin = 8 // Device translation, independent of the displacement.
        shear  = 1 // Move one pel right per row.
        first  = 1 // Inclusive lower world coordinate of the cutout.
        last   = 3 // Inclusive upper world coordinate of the cutout.
        shiftX = last - first + 1
        shiftY = -1 // Move down one world unit while moving right.
    )

    m := newCallbackMachine(t, []byte{nearReturn})
    m.Image.Imports = []string{"PMGPI.391", "PMGPI.405", "PMGPI.420", "PMGPI.495"}
    m.sizes[m.clientHWND] = pair{apiSurfaceExtent, apiSurfaceExtent}

    m.bindImports(m.Image.Imports)

    h := m.winGetPS(params{m.clientHWND})
    cut := image.Rect(first, first, last, last)
    moved := cut.Add(image.Pt(shiftX, shiftY))

    //x' = x + y + origin, y' = y + origin
    space := m.space(h)
    space.model.yx = shear
    space.model.dx, space.model.dy = origin, origin

    m.words(rasterPage, shiftX, shiftY)

    if m.invoke(trapAddress(offset), h, rasterPage) != regionRectangle ||
        m.gpiQueryClipRegion(params{h}) != nullHandle {
        t.Fatal("a displacement created a clip in an unrestricted PS")
    }

    m.putGPIRect(rasterPage, cut)

    if m.invoke(trapAddress(exclude), h, rasterPage) != regionComplex ||
        m.invoke(trapAddress(rectangle), h, rasterPage) != rectInvisible ||
        m.invoke(trapAddress(point), h, rasterPage) != pointInvisible ||
        m.invoke(trapAddress(point), h, rasterPage + pointBytes) != pointInvisible {
        t.Fatal("the sheared cutout did not remove its entire inclusive outline")
    }

    id := m.gpiQueryClipRegion(params{h})

    //the adjacent point is inside the bounding box but outside the sheared cut
    m.words(rasterPage, last, first, last + 1, first)

    if id == nullHandle || m.invoke(trapAddress(rectangle), h, rasterPage) != rectPartial ||
        m.invoke(trapAddress(point), h, rasterPage + pointBytes) != pointVisible {
        t.Fatal("the test used a bounding box or ignored an inclusive endpoint")
    }

    m.words(rasterPage, shiftX, shiftY)

    if m.invoke(trapAddress(offset), h, rasterPage) != regionComplex ||
        m.gpiQueryClipRegion(params{h}) != id {
        t.Fatal("moving a complex clip changed its handle or lost the cutout")
    }

    m.putGPIRect(rasterPage, moved)

    if m.invoke(trapAddress(rectangle), h, rasterPage) != rectInvisible {
        t.Fatal("the device translation was added to a world displacement")
    }

    m.putGPIRect(rasterPage, cut)

    if m.invoke(trapAddress(rectangle), h, rasterPage) != rectVisible ||
        m.gpiSetClipRegion(params{h, nullHandle, rasterPage}) != regionRectangle || m.word(rasterPage) != id {
        t.Fatal("the original location remained clipped or deselection lost the handle")
    }

    delta := image.Pt(shiftX + shiftY, shiftY)
    want := image.Rect(0, 0, apiSurfaceExtent, apiSurfaceExtent).Add(delta)

    if m.gpiQueryRegionBox(params{h, id, rasterPage}) != regionComplex || m.gpiRect(rasterPage) != want {
        t.Fatalf("deselected region bounds %v, want %v", m.gpiRect(rasterPage), want)
    }
}

// TestClipVisibilityLimits separates a child exclusion, graphics field and
// paint damage from the selected region. A lasting cut must affect only the
// requested pels even when the effective clip becomes empty.
func TestClipVisibilityLimits(t *testing.T) {
    const (
        childX = 12 // Left edge of a child covering part of the field.
        width  = 4  // Width of the child in device pels.
        right  = childX + width
        top    = 10 // Exclusive top of the paint damage.
    )

    m := newAPIMachine(t)
    parent, child := m.clientHWND, m.next()
    m.parents[child] = parent
    m.origins[child] = pair{childX, 0}
    m.sizes[child] = pair{width, top}
    m.values[pair{parent, qwlStyle}] = wsVisible | wsClipChildren
    m.values[pair{child, qwlStyle}] = wsVisible
    h := m.winGetPS(params{parent})
    whole := m.clientRect(parent)
    id := makeQueryRegion(t, m, h, whole)
    damage := image.Rect(0, 0, right + width, top)

    if m.gpiSetClipRegion(params{h, id}) != regionRectangle ||
        m.beginPaintClip(parent, h, []image.Rectangle{damage}) != h {
        t.Fatal("failed to establish the paint clip")
    }

    //the inclusive field ends over the child and starts inside the damage
    m.words(rasterPage, width, 0, right - 1, top)

    if m.gpiSetGraphicsField(params{h, rasterPage}) != pmTrue {
        t.Fatal("failed to set the test field")
    }

    for _, test := range []struct {
        pel  image.Point
        want int
    }{
        {image.Pt(width, 0), pointVisible},
        {image.Pt(width - 1, 0), pointInvisible},
        {image.Pt(childX, 0), pointInvisible},
        {image.Pt(width, top), pointInvisible},
    } {
        m.words(rasterPage, test.pel.X, test.pel.Y)

        if got := m.gpiPtVisible(params{h, rasterPage}); got != test.want {
            t.Fatalf("point %v returned %d, want %d", test.pel, got, test.want)
        }
    }

    m.words(rasterPage, width, 0, childX, top - 1)

    if m.gpiRectVisible(params{h, rasterPage}) != rectPartial {
        t.Fatal("the child did not clip the last column")
    }

    m.words(rasterPage, width, 0, childX - 1, top - 1)

    if m.gpiRectVisible(params{h, rasterPage}) != rectVisible ||
        m.gpiExcludeClipRectangle(params{h, rasterPage}) != regionEmpty ||
        m.gpiRectVisible(params{h, rasterPage}) != rectInvisible {
        t.Fatal("a cutout did not remove the final visible pels")
    }

    if !m.endPaintClip(h) || m.gpiSetClipRegion(params{h, nullHandle}) != regionRectangle ||
        m.gpiQueryRegionBox(params{h, id, rasterPage}) != regionComplex || m.gpiRect(rasterPage) != whole {
        t.Fatal("temporary limits changed the application region's bounds")
    }

    m.words(rasterPage, childX, 0, right, top)

    if m.gpiRectInRegion(params{h, id, rasterPage}) != regionRectInside {
        t.Fatal("the child exclusion leaked into the application region")
    }
}

// TestClipVisibilityBitmap checks a shifted, scaled viewport on a memory
// bitmap, a one-pel world rectangle and a selected empty region.
func TestClipVisibilityBitmap(t *testing.T) {
    const (
        scale  = 2 // Two device pels per page unit.
        world  = 1 // Maps to the final bitmap pel on both axes.
        origin = bitmapTestWidth - 1 - world * scale
    )

    m := newAPIMachine(t)
    h, _ := bitmapTestSpace(t, m, bitmapBGR)
    size := m.space(h).size

    m.words(rasterPage, origin, 0, origin + scale * size[0], scale * size[1])

    if m.gpiSetPageViewport(params{h, rasterPage}) != pmTrue {
        t.Fatal("could not set the memory viewport")
    }

    m.words(rasterPage, world, world, world, world)

    if m.gpiPtVisible(params{h, rasterPage}) != pointVisible ||
        m.gpiRectVisible(params{h, rasterPage}) != rectVisible {
        t.Fatal("the single-pel rectangle at the bitmap edge was clipped")
    }

    m.words(rasterPage, world, world, world + 1, world)

    if m.gpiPtVisible(params{h, rasterPage + pointBytes}) != pointInvisible ||
        m.gpiRectVisible(params{h, rasterPage}) != rectPartial {
        t.Fatal("visibility extended beyond the selected bitmap")
    }

    empty := makeQueryRegion(t, m, h)

    if m.gpiSetClipRegion(params{h, empty}) != regionEmpty ||
        m.gpiOffsetClipRegion(params{h, rasterPage}) != regionEmpty ||
        m.gpiPtVisible(params{h, rasterPage}) != pointInvisible ||
        m.gpiRectVisible(params{h, rasterPage}) != rectInvisible {
        t.Fatal("a selected empty region was treated as unrestricted")
    }
}

// TestClipVisibilityFailures verifies guest pointer checks, invalid extents
// and overflow during both vector transformation and the final band move.
func TestClipVisibilityFailures(t *testing.T) {
    const (
        truncated = bitmapTestInvalid - dwordBytes // Only the first LONG is mapped.
        scale     = 2                              // A positive maximum LONG overflows when doubled.
        step      = 1                              // Shift the second rectangle beyond the LONG range.
    )

    m := newAPIMachine(t)
    h := m.clientHWND
    first := image.Rect(2, 3, 5, 7) // Asymmetric interior band with room to move.
    last := first.Add(image.Pt(math.MaxInt32 - first.Max.X, 0))
    id := makeQueryRegion(t, m, h, first, last)
    before := slices.Clone(m.regionParts(id))

    if m.gpiSetClipRegion(params{h, id}) != regionComplex {
        t.Fatal("could not select the overflow fixture")
    }

    if m.gpiBeginPath(params{h, pathIdentifier}) != pmTrue {
        t.Fatal("could not begin the test path")
    }

    checkGPIError(t, m, m.gpiPtVisible(params{h, rasterPage}), pointVisibilityError, pmerrInPath)
    checkGPIError(t, m, m.gpiRectVisible(params{h, rasterPage}), rectVisibilityError, pmerrInPath)
    checkGPIError(t, m, m.gpiExcludeClipRectangle(params{h, rasterPage}), regionError, pmerrInPath)
    checkGPIError(t, m, m.gpiIntersectClipRectangle(params{h, rasterPage}), regionError, pmerrInPath)
    checkGPIError(t, m, m.gpiOffsetClipRegion(params{h, rasterPage}), regionError, pmerrInPath)

    if m.gpiEndPath(params{h}) != pmTrue {
        t.Fatal("a rejected clip request destroyed the open path")
    }

    checkGPIError(t, m, m.gpiPtVisible(params{nullHandle, rasterPage}), pointVisibilityError, pmerrInvHPS)
    checkGPIError(t, m, m.gpiRectVisible(params{nullHandle, rasterPage}), rectVisibilityError, pmerrInvHPS)
    checkGPIError(t, m, m.gpiPtVisible(params{h, truncated}), pointVisibilityError, pmerrParameterRange)
    checkGPIError(t, m, m.gpiRectVisible(params{h, truncated}), rectVisibilityError, pmerrInvRect)
    checkGPIError(t, m, m.gpiExcludeClipRectangle(params{h, truncated}), regionError, pmerrInvRect)
    checkGPIError(t, m, m.gpiOffsetClipRegion(params{h, truncated}), regionError, pmerrParameterRange)

    m.words(rasterPage, first.Max.X, first.Min.Y, first.Min.X, first.Max.Y)

    checkGPIError(t, m, m.gpiRectVisible(params{h, rasterPage}), rectVisibilityError, pmerrInvRect)
    checkGPIError(t, m, m.gpiExcludeClipRectangle(params{h, rasterPage}), regionError, pmerrInvRect)

    m.words(rasterPage, step, 0)

    checkGPIError(t, m, m.gpiOffsetClipRegion(params{h, rasterPage}), regionError, pmerrCoordinateOverflow)

    m.space(h).model.xx = scale

    m.words(rasterPage, math.MaxInt32, 0, math.MaxInt32, 0)

    checkGPIError(t, m, m.gpiPtVisible(params{h, rasterPage}), pointVisibilityError, pmerrInvCoordinate)
    checkGPIError(t, m, m.gpiRectVisible(params{h, rasterPage}), rectVisibilityError, pmerrInvCoordinate)
    checkGPIError(t, m, m.gpiOffsetClipRegion(params{h, rasterPage}), regionError, pmerrCoordinateOverflow)

    if m.gpiQueryClipRegion(params{h}) != id || !slices.Equal(before, m.regionParts(id)) {
        t.Fatal("a failed operation changed part of the selection")
    }
}

// TestClipVisibilityBudget rejects excessive fragments and a shear whose
// intersection with the selected columns exceeds the comparison budget.
func TestClipVisibilityBudget(t *testing.T) {
    const (
        pitch  = 2 // Alternate visible columns with single-pel gaps.
        width  = maxRegionParts * pitch
        middle = 1 // Excluding this interior row splits every column.
        rows   = maxRegionComparisons / maxRegionParts + 1
        shear  = 1 // Each row moves one pel to the right.
    )

    m := newAPIMachine(t)
    h, id := m.clientHWND, m.next()
    m.sizes[h] = pair{width, rows}
    columns := make([]image.Rectangle, maxRegionParts)

    for i := range columns {
        x := i * pitch
        columns[i] = image.Rect(x, 0, x + 1, rows)
    }

    m.replaceRegion(id, slices.Clone(columns))
    m.gpiSetClipRegion(params{h, id})
    m.words(rasterPage, 0, middle, width - 1, middle)

    checkGPIError(t, m, m.gpiExcludeClipRectangle(params{h, rasterPage}), regionError, pmerrResourceDepletion)

    m.space(h).model.yx = shear

    m.words(rasterPage, 0, 0, width - 1, rows - 1)

    checkGPIError(t, m, m.gpiRectVisible(params{h, rasterPage}), rectVisibilityError, pmerrResourceDepletion)

    if m.gpiQueryClipRegion(params{h}) != id || !slices.Equal(m.regionParts(id), columns) {
        t.Fatal("a rejected operation fragmented the selected clip")
    }
}
