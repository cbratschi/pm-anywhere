package pm

import (
    "image"
    "slices"
    "testing"
)

// TestRetainedPicture checks the same PMGPI entry points as the tree browser.
// Stored geometry and colors belong to the segment. Pan, replay and picking
// use the current view and preserve the application pen and attributes.
func TestRetainedPicture(t *testing.T) {
    const (
        point     = rasterPage
        matrix    = point + pointBytes
        out       = matrix + matrixEntries * dwordBytes
        pairBytes = pickPairWords * dwordBytes

        id         = 41      // Nonzero segment identifier unrelated to any PM window handle.
        tag        = 0x43215 // A pick tag must survive the full LONG width.
        depth      = 2       // One real level plus one padded segment/tag pair.
        capacity   = 1       // The immediately following ULONG is not part of this buffer.
        guard      = 0x34567
        hits       = 1 // A single filled box covers the pick point.
        misses     = 0
        dx         = 19 // Asymmetric displacement in page pels.
        dy         = 11
        unit       = 1 << wordBits // FIXED unity in the MATRIXLF diagonal.
        projection = 1             // Affine lM33 is an integer.
        side       = 1             // Pick a single page pel.
    )

    m := newAPIMachine(t)
    m.workerFrame = false
    h := m.clientHWND
    start := pair{3, 5}
    end := pair{10, 14}
    center := pair{6, 9} // An interior pel, away from the outline.
    translated := pair{center[0] + dx, center[1] + dy}

    if callOrdinal(t, m, "PMGPI.522", h, retainOnly) != pmTrue ||
        callOrdinal(t, m, "PMGPI.527", h, segmentDetectable, attributeOn) != pmTrue ||
        callOrdinal(t, m, "PMGPI.408", h, id) != pmTrue ||
        callOrdinal(t, m, "PMGPI.551", h, tag) != pmTrue {
        t.Fatal("failed to enter a detectable retained segment")
    }

    m.gpiSetColor(params{h, clrRed})
    m.words(point, start[:]...)
    m.gpiMove(params{h, point})
    m.words(point, end[:]...)

    if m.gpiBox(params{h, drawFill, point}) != pmTrue || len(m.marks[h]) != 0 ||
        callOrdinal(t, m, "PMGPI.361", h) != pmTrue {
        t.Fatal("retention failed or changed the device before replay")
    }

    m.gpiSetColor(params{h, clrGreen})

    transform := []int{unit, 0, 0, 0, unit, 0, dx, dy, projection}

    m.words(matrix, transform...)

    if callOrdinal(t, m, "PMGPI.520", h, matrixEntries, matrix, matrixReplace) != pmTrue ||
        callOrdinal(t, m, "PMGPI.443", h, matrixEntries, out) != pmTrue ||
        !slices.Equal(m.read(matrix, matrixEntries * dwordBytes), m.read(out, matrixEntries * dwordBytes)) {
        t.Fatal("default MATRIXLF did not round-trip")
    }

    if callOrdinal(t, m, "PMGPI.380", h) != pmTrue || m.positions[h] != end ||
        m.inks[h] != clrGreen || m.markColor(h, translated[0], translated[1]) != pmColor(clrRed) ||
        m.markColor(h, center[0], center[1]) == pmColor(clrRed) {
        t.Fatal("replay lost the view, saved color or caller's graphics state")
    }

    m.space(h).aperture = pair{side, side}

    m.words(point, translated[:]...)
    m.words(out, guard, guard, guard, guard, guard)

    if callOrdinal(t, m, "PMGPI.366", h, pickVisible, point, capacity, depth, out) != hits ||
        m.gpiPoint(out) != (pair{id, tag}) || m.gpiPoint(out + pairBytes) != (pair{}) ||
        m.word(out + depth * pairBytes) != guard {
        t.Fatal("invalid packed segment/tag record or excessive pick write")
    }

    if m.gpiSetSegmentAttrs(params{h, id, segmentVisible, attributeOff}) != pmTrue ||
        m.gpiCorrelateChain(params{h, pickVisible, point, capacity, depth, out}) != misses ||
        m.gpiCorrelateChain(params{h, pickAll, point, capacity, depth, out}) != hits {
        t.Fatal("visible and unrestricted correlation did not respect the segment flags")
    }

    if m.gpiCorrelateChain(params{h, pickAll, point, capacity, maxPickPairs + 1, out}) != gpiAltError ||
        m.gpiCorrelateChain(params{h, pickAll, point, capacity, depth, nullPointer}) != gpiAltError {
        t.Fatal("accepted invalid output limits")
    }

    if callOrdinal(t, m, "PMGPI.376", h, id) != pmTrue ||
        m.gpiDrawSegment(params{h, id}) != pmFalse || m.pictureBudget != (pictureBudget{}) {
        t.Fatal("a deleted segment or storage charge survived deletion")
    }
}

