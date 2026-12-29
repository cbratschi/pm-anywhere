package pm

import (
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
