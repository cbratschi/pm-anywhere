package pm

import (
    "image"
    "testing"
)

// TestGraphicsBoundary measures model-space output independently of the
// device viewport and verifies that a hidden primitive changes no pixels.
func TestGraphicsBoundary(t *testing.T) {
    const (
        in  = rasterPage
        out = rasterPage + 64
    )

    m := newAPIMachine(t)
    h := m.clientHWND

    m.words(in, 2, 4)
    m.words(in + 8, 0, 0, 128, 128)

    if callOrdinal(t, m, "PMGPI.564", h, out, 0, in) == 0 ||
        callOrdinal(t, m, "PMGPI.538", h, 9, out, 0) == 0 ||
        callOrdinal(t, m, "PMGPI.540", h, in + 8) == 0 ||
        callOrdinal(t, m, "PMGPI.521", h, displayControl, drawControlOff) == 0 ||
        callOrdinal(t, m, "PMGPI.521", h, boundaryControl, drawControlOn) == 0 {
        t.Fatal("could not set up boundary measurement")
    }

    m.words(in, 1, 3, 10, 7)
    m.gpiMove(params{h, in})
    m.gpiBox(params{h, drawFill, in + pointBytes})

    if callOrdinal(t, m, "PMGPI.428", h, out) == 0 ||
        m.gpiRect(out) != image.Rect(3, 7, 12, 11) || m.surface.dirty {
        t.Fatalf("unexpected model bounds or visible output %v", m.gpiRect(out))
    }

    if callOrdinal(t, m, "PMGPI.497", h) == 0 ||
        callOrdinal(t, m, "PMGPI.428", h, out) == 0 ||
        m.gpiRect(out).Max != image.Pt(-1, -1) {
        t.Fatal("empty boundary must have reversed limits")
    }

    m.gpiSetColor(params{h, clrRed})
    m.gpiSetDrawControl(params{h, displayControl, drawControlOn})
    m.gpiMove(params{h, in})
    m.gpiBox(params{h, drawFill, in + pointBytes})

    if m.surface.image.RGBAAt(6, 63 - 14) != rasterColor(0xff0000) ||
        m.surface.image.RGBAAt(5, 63 - 14).A != 0 {
        t.Fatal("viewport was not applied to the visible drawing")
    }
}

// TestRegionCutout checks a translated hole and an in-place difference.
// Querying and painting must both preserve the excluded interior.
func TestRegionCutout(t *testing.T) {
    const (
        in  = rasterPage
        out = rasterPage + 128
    )

    m := newAPIMachine(t)
    h := m.clientHWND

    m.words(in, 0, 0, 20, 20, 2, 2, 12, 12, 3, 3)

    region := m.gpiCreateRegion(params{h, 1, in})
    hole := m.gpiCreateRegion(params{h})

    if callOrdinal(t, m, "PMGPI.546", h, hole, 1, in + 16) == 0 ||
        callOrdinal(t, m, "PMGPI.407", h, hole, in + 32) == 0 ||
        m.regions[hole] != image.Rect(5, 5, 15, 15) ||
        m.gpiCombineRegion(params{h, region, region, hole, regionDifference}) != regionComplex {
        t.Fatal("in-place region subtraction failed")
    }

    m.words(in, 1, 4, 0, 3)
    m.gpiQueryRegionRects(params{h, region, nullPointer, in, out})

    if m.word(in + 8) != 4 || m.gpiRect(out) != image.Rect(0, 0, 20, 5) {
        t.Fatal("region enumeration lost bands or direction")
    }

    m.gpiSetClipRegion(params{h, region})
    m.gpiSetColor(params{h, clrGreen})
    m.words(in, 0, 0, 30, 30)
    m.gpiMove(params{h, in})
    m.gpiBox(params{h, drawFill, in + pointBytes})

    dst := m.surface.image

    if dst.RGBAAt(10, 63 - 10).A != 0 || dst.RGBAAt(10, 63 - 22).A != 0 ||
        dst.RGBAAt(4, 63 - 10) != rasterColor(0x00ff00) ||
        dst.RGBAAt(15, 63 - 10) != rasterColor(0x00ff00) {
        t.Fatal("clipping painted a hole or lost an outer strip")
    }
}

// TestPathStrokeAndRegion converts a triangle without painting it and then
// strokes its boundary, checking both a point on the edge and one inside it.
func TestPathStrokeAndRegion(t *testing.T) {
    m := newAPIMachine(t)
    h := m.clientHWND

    const triangleEdges = 3 // The starting point is consumed by GpiMove.

    m.words(rasterPage, 5, 5, 25, 5, 5, 25, 5, 5)
    m.gpiSetColor(params{h, clrRed})
    m.gpiBeginPath(params{h, pathIdentifier})
    m.gpiMove(params{h, rasterPage})
    m.gpiPolyLine(params{h, triangleEdges, rasterPage + pointBytes})
    m.gpiEndPath(params{h})

    id := callOrdinal(t, m, "PMGPI.559", h, pathIdentifier, pathWinding)

    if id == 0 || m.regionType(id) != regionComplex || m.surface.dirty ||
        callOrdinal(t, m, "PMGPI.554", h, pathIdentifier) == 0 {
        t.Fatal("path bracket painted early or lost its geometry")
    }

    dst := m.surface.image

    if dst.RGBAAt(10, 63 - 5) != rasterColor(0xff0000) ||
        dst.RGBAAt(10, 63 - 10).A != 0 {
        t.Fatal("stroke did not follow the triangle boundary")
    }

    m.gpiPaintRegion(params{h, id})

    if dst.RGBAAt(10, 63 - 10) != rasterColor(0xff0000) ||
        dst.RGBAAt(22, 63 - 22).A != 0 {
        t.Fatal("a triangular region became a bounding rectangle")
    }
}

// TestArcPositions verifies the sweep direction, current point and connector
// of point and partial arcs on the bottom-up guest coordinate system.
func TestArcPositions(t *testing.T) {
    m := newAPIMachine(t)
    h := m.clientHWND
    dst := m.surface.image

    m.gpiSetColor(params{h, clrBlue})
    m.words(rasterPage, 5, 15, 15, 25, 25, 15, 15, 15)
    m.gpiMove(params{h, rasterPage})

    if callOrdinal(t, m, "PMGPI.412", h, rasterPage + 8) == 0 ||
        m.positions[h] != (pair{25, 15}) ||
        dst.RGBAAt(15, 63 - 25) != rasterColor(0x0000ff) || dst.RGBAAt(15, 63 - 5).A != 0 {
        t.Fatal("three-point arc missed its intermediate or final point")
    }

    if callOrdinal(t, m, "PMGPI.612", h, rasterPage + 24, 6 << 16, 0, -90 << 16) == 0 ||
        m.positions[h] != (pair{15, 9}) ||
        dst.RGBAAt(23, 63 - 15) != rasterColor(0x0000ff) ||
        dst.RGBAAt(15, 63 - 9) != rasterColor(0x0000ff) {
        t.Fatal("partial arc failed to connect, sweep clockwise or advance its endpoint")
    }
}
