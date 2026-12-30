package pm

import (
    "bytes"
    "image"
    "slices"
    "testing"
)

// TestRegionEnumerationGuest exercises the count-only and array forms of
// GpiQueryRegionRects through an x86 import. The L shape crosses a seam
// at y = 0, including when the bound is completely covered.
func TestRegionEnumerationGuest(t *testing.T) {
    const (
        query      = 0 // First import in this test program.
        control    = bitmapTestPoints
        bound      = control + regionControlBytes
        out        = bound + rectBytes
        staleStart = 8         // A previous cursor beyond the last rectangle.
        unused     = 0         // A count-only caller has no array or ordering.
        sentinel   = 0xdefaced // Detect an unchanged crcReturned field.
        oneBound   = 1         // One completely covered rectangle.
        none       = 0         // No rectangle intersects the bound.
    )

    m := newCallbackMachine(t, []byte{nearReturn})
    m.Image.Imports = []string{"PMGPI.587"}

    m.bindImports(m.Image.Imports)

    h := m.winGetPS(params{m.clientHWND})
    parts := []image.Rectangle{image.Rect(-6, -6, 8, 0), image.Rect(-6, 0, 0, 9)}
    id := makeQueryRegion(t, m, h, parts...)
    entry := trapAddress(query)

    m.words(control, staleStart, unused, sentinel, unused)

    if m.invoke(entry, h, id, nullPointer, control, nullPointer) != pmTrue ||
        m.word(control) != firstRegionRect || m.word(control + regionCapacityOffset) != unused ||
        m.word(control + regionReturnedOffset) != len(parts) {
        t.Fatal("the full count depended on a prior cursor or output capacity")
    }

    inside := image.Rect(-5, -1, -2, 1)
    outside := image.Rect(0, 0, 5, 5)
    partial := image.Rect(-5, -1, 1, 2)

    for _, test := range []struct {
        rect  image.Rectangle
        class int
        count int
    }{
        {inside, regionRectInside, oneBound},
        {outside, regionRectOutside, none},
        {partial, regionRectPartial, len(parts)},
    } {
        m.putGPIRect(bound, test.rect)
        m.words(control, staleStart, unused, sentinel, unused)

        if m.invoke(entry, h, id, bound, control, nullPointer) != pmTrue ||
            m.word(control) != firstRegionRect || m.word(control + regionCapacityOffset) != test.class ||
            m.word(control + regionReturnedOffset) != test.count || m.gpiRect(bound) != test.rect {
            t.Fatalf("wrong RGNRECT count or coverage for %v", test.rect)
        }

        if test.count == none {
            continue
        }

        m.words(control, firstRegionRect, test.count, sentinel, regionLeftBottom)

        if m.invoke(entry, h, id, bound, control, out) != pmTrue ||
            m.word(control + regionReturnedOffset) != test.count ||
            m.word(control + regionCapacityOffset) != test.count {
            t.Fatalf("array query disagrees with count for %v", test.rect)
        }

        if test.class == regionRectInside {
            if m.gpiRect(out) != inside {
                t.Fatal("the covered bound was split at an internal seam")
            }
        } else if m.gpiRect(out) != partial.Intersect(parts[0]) ||
            m.gpiRect(out + rectBytes) != partial.Intersect(parts[1]) {
            t.Fatal("a partial query returned unclipped region bands")
        }
    }
}