// retainBoundaryBox stores a square on a normal PS. The coordinates are
// inclusive and intentionally independent of the segment's drawing priority.
func retainBoundaryBox(t *testing.T, m *Machine, h, id, low, high int) {
    t.Helper()

    m.words(rasterPage, low, low, high, high)

    if m.gpiOpenSegment(params{h, id}) != pmTrue ||
        m.gpiMove(params{h, rasterPage}) != pmTrue ||
        m.gpiBox(params{h, drawFill, rasterPage + pointBytes}) != pmTrue ||
        m.gpiCloseSegment(params{h}) != pmTrue {
        t.Fatalf("failed to record segment %d", id)
    }
}

// checkNullBoundary checks the inclusive OS/2 limits. A single pel has
// equal endpoints and still counts as a measured boundary.
func checkNullBoundary(t *testing.T, m *Machine, h, out int) {
    t.Helper()

    if callOrdinal(t, m, "PMGPI.428", h, out) != pmTrue {
        t.Fatal("could not read the boundary")
    }

    bounds := m.gpiRect(out)

    if bounds.Min.X <= bounds.Max.X && bounds.Min.Y <= bounds.Max.Y {
        t.Fatalf("expected a null boundary, got %v", bounds)
    }
}

// TestRetainedBoundary measures each complete draw request independently.
// A partial range follows chain order, even when the names are out of order.
func TestRetainedBoundary(t *testing.T) {
    const (
        first   = 30 // Segment names in creation order.
        middle  = 10
        last    = 20
        missing = 99
        out     = rasterPage + rectBytes
    )

    m := newAPIMachine(t)
    h := m.clientHWND

    if m.gpiSetDrawingMode(params{h, retainOnly}) != pmTrue ||
        m.gpiSetDrawControl(params{h, boundaryControl, drawControlOn}) != pmTrue ||
        m.gpiSetDrawControl(params{h, displayControl, drawControlOff}) != pmTrue {
        t.Fatal("could not enable boundary-only replay")
    }

    retainBoundaryBox(t, m, h, first, 3, 6)
    retainBoundaryBox(t, m, h, middle, 12, 16)
    retainBoundaryBox(t, m, h, last, 18, 22)

    cases := []struct {
        op   string
        ids  []int
        want image.Rectangle
    }{
        {"PMGPI.383", []int{middle}, image.Rect(12, 12, 16, 16)},
        {"PMGPI.383", []int{last}, image.Rect(18, 18, 22, 22)},
        {"PMGPI.380", nil, image.Rect(3, 3, 22, 22)},
        {"PMGPI.382", []int{first, middle}, image.Rect(3, 3, 16, 16)},
        {"PMGPI.382", []int{last, last}, image.Rect(18, 18, 22, 22)},
        {"PMGPI.382", []int{middle, missing}, image.Rect(12, 12, 22, 22)},
        {"PMGPI.382", []int{middle, first}, image.Rect(12, 12, 22, 22)},
    }

    for _, c := range cases {
        args := append([]int{h}, c.ids...)

        if callOrdinal(t, m, c.op, args...) != pmTrue ||
            callOrdinal(t, m, "PMGPI.428", h, out) != pmTrue || m.gpiRect(out) != c.want {
            t.Fatalf("%s %v returned bounds %v, want %v", c.op, c.ids, m.gpiRect(out), c.want)
        }
    }

    //an unchained endpoint is skipped in a range but can still be drawn alone
    if m.gpiSetSegmentAttrs(params{h, middle, segmentChained, attributeOff}) != pmTrue ||
        callOrdinal(t, m, "PMGPI.382", h, first, middle) != pmTrue ||
        callOrdinal(t, m, "PMGPI.428", h, out) != pmTrue || m.gpiRect(out) != image.Rect(3, 3, 22, 22) ||
        callOrdinal(t, m, "PMGPI.383", h, middle) != pmTrue ||
        callOrdinal(t, m, "PMGPI.428", h, out) != pmTrue || m.gpiRect(out) != image.Rect(12, 12, 16, 16) {
        t.Fatal("incorrect boundary for an unchained segment")
    }

    if m.gpiSetSegmentAttrs(params{h, last, segmentVisible, attributeOff}) != pmTrue ||
        callOrdinal(t, m, "PMGPI.383", h, last) != pmTrue || m.surface.dirty {
        t.Fatal("invisible replay failed or disabled display changed pixels")
    }

    checkNullBoundary(t, m, h, out)

    //an empty chain is still a new draw request
    if callOrdinal(t, m, "PMGPI.383", h, middle) != pmTrue ||
        m.gpiSetSegmentAttrs(params{h, first, segmentChained, attributeOff}) != pmTrue ||
        m.gpiSetSegmentAttrs(params{h, last, segmentChained, attributeOff}) != pmTrue ||
        callOrdinal(t, m, "PMGPI.380", h) != pmTrue {
        t.Fatal("could not replay an empty chain")
    }

    checkNullBoundary(t, m, h, out)
}

