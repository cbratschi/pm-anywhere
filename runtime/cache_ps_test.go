package pm

import (
    "image"
    "testing"
)

// TestIndependentWindowPS switches one cached micro PS to direct RGB and
// verifies default indexed colors on concurrent and recycled spaces. The
// window's own attributes remain independent of every returned HPS.
func TestIndependentWindowPS(t *testing.T) {
    const (
        formatOnly = 1        // Query only QCD_LCT_FORMAT.
        sampleRGB  = 0x103050 // Arbitrary non-index color in LCOLF_RGB mode.
        paleGray   = 15       // OS/2 CLR_PALEGRAY.
        expected   = 0xcccccc // Default PM palette, not the RGB value 0x00000f.
        initialSet = 0        // LCID_DEFAULT selects the effective window font.
    )

    m := newAPIMachine(t)
    h := m.clientHWND
    a := m.winGetPS(params{h})

    if a == nullHandle || a == h ||
        m.gpiCreateLogColorTable(params{a, resetColors, directRGB}) != pmTrue ||
        m.gpiSetColor(params{a, sampleRGB}) != pmTrue ||
        m.resolveColor(a, paleGray) != paleGray {
        t.Fatal("could not select the direct RGB table")
    }

    b := m.winGetPS(params{h})
    paint := m.winBeginPaint(params{h, nullHandle, nullPointer})

    if b == a || paint == a || b == paint {
        t.Fatal("active cache handles must be distinct", a, b, paint)
    }

    for _, ps := range []int{b, paint} {
        if ps == nullHandle || m.drawingWindow(ps) != h ||
            m.gpiQueryColorData(params{ps, formatOnly, rasterPage}) != pmTrue ||
            m.word(rasterPage) != defaultColorTable ||
            m.resolveColor(ps, paleGray) != expected ||
            m.gpiQueryColor(params{ps}) != clrBlack ||
            m.gpiQueryCharSet(params{ps}) != initialSet {
            t.Fatal("window PS inherited another user's graphics state", ps)
        }
    }

    if m.winReleasePS(params{paint}) != pmFalse || m.gpiDestroyPS(params{b}) != pmFalse ||
        m.winEndPaint(params{paint}) != pmTrue || m.winReleasePS(params{b}) != pmTrue ||
        m.gpiQueryColor(params{a}) != sampleRGB || m.winReleasePS(params{a}) != pmTrue ||
        m.winReleasePS(params{a}) != pmFalse {
        t.Fatal("cached and temporary presentation space lifetimes crossed")
    }

    recycled := m.winGetPS(params{h})

    if recycled == nullHandle || m.resolveColor(recycled, paleGray) != expected ||
        m.gpiQueryColor(params{recycled}) != clrBlack ||
        m.winReleasePS(params{recycled}) != pmTrue || len(m.cachedSpaces) != 0 {
        t.Fatal("recycled PS retained a color table or a selected ink")
    }
}

// TestPrivatePaintState keeps the previous memory DC, bitmap, drawing
// state and GpiSavePS levels across a temporary WinBeginPaint association.
func TestPrivatePaintState(t *testing.T) {
    const firstSave = 1 // GpiSavePS levels start at one.

    m := newAPIMachine(t)
    h := m.clientHWND
    ps, bitmap := bitmapTestSpace(t, m, bitmapBGR)
    dc := m.gpiQueryDevice(params{ps})
    original := pair{11, 17}
    changed := pair{31, 37}
    m.positions[ps] = original

    m.gpiSetColor(params{ps, clrRed})

    level := m.gpiSavePS(params{ps})

    m.positions[ps] = changed

    m.gpiSetColor(params{ps, clrGreen})

    if level != firstSave || m.winBeginPaint(params{h, ps, nullPointer}) != ps ||
        m.gpiQueryDevice(params{ps}) != h || m.drawingWindow(ps) != h ||
        m.values[pair{ps, psBitmap}] != nullHandle ||
        m.gpiQueryColor(params{ps}) != clrGreen || m.gpiSavePS(params{ps}) != firstSave {
        t.Fatal("paint setup changed private attributes or kept the memory device")
    }

    m.putGPIRect(rasterPage, image.Rect(1, 1, 9, 9))
    m.gpiSetColor(params{ps, clrBlue})

    if m.gpiIntersectClipRectangle(params{ps, rasterPage}) != regionRectangle {
        t.Fatal("failed to create the temporary application clip")
    }

    clip := m.gpiQueryClipRegion(params{ps})

    if clip == nullHandle || m.winEndPaint(params{ps}) != pmTrue ||
        m.gpiQueryDevice(params{ps}) != dc || m.values[pair{ps, psBitmap}] != bitmap ||
        m.gpiQueryColor(params{ps}) != clrGreen || m.positions[ps] != changed ||
        m.regionType(clip) != regionError || m.gpiQueryClipRegion(params{ps}) != nullHandle {
        t.Fatal("WinEndPaint leaked paint state or lost the original PS association")
    }

    if m.gpiRestorePS(params{ps, level}) != pmTrue ||
        m.gpiQueryColor(params{ps}) != clrRed || m.positions[ps] != original ||
        m.winReleasePS(params{ps}) != pmFalse || m.gpiDestroyPS(params{ps}) != pmTrue {
        t.Fatal("the application lost its original save stack")
    }
}

// TestWindowPSResize retains a PS over a zero-to-visible resize and a
// child move. The originally empty clip must not suppress future output.
func TestWindowPSResize(t *testing.T) {
    const (
        edge      = 32 // Square target in PM pels.
        midpoint  = edge / 2
        className = "PaintParent"
    )

    m := newAPIMachine(t)
    parent := m.next()
    m.parents[parent] = m.clientHWND
    m.values[pair{parent, qwlStyle}] = wsVisible
    m.classes[className] = windowClass{style: wsClipChildren}

    m.bindClass(parent, className)

    ps := m.winGetPS(params{parent})

    if box, kind := m.effectiveClip(ps); ps == nullHandle || !box.Empty() || kind != regionEmpty {
        t.Fatal("zero-sized window had a drawable PS", box, kind)
    }

    m.setWindowPosition(params{parent, hwndTop, 0, 0, edge, edge, swpSize})

    child := routingChild(m, parent, pair{}, pair{midpoint, edge})
    m.procs[child] = nullPointer

    if box, kind := m.effectiveClip(ps); box != image.Rect(midpoint, 0, edge, edge) || kind != regionRectangle {
        t.Fatal("class did not force WS_CLIPCHILDREN on the resized surface", box, kind)
    }

    m.setWindowPosition(params{child, hwndTop, midpoint, 0, 0, 0, swpMove})

    if box, kind := m.effectiveClip(ps); box != image.Rect(0, 0, midpoint, edge) || kind != regionRectangle {
        t.Fatal("retained PS did not follow the child", box, kind)
    }

    if m.winGetClipPS(params{parent, nullHandle, psfDirections}) != nullHandle ||
        m.winGetClipPS(params{parent, child, psfClipUpwards}) != nullHandle ||
        m.winReleasePS(params{ps}) != pmTrue {
        t.Fatal("accepted incompatible direction flags or a non-sibling reference")
    }
}