// TestRegionEnumerationPages walks the same disjoint bands in all four
// leading-edge orders. The upper pair share a top edge and the lower pair
// share a bottom edge, so the secondary order differs in each direction.
func TestRegionEnumerationPages(t *testing.T) {
    const (
        control   = bitmapTestPoints
        out       = control + regionControlBytes
        pageSize  = 2 // Two complete pages precede the terminal empty page.
        restart   = 0 // REGN05 resets ircStart to zero before reading again.
        noResults = 0 // No rectangles remain.
    )

    m := newAPIMachine(t)
    h := m.clientHWND
    topLeft := image.Rect(-8, 1, -3, 10)
    topRight := image.Rect(2, 5, 7, 10)
    bottomLeft := image.Rect(-8, -6, -3, -2)
    bottomRight := image.Rect(2, -6, 7, -1)
    id := makeQueryRegion(t, m, h, bottomLeft, topRight, bottomRight, topLeft)
    saved := slices.Clone(m.regionParts(id))
    args := params{h, id, nullPointer, control, out}

    if m.gpiBeginPath(params{h, pathIdentifier}) != pmTrue {
        t.Fatal("could not open a path for the permitted enumeration")
    }

    for _, test := range []struct {
        direction int
        want      []image.Rectangle
    }{
        {regionLeftTop, []image.Rectangle{topLeft, topRight, bottomRight, bottomLeft}},
        {regionRightTop, []image.Rectangle{topRight, topLeft, bottomRight, bottomLeft}},
        {regionLeftBottom, []image.Rectangle{bottomLeft, bottomRight, topLeft, topRight}},
        {regionRightBottom, []image.Rectangle{bottomRight, bottomLeft, topLeft, topRight}},
    } {
        m.words(control, restart, pageSize, noResults, test.direction)

        for start := 0; start < len(test.want); start += pageSize {
            if m.gpiQueryRegionRects(args) != pmTrue ||
                m.word(control + regionReturnedOffset) != pageSize ||
                m.word(control) != firstRegionRect + start + pageSize {
                t.Fatalf("direction %d failed at page offset %d", test.direction, start)
            }

            for i, r := range test.want[start : start + pageSize] {
                if got := m.gpiRect(out + i * rectBytes); got != r {
                    t.Fatalf("direction %d rectangle %d was %v, want %v", test.direction, start + i, got, r)
                }
            }
        }

        if m.gpiQueryRegionRects(args) != pmTrue || m.word(control + regionReturnedOffset) != noResults ||
            m.word(control + regionDirectionOffset) != test.direction || !slices.Equal(saved, m.regionParts(id)) {
            t.Fatal("the final page wrapped around or reordered the original region")
        }
    }
}

// TestRegionEnumerationFailures requires a complete control and writable
// output range before returning even the first rectangle or changing a count.
func TestRegionEnumerationFailures(t *testing.T) {
    const (
        control   = bitmapTestPoints
        bound     = control + regionControlBytes
        out       = bitmapTestInvalid - rectBytes // Only the first output rectangle fits.
        truncated = bitmapTestInvalid - dwordBytes
        marker    = 0x13572468 // Unchanged crcReturned after a failure.
        badOrder  = regionRightBottom + 1
        noRoom    = 0 // Below the required output capacity.
    )

    m := newAPIMachine(t)
    h := m.clientHWND
    parts := []image.Rectangle{image.Rect(1, 2, 3, 4), image.Rect(6, 7, 8, 9)}
    id := makeQueryRegion(t, m, h, parts...)
    before := image.Rect(-10, -9, -8, -7)
    args := params{h, id, nullPointer, control, out}

    m.putGPIRect(out, before)
    m.words(control, firstRegionRect, len(parts), marker, regionLeftTop)

    saved := m.read(control, regionControlBytes)

    checkGPIError(t, m, m.gpiQueryRegionRects(args), pmFalse, pmerrInvRect)
    checkGPIError(t, m, m.gpiQueryRegionRects(params{h, id, truncated, control}), pmFalse, pmerrInvRect)
    checkGPIError(t, m, m.gpiQueryRegionRects(params{h, id, nullPointer, truncated}), pmFalse, pmerrInvRegionControl)
    checkGPIError(t, m, m.gpiQueryRegionRects(params{nullHandle, id, nullPointer, control}), pmFalse, pmerrInvHPS)
    checkGPIError(t, m, m.gpiQueryRegionRects(params{h, nullHandle, nullPointer, control}), pmFalse, pmerrInvRegion)

    m.words(bound, before.Max.X, before.Min.Y, before.Min.X, before.Max.Y)

    checkGPIError(t, m, m.gpiQueryRegionRects(params{h, id, bound, control}), pmFalse, pmerrInvRect)

    m.gpiSetClipRegion(params{h, id})

    checkGPIError(t, m, m.gpiQueryRegionRects(args), pmFalse, pmerrRegionIsClip)

    m.gpiSetClipRegion(params{h, nullHandle})

    if m.gpiRect(out) != before || !bytes.Equal(m.read(control, regionControlBytes), saved) {
        t.Fatal("a failed enumeration changed the control or a writable prefix")
    }

    m.words(control, firstRegionRect, minRegionCapacity, marker, badOrder)

    checkGPIError(t, m, m.gpiQueryRegionRects(args), pmFalse, pmerrInvRegionControl)

    m.words(control, firstRegionRect, noRoom, marker, regionLeftTop)

    checkGPIError(t, m, m.gpiQueryRegionRects(args), pmFalse, pmerrInvRegionControl)

    if m.gpiRect(out) != before || m.word(control + regionReturnedOffset) != marker {
        t.Fatal("invalid control data changed the array or crcReturned")
    }
}
