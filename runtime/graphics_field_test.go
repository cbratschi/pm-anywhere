package pm

import (
    "image"
    "testing"
)

// TestGraphicsField exercises an inclusive graphics field independent of
// the selected device region. A viewport change projects the original field.
func TestGraphicsField(t *testing.T) {
    const (
        field       = bitmapTestPoints
        clip        = field + rectBytes
        viewport    = clip + rectBytes
        regionCount = 1 // A single half-open device rectangle.
        scale       = 2 // Two presentation device pixels per page unit.
        offsetX     = 4
        offsetY     = 6
        lineY       = 1
        deviceY     = offsetY + scale * lineY
    )

    m := newAPIMachine(t)
    h := m.clientHWND
    bounds := image.Rect(1, lineY, 3, 2)
    area := image.Rect(7, deviceY, 12, deviceY + scale)

    m.putGPIRect(field, bounds)
    m.putGPIRect(clip, area)
    m.words(viewport, offsetX, offsetY, offsetX + scale * apiSurfaceExtent, offsetY + scale * apiSurfaceExtent)

    if callOrdinal(t, m, "PMGPI.526", h, field) != pmTrue || m.simpleRaster(h) ||
        callOrdinal(t, m, "PMGPI.540", h, viewport) != pmTrue {
        t.Fatal("the worker fast path ignored a graphics field")
    }

    region := callOrdinal(t, m, "PMGPI.370", h, regionCount, clip)

    if region == nullHandle || callOrdinal(t, m, "PMGPI.516", h, region) != regionRectangle ||
        callOrdinal(t, m, "PMGPI.454", h, bitmapTestOut) != pmTrue || m.gpiRect(bitmapTestOut) != bounds {
        t.Fatal("changing the viewport or region changed the page field")
    }

    //the inclusive right edge at page x=3 becomes device x=10
    want := image.Rect(area.Min.X, deviceY, offsetX + scale * bounds.Max.X + 1, area.Max.Y)

    //inverse mapping sends device pels (7,8) and (10,9) to (1.5,1)
    //and (3,1.5). Convert each final coordinate with PM point rounding
    world := image.Rect(2, 1, 3, 2)
    device, complexity := m.effectiveClip(h)

    if complexity != regionRectangle || device != want ||
        callOrdinal(t, m, "PMGPI.435", h, bitmapTestOut) != regionRectangle ||
        m.gpiRect(bitmapTestOut) != world {
        t.Fatalf("clip is %v in device and %v in world coordinates", device, m.gpiRect(bitmapTestOut))
    }

    m.words(bitmapTestPoints, 0, lineY, 5, lineY)

    if callOrdinal(t, m, "PMGPI.517", h, clrRed) != pmTrue ||
        callOrdinal(t, m, "PMGPI.404", h, bitmapTestPoints) != pmTrue ||
        callOrdinal(t, m, "PMGPI.398", h, bitmapTestPoints + pointBytes) != pmTrue {
        t.Fatal("failed to draw through both clipping objects")
    }

    for x := range apiSurfaceExtent {
        pixel := packedRGB(m.surface.image.At(x, apiSurfaceExtent - 1 - deviceY))

        if (pixel == bitmapTestRed) != image.Pt(x, deviceY).In(want) {
            t.Fatalf("unexpected clipped line at x=%d, RGB %#x", x, pixel)
        }
    }
}

// TestGraphicsFieldState checks degenerate fields, reversed coordinates,
// save/restore, and the two different reset levels in the GPI reference.
func TestGraphicsFieldState(t *testing.T) {
    const (
        first = bitmapTestPoints
        next  = first + rectBytes
    )

    m := newAPIMachine(t)
    h := m.clientHWND
    point := image.Rect(2, 3, 2, 3)

    m.putGPIRect(first, point)
    m.words(next, 5, 9, 4, 10)

    if callOrdinal(t, m, "PMGPI.526", h, first) != pmTrue {
        t.Fatal("rejected an inclusive single-pel field")
    }

    checkGPIError(t, m, m.gpiSetGraphicsField(params{h, next}), pmFalse, pmerrInvGraphicsField)
    checkGPIError(t, m, m.gpiSetGraphicsField(params{h, bitmapTestInvalid}), pmFalse, pmerrParameterRange)
    checkGPIError(t, m, m.gpiQueryGraphicsField(params{nullHandle, next}), pmFalse, pmerrInvHPS)

    depth := callOrdinal(t, m, "PMGPI.501", h)

    m.words(next, -5, -8, 4, 10)

    if callOrdinal(t, m, "PMGPI.526", h, next) != pmTrue ||
        callOrdinal(t, m, "PMGPI.499", h, depth) != pmTrue ||
        callOrdinal(t, m, "PMGPI.498", h, resetAttrs) != pmTrue ||
        callOrdinal(t, m, "PMGPI.454", h, bitmapTestOut) != pmTrue ||
        m.gpiRect(bitmapTestOut) != point {
        t.Fatal("lost the graphics field across save or attribute reset")
    }

    if callOrdinal(t, m, "PMGPI.498", h, resetSegments) != pmTrue {
        t.Fatal("segment reset failed")
    }

    if _, clipped := m.drawingClip(h); clipped {
        t.Fatal("GRES_SEGMENTS kept the graphics field")
    }
}

