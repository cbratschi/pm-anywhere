package pm

import (
    "image"
    "testing"
)

// TestMakeWindowCoordinates checks both in-place conversions through the x86
// traps. In the flat ABI each corner already consists of two signed LONGs.
func TestMakeWindowCoordinates(t *testing.T) {
    //flat import positions in the test image
    const (
        points = iota
        rectangle
    )

    const (
        corners   = rectBytes / pointBytes
        emptyList = 0                       // WinMakePoints requires a positive ULONG.
        base      = rasterPage + dwordBytes // Keep the guest return instruction intact.
    )

    m := newCallbackMachine(t, []byte{nearReturn})
    m.Image.Imports = []string{"PMWIN.785", "PMWIN.786"}

    m.bindImports(m.Image.Imports)

    //reversed edges and coordinates outside the signed SHORT range
    original := image.Rectangle{Min: image.Pt(111111, -160000), Max: image.Pt(-80000, 46000)}

    m.putGPIRect(base, original)

    if m.invoke(trapAddress(points), pmAnchor, base, corners) != pmTrue ||
        m.gpiRect(base) != original || m.invoke(trapAddress(rectangle), pmAnchor, base) != pmTrue ||
        m.gpiRect(base) != original {
        t.Fatal("flat point or rectangle conversion changed a LONG")
    }

    if m.invoke(trapAddress(points), pmAnchor, base, emptyList) != pmFalse ||
        m.invoke(trapAddress(points), pmAnchor, base, dwordMask) != pmFalse ||
        m.invoke(trapAddress(points), pmAnchor, nullPointer, corners) != pmFalse ||
        m.invoke(trapAddress(rectangle), pmAnchor, nullPointer) != pmFalse {
        t.Fatal("accepted an invalid WPOINT count or missing buffer")
    }

    //the bare API machine leaves the page above rasterPage unmapped
    other := newAPIMachine(t)
    tail := rasterPage + page - pointBytes

    if other.winMakePoints(params{pmAnchor, tail, onePoint}) != pmTrue ||
        other.winMakePoints(params{pmAnchor, tail, corners}) != pmFalse ||
        other.winMakeRect(params{pmAnchor, tail}) != pmFalse {
        t.Fatal("did not validate the entire guest buffer")
    }
}

// TestMultipleWindowIDs exercises sparse, inclusive ranges and a live
// QWS_ID change. A missing child occupies a NULL slot in the result.
func TestMultipleWindowIDs(t *testing.T) {
    const (
        lookup   = 0 // Sole PMWIN import in the test image.
        lastID   = wordMask
        firstID  = lastID - 2 // Leave one gap between two real children.
        children = 2
        base     = rasterPage + dwordBytes
        gap      = base + dwordBytes
        last     = gap + dwordBytes
        guard    = last + dwordBytes
        origin   = 0 // Both siblings start at the lower left.
        plain    = 0 // No extra WC_STATIC styles.
    )

    m := newCallbackMachine(t, []byte{nearReturn})
    m.Image.Imports = []string{"PMWIN.917"}

    m.bindImports(m.Image.Imports)

    parent := m.clientHWND
    first := m.addSystemControl(firstID, wcStatic, plain, "First", origin, origin, apiSurfaceExtent, apiSurfaceExtent)
    final := m.addSystemControl(lastID, wcStatic, plain, "Last", origin, origin, apiSurfaceExtent, apiSurfaceExtent)

    m.words(base, dwordMask, dwordMask, dwordMask, dwordMask)

    if got := m.invoke(trapAddress(lookup), parent, base, firstID, lastID); got != children ||
        m.word(base) != first || m.word(gap) != nullHandle || m.word(last) != final || m.word(guard) != dwordMask {
        t.Fatalf("sparse range returned %d handles, bytes %x", got, m.read(base, guard - base + dwordBytes))
    }

    if m.winSetWindowUShort(params{first, qwsID, firstID + 1}) != pmTrue ||
        m.invoke(trapAddress(lookup), parent, base, firstID, lastID) != children ||
        m.word(base) != nullHandle || m.word(gap) != first || m.word(last) != final {
        t.Fatal("lookup did not follow the changed window ID")
    }
}

// TestMultipleWindowCombo rejects partial output before allocating combo
// children, then compares their HWNDs with single-ID lookups.
func TestMultipleWindowCombo(t *testing.T) {
    const (
        lookup     = "PMWIN.917"
        single     = "PMWIN.899"
        comboID    = 0x102 // Local application ID, unrelated to the two implicit items.
        origin     = 0     // Lower-left client corner.
        none       = 0     // No handles returned.
        subwindows = 2     // Standard list and entry.
        tail       = rasterPage + page - dwordBytes
        base       = tail - dwordBytes
    )

    m := newAPIMachine(t)
    combo := m.addSystemControl(comboID, wcComboBox, cbsDropdown, "", origin, origin, apiSurfaceExtent, apiSurfaceExtent)
    serial := m.serial

    m.words(base, dwordMask, dwordMask)

    if callOrdinal(t, m, lookup, combo, tail, comboListID, comboEditID) != none ||
        callOrdinal(t, m, lookup, combo, base, comboEditID, comboListID) != none ||
        callOrdinal(t, m, lookup, combo, base, wordMask, wordMask + 1) != none ||
        callOrdinal(t, m, lookup, nullHandle, base, comboListID, comboEditID) != none ||
        m.serial != serial || m.word(base) != dwordMask || m.word(tail) != dwordMask {
        t.Fatal("invalid range, parent or result buffer changed the combo or its output")
    }

    if callOrdinal(t, m, lookup, combo, base, comboListID, comboEditID) != subwindows ||
        m.word(base) != callOrdinal(t, m, single, combo, comboListID) ||
        m.word(tail) != callOrdinal(t, m, single, combo, comboEditID) {
        t.Fatal("single and multiple child lookups disagree")
    }
}
