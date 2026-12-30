package pm

import (
    "image"
    "math"
    "testing"
)

// TestClipWorldBox checks GPI2 topics 1346 and 1349. Inverting only the
// corners of the device bounding box would include pels between the bands.
func TestClipWorldBox(t *testing.T) {
    const (
        address = rasterPage
        shear   = 1  // Device x equals world x plus world y.
        reverse = -1 // Reverse the vertical axis around the origin.
        offset  = 8  // Translate the mirrored axis into the bitmap.
        unit    = 1  // Identity scale.
    )

    m := newAPIMachine(t)
    h := m.clientHWND
    space := m.space(h)
    clip := makeQueryRegion(t, m, h, image.Rect(2, 1, 5, 2), image.Rect(5, 4, 8, 5))

    if m.gpiSetClipRegion(params{h, clip}) != regionComplex {
        t.Fatal("missing disjoint device bands")
    }

    space.model = affine{xx: unit, yx: shear, yy: unit}
    want := image.Rect(1, 1, 3, 4)

    if m.gpiQueryClipBox(params{h, address}) != regionComplex || m.gpiRect(address) != want {
        t.Fatal("world bounds included nonexistent device corners", m.gpiRect(address), want)
    }

    space.model = affine{xx: unit, yy: reverse, dy: offset}
    want = image.Rect(2, 4, 7, 7)

    if m.gpiQueryClipBox(params{h, address}) != regionComplex || m.gpiRect(address) != want {
        t.Fatal("mirrored inclusive box", m.gpiRect(address), want)
    }

    if m.gpiSetClipRegion(params{h, nullHandle}) != regionRectangle ||
        m.gpiQueryRegionBox(params{h, clip, address}) != regionComplex ||
        m.gpiRect(address) != image.Rect(2, 1, 8, 5) {
        t.Fatal("the world query mutated the device region")
    }
}

// TestClipWorldLimits distinguishes a one-pel box from a null region and
// checks that failed inverse transforms leave the caller's RECTL untouched.
func TestClipWorldLimits(t *testing.T) {
    const (
        address = rasterPage
        unit    = 1             // Identity scale.
        origin  = math.MinInt32 // Undoing this translation exceeds LONG.
    )

    m := newAPIMachine(t)
    h := m.clientHWND
    selected := makeQueryRegion(t, m, h, image.Rect(3, 6, 4, 7))
    empty := makeQueryRegion(t, m, h)
    point := image.Pt(3, 6)
    single := image.Rectangle{Min: point, Max: point}

    if m.gpiSetClipRegion(params{h, selected}) != regionRectangle ||
        m.gpiQueryClipBox(params{h, address}) != regionRectangle || m.gpiRect(address) != single {
        t.Fatal("one pel did not have equal endpoints", m.gpiRect(address))
    }

    space := m.space(h)
    space.model = affine{xx: unit, yy: unit, dx: origin}

    checkGPIError(t, m, m.gpiQueryClipBox(params{h, address}), regionError, pmerrCoordinateOverflow)

    space.model = affine{}

    checkGPIError(t, m, m.gpiQueryClipBox(params{h, address}), regionError, pmerrCoordinateOverflow)

    space.model = identityTransform

    if m.gpiRect(address) != single || m.gpiSetClipRegion(params{h, empty}) != regionEmpty ||
        m.gpiQueryClipBox(params{h, address}) != regionEmpty {
        t.Fatal("failed query wrote output or an empty query failed")
    }

    r := m.gpiRect(address)

    if r.Max.X >= r.Min.X || r.Max.Y >= r.Min.Y {
        t.Fatal("null clip needs reversed coordinates on both axes", r)
    }
}