// TestRetainedBoundaryErrors ensures rejected requests preserve the prior
// measurement, including when the implicit device erase fails.
func TestRetainedBoundaryErrors(t *testing.T) {
    const (
        id      = 12 // Only one segment is present.
        missing = 18
        out     = rasterPage + rectBytes
    )

    m := newAPIMachine(t)
    h := m.clientHWND
    bounds := image.Rect(4, 4, 9, 9)

    if m.gpiSetDrawingMode(params{h, retainOnly}) != pmTrue ||
        m.gpiSetDrawControl(params{h, boundaryControl, drawControlOn}) != pmTrue ||
        m.gpiSetDrawControl(params{h, eraseControl, drawControlOn}) != pmTrue {
        t.Fatal("could not enable erase before replay")
    }

    retainBoundaryBox(t, m, h, id, bounds.Min.X, bounds.Max.X)

    if callOrdinal(t, m, "PMGPI.380", h) != pmTrue ||
        m.gpiSetSegmentAttrs(params{h, id, segmentChained, attributeOff}) != pmTrue {
        t.Fatal("could not measure the initial chain")
    }

    checkGPIError(t, m, callOrdinal(t, m, "PMGPI.383", h, missing), pmFalse, pmerrSegmentNotFound)
    checkGPIError(t, m, callOrdinal(t, m, "PMGPI.382", h, id, missing), pmFalse, pmerrSegmentNotChained)
    checkGPIError(t, m, callOrdinal(t, m, "PMGPI.382", h, missing, id), pmFalse, pmerrSegmentNotFound)
    checkGPIError(t, m, callOrdinal(t, m, "PMGPI.383", h, unnamedSegment), pmFalse, pmerrInvSegmentName)
    checkGPIError(t, m, callOrdinal(t, m, "PMGPI.382", h, id, unnamedSegment), pmFalse, pmerrInvSegmentName)

    if m.gpiAssociate(params{h, nullHandle}) != pmTrue {
        t.Fatal("could not detach the device")
    }

    checkGPIError(t, m, callOrdinal(t, m, "PMGPI.383", h, id), pmFalse, pmerrPSNotAssociated)

    if callOrdinal(t, m, "PMGPI.428", h, out) != pmTrue || m.gpiRect(out) != bounds {
        t.Fatal("a failed replay reset the previous measurement")
    }
}

