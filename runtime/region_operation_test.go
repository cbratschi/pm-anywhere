package pm

import (
    "image"
    "testing"
)

// TestRegionOperands exercises the restrictions on a clip selected into
// a second HPS. An ignored CRGN_COPY source must not be validated.
func TestRegionOperands(t *testing.T) {
    const (
        marker  = 0x72ba // Any change exposes a partial previous-HRGN write.
        badMode = 3      // Unassigned CRGN_* value between COPY and XOR.
    )

    m := newAPIMachine(t)
    h := m.winGetPS(params{m.clientHWND})
    other := m.winGetPS(params{m.clientHWND})
    clip := makeQueryRegion(t, m, h, image.Rect(1, 2, 3, 4))
    solid := makeQueryRegion(t, m, h, image.Rect(5, 6, 7, 8))
    empty := makeQueryRegion(t, m, h)

    m.words(rasterPage, marker)

    if m.gpiSetClipRegion(params{other, clip}) != regionRectangle {
        t.Fatal("cannot select clip")
    }

    checkGPIError(t, m, m.gpiSetClipRegion(params{h, clip, rasterPage}), regionError, pmerrRegionIsClip)
    checkGPIError(t, m, m.gpiSetRegion(params{h, clip}), pmFalse, pmerrRegionIsClip)
    checkGPIError(t, m, m.gpiOffsetRegion(params{h, clip, rasterPage}), pmFalse, pmerrRegionIsClip)
    checkGPIError(t, m, m.gpiDestroyRegion(params{h, clip}), pmFalse, pmerrRegionIsClip)
    checkGPIError(t, m, m.gpiPaintRegion(params{h, clip}), pmFalse, pmerrRegionIsClip)
    checkGPIError(t, m, m.gpiCombineRegion(params{h, empty, solid, clip, regionIntersection}), regionError, pmerrRegionIsClip)
    checkGPIError(t, m, m.gpiCombineRegion(params{h, clip, solid, empty, regionCopy}), regionError, pmerrRegionIsClip)
    checkGPIError(t, m, m.gpiCombineRegion(params{h, empty, solid, solid, badMode}), regionError, pmerrInvRegionMix)

    if m.word(rasterPage) != marker || m.gpiQueryClipRegion(params{other}) != clip ||
        m.gpiQueryClipRegion(params{h}) != nullHandle || m.regionType(empty) != regionEmpty {
        t.Fatal("a rejected operation changed the selection or an output")
    }

    if m.gpiCombineRegion(params{h, empty, solid, clip, regionCopy}) != regionRectangle ||
        m.gpiEqualRegion(params{h, empty, solid}) != regionEqual ||
        m.gpiSetClipRegion(params{other, nullHandle, rasterPage}) != regionRectangle ||
        m.word(rasterPage) != clip || m.gpiDestroyRegion(params{h, clip}) != pmTrue {
        t.Fatal("ignored operand or released clip remained locked")
    }
}

// TestRegionBuffers uses a valid first rectangle and a truncated second
// one. The destination and previous clip must survive every failure.
func TestRegionBuffers(t *testing.T) {
    const (
        last       = bitmapTestInvalid - dwordBytes // Only the first LONG fits.
        twoRects   = 2                              // Second RECTL straddles the end of the mapped page.
        partial    = last - rectBytes
        previous   = bitmapTestInvalid - wordBytes // Half a 32-bit HRGN.
        emptyCount = 0                             // No input array is required for an empty region.
    )

    m := newAPIMachine(t)
    h := m.clientHWND
    bounds := image.Rect(2, 3, 9, 12)
    id := makeQueryRegion(t, m, h, bounds)

    m.putGPIRect(partial, bounds)

    checkGPIError(t, m, m.gpiCreateRegion(params{nullHandle}), nullHandle, pmerrInvHPS)
    checkGPIError(t, m, m.gpiCreateRegion(params{h, maxRegionInput + 1, rasterPage}), nullHandle, pmerrInvLengthOrCount)
    checkGPIError(t, m, m.gpiCreateRegion(params{h, twoRects, partial}), nullHandle, pmerrInvRect)
    checkGPIError(t, m, m.gpiSetRegion(params{h, id, twoRects, partial}), pmFalse, pmerrInvRect)
    checkGPIError(t, m, m.gpiOffsetRegion(params{h, id, last}), pmFalse, pmerrParameterRange)
    checkGPIError(t, m, m.gpiSetClipRegion(params{h, id, previous}), regionError, pmerrParameterRange)

    if m.gpiQueryClipRegion(params{h}) != nullHandle || m.regions[id] != bounds ||
        m.gpiSetRegion(params{h, id, emptyCount, bitmapTestInvalid}) != pmTrue ||
        m.regionType(id) != regionEmpty {
        t.Fatal("failed input changed state or the empty array dereferenced its pointer")
    }
}

// TestRegionPath checks the open-path column of the GPI function context
// table. SetRegion and the two region geometry queries remain available.
func TestRegionPath(t *testing.T) {
    const (
        count   = 1 // Replace the empty region with a single device RECTL.
        control = rasterPage + rectBytes
    )

    m := newAPIMachine(t)
    h := m.clientHWND
    id := makeQueryRegion(t, m, h)
    bounds := image.Rect(4, 7, 11, 20)

    m.putGPIRect(rasterPage, bounds)

    if m.gpiBeginPath(params{h, pathIdentifier}) != pmTrue {
        t.Fatal("cannot start path")
    }

    checkGPIError(t, m, m.gpiCreateRegion(params{h}), nullHandle, pmerrInPath)
    checkGPIError(t, m, m.gpiSetClipRegion(params{h, id}), regionError, pmerrInPath)
    checkGPIError(t, m, m.gpiEqualRegion(params{h, id, id}), regionError, pmerrInPath)
    checkGPIError(t, m, m.gpiPtInRegion(params{h, id, rasterPage}), regionError, pmerrInPath)
    checkGPIError(t, m, m.gpiRectInRegion(params{h, id, rasterPage}), regionError, pmerrInPath)
    checkGPIError(t, m, m.gpiDestroyRegion(params{h, id}), pmFalse, pmerrInPath)

    if m.gpiSetRegion(params{h, id, count, rasterPage}) != pmTrue ||
        m.gpiQueryRegionBox(params{h, id, rasterPage}) != regionRectangle ||
        m.gpiRect(rasterPage) != bounds ||
        m.gpiQueryRegionRects(params{h, id, nullPointer, control}) != pmTrue ||
        m.word(control + regionReturnedOffset) != count ||
        m.gpiEndPath(params{h}) != pmTrue || m.gpiDestroyRegion(params{h, id}) != pmTrue {
        t.Fatal("allowed path operation or final cleanup failed")
    }
}