// TestGraphicsPel uses a retained segment and transformed PS to verify
// immediate output, exact index readback, XOR, clipping and pen position.
func TestGraphicsPel(t *testing.T) {
    const (
        point   = bitmapTestPoints
        field   = point + pointBytes
        segment = 17 // Arbitrary retained segment identifier.
        xor     = 4  // FM_XOR.
        pink    = 3  // CLR_PINK, red XOR blue in the physical RGB display.
        custom  = 0x345678
    )

    m := newAPIMachine(t)
    h, id := bitmapTestSpace(t, m, bitmapBGR)

    //translate one unit so that the world origin maps to the center row
    m.spaces[h].model.dy = 1

    m.words(point, 0, 0)
    m.words(field, 0, 1, 0, 1)

    if callOrdinal(t, m, "PMGPI.526", h, field) != pmTrue ||
        callOrdinal(t, m, "PMGPI.522", h, retainOnly) != pmTrue ||
        callOrdinal(t, m, "PMGPI.408", h, segment) != pmTrue ||
        callOrdinal(t, m, "PMGPI.517", h, clrRed) != pmTrue ||
        callOrdinal(t, m, "PMGPI.544", h, point) != pmTrue ||
        callOrdinal(t, m, "PMGPI.476", h, point) != clrRed ||
        packedRGB(m.bitmaps[id].At(0, 1)) != bitmapTestRed ||
        len(m.spaces[h].segments.open.orders) != 0 {
        t.Fatal("pel output used the wrong coordinate space or entered the segment")
    }

    if callOrdinal(t, m, "PMGPI.361", h) != pmTrue ||
        callOrdinal(t, m, "PMGPI.537", h, xor) != pmTrue ||
        callOrdinal(t, m, "PMGPI.517", h, clrBlue) != pmTrue ||
        callOrdinal(t, m, "PMGPI.544", h, point) != pmTrue ||
        callOrdinal(t, m, "PMGPI.476", h, point) != pink {
        t.Fatal("line foreground mix was ignored")
    }

    if callOrdinal(t, m, "PMGPI.592", h, noColorOptions, directRGB) != pmTrue ||
        callOrdinal(t, m, "PMGPI.537", h, mixOverpaint) != pmTrue ||
        callOrdinal(t, m, "PMGPI.517", h, custom) != pmTrue ||
        callOrdinal(t, m, "PMGPI.544", h, point) != pmTrue ||
        callOrdinal(t, m, "PMGPI.476", h, point) != custom ||
        callOrdinal(t, m, "PMGPI.592", h, resetColors, defaultColorTable) != pmTrue ||
        callOrdinal(t, m, "PMGPI.476", h, point) != noColorIndex {
        t.Fatal("logical color readback did not distinguish an unregistered RGB value")
    }

    m.words(point, 1, 0)

    if callOrdinal(t, m, "PMGPI.544", h, point) != pmTrue ||
        packedRGB(m.bitmaps[id].At(1, 1)) != bitmapTestBlack || m.positions[h] != (pair{}) {
        t.Fatal("a clipped write changed the destination or pen position")
    }

    checkGPIError(t, m, m.gpiQueryPel(params{h, point}), gpiAltError, pmerrPelClipped)
    checkGPIError(t, m, m.gpiSetPel(params{nullHandle, point}), pmFalse, pmerrInvHPS)
    checkGPIError(t, m, m.gpiQueryPel(params{h, bitmapTestInvalid}), gpiAltError, pmerrParameterRange)
}