// TestRetainedBoundaryGuards checks the common draw preconditions and
// verifies that opening a segment alone preserves a completed measurement.
func TestRetainedBoundaryGuards(t *testing.T) {
    const (
        id      = 24         // Valid retained segment.
        invalid = 0xffffffff // A negative LONG in the 32-bit guest ABI.
        out     = rasterPage + rectBytes
    )

    m := newAPIMachine(t)
    h := m.clientHWND
    micro := callOrdinal(t, m, "PMGPI.369", pmAnchor, nullHandle, nullPointer, microSpace | pagePixels)

    if micro == nullHandle || m.gpiSetDrawingMode(params{h, retainOnly}) != pmTrue ||
        m.gpiSetDrawControl(params{h, boundaryControl, drawControlOn}) != pmTrue {
        t.Fatal("could not set up normal and micro presentation spaces")
    }

    retainBoundaryBox(t, m, h, id, 5, 13)

    if callOrdinal(t, m, "PMGPI.383", h, id) != pmTrue ||
        m.gpiOpenSegment(params{h, id}) != pmTrue ||
        m.gpiCloseSegment(params{h}) != pmTrue || m.gpiBeginPath(params{h, pathIdentifier}) != pmTrue {
        t.Fatal("could not prepare a prior measurement and an open path")
    }

    for _, op := range []string{"PMGPI.380", "PMGPI.382", "PMGPI.383"} {
        checkGPIError(t, m, callOrdinal(t, m, op, nullHandle, id, id), pmFalse, pmerrInvHPS)
        checkGPIError(t, m, callOrdinal(t, m, op, micro, id, id), pmFalse, pmerrInvMicroPS)
        checkGPIError(t, m, callOrdinal(t, m, op, h, id, id), pmFalse, pmerrInPath)
    }

    if m.gpiEndPath(params{h}) != pmTrue {
        t.Fatal("draw changed the path bracket")
    }

    checkGPIError(t, m, callOrdinal(t, m, "PMGPI.382", h, invalid, id), pmFalse, pmerrInvSegmentName)
    checkGPIError(t, m, callOrdinal(t, m, "PMGPI.383", h, invalid), pmFalse, pmerrInvSegmentName)

    if callOrdinal(t, m, "PMGPI.428", h, out) != pmTrue || m.gpiRect(out) != image.Rect(5, 5, 13, 13) {
        t.Fatal("opening a segment or rejecting a draw changed the accumulated bounds")
    }
}

// TestRetainedLimits checks editing and accounting on a presentation space
// that already contains a segment. Replacing an order must release its text.
func TestRetainedLimits(t *testing.T) {
    const (
        id        = 13 // Private segment independent of the selected device.
        alternate = 91 // Opening a second segment within a bracket is invalid.
        charged   = 2  // One header and one drawing order.
        label     = "Window title"
    )

    m := newAPIMachine(t)
    h := m.clientHWND

    if m.gpiSetDrawingMode(params{h, drawAndRetain}) != pmTrue ||
        m.gpiOpenSegment(params{h, id}) != pmTrue ||
        m.gpiOpenSegment(params{h, alternate}) != pmFalse ||
        m.gpiDeleteSegments(params{h, id, alternate}) != pmFalse {
        t.Fatal("invalid operations changed an open segment")
    }

    order := graphicOrder{kind: orderText, text: &TextRun{Text: label}}

    if draw, ok := m.retainOrder(h, order); !draw || !ok ||
        m.pictureBudget.orders != charged || m.pictureBudget.textBytes != len(label) {
        t.Fatal("missing charge for retained text")
    }

    if m.gpiSetEditMode(params{h, segmentReplace}) != pmTrue {
        t.Fatal("could not switch to replacement mode")
    }

    if _, ok := m.retainOrder(h, graphicOrder{kind: orderLine}); !ok ||
        m.pictureBudget.orders != charged || m.pictureBudget.textBytes != 0 {
        t.Fatal("replacing the last order did not release its text charge")
    }

    if m.gpiCloseSegment(params{h}) != pmTrue {
        t.Fatal("could not close the edited segment")
    }

    m.discardSpace(h)

    if m.pictureBudget != (pictureBudget{}) {
        t.Fatal("releasing the PS left a stale picture charge")
    }
}
