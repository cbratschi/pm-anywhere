package pm

import (
    "image"
    "testing"
)

// TestPMRectCoordinates checks signed fields and empty RECTL values through
// the flat PMWIN ordinals. The source is deliberately reversed on one axis.
func TestPMRectCoordinates(t *testing.T) {
    const (
        set     = "PMWIN.868" // WinSetRect.
        clear   = "PMWIN.869" // WinSetRectEmpty.
        copyTo  = "PMWIN.710" // WinCopyRect.
        empty   = "PMWIN.770" // WinIsRectEmpty.
        equal   = "PMWIN.741" // WinEqualRect.
        offset  = "PMWIN.792" // WinOffsetRect.
        inflate = "PMWIN.762" // WinInflateRect.
        first   = rasterPage
        second  = first + rectBytes
    )

    m := newAPIMachine(t)
    reversed := image.Rectangle{Min: image.Pt(6, -4), Max: image.Pt(-8, 10)}

    if callOrdinal(t, m, set, pmAnchor, first, 6, -4, -8, 10) != pmTrue ||
        callOrdinal(t, m, copyTo, pmAnchor, second, first) != pmTrue ||
        m.gpiRect(second) != reversed ||
        callOrdinal(t, m, empty, pmAnchor, second) != pmTrue {
        t.Fatalf("reversed RECTL changed on copy: %v", m.gpiRect(second))
    }

    if callOrdinal(t, m, clear, pmAnchor, first) != pmTrue ||
        m.gpiRect(first) != (image.Rectangle{}) ||
        callOrdinal(t, m, equal, pmAnchor, first, second) != pmTrue {
        t.Fatal("two empty rectangles must compare equal")
    }

    //a negative argument arrives in an unsigned 32-bit stack slot
    if callOrdinal(t, m, inflate, pmAnchor, first, 10, 4) != pmTrue ||
        callOrdinal(t, m, offset, pmAnchor, first, 0xfffffff9, 2) != pmTrue ||
        callOrdinal(t, m, inflate, pmAnchor, first, -2, -1) != pmTrue ||
        m.gpiRect(first) != image.Rect(-15, -1, 1, 5) ||
        callOrdinal(t, m, empty, pmAnchor, first) != pmFalse ||
        callOrdinal(t, m, equal, pmAnchor, first, second) != pmFalse {
        t.Fatalf("wrong signed translation or inflation: %v", m.gpiRect(first))
    }

    if callOrdinal(t, m, copyTo, pmAnchor, second, nullPointer) != pmFalse ||
        m.gpiRect(second) != reversed {
        t.Fatal("null source must not change the destination")
    }
}

// TestPMRectOperations distinguishes exact intersections, bounding unions
// and the approximation used for nonrectangular differences.
func TestPMRectOperations(t *testing.T) {
    const (
        intersect = "PMWIN.764" // WinIntersectRect.
        union     = "PMWIN.891" // WinUnionRect.
        subtract  = "PMWIN.887" // WinSubtractRect.
        src       = rasterPage
        clip      = src + rectBytes
        dst       = clip + rectBytes
    )

    m := newAPIMachine(t)
    origin := image.Rect(-4, -2, 8, 10)

    type testCase struct {
        name string
        api  string
        cut  image.Rectangle
        want image.Rectangle
    }

    cases := []testCase{{
        name: "touch",
        api:  intersect,
        cut:  image.Rect(8, 0, 12, 4),
    }, {
        name: "intersection",
        api:  intersect,
        cut:  image.Rect(4, 3, 12, 11),
        want: image.Rect(4, 3, 8, 10),
    }, {
        name: "separated",
        api:  union,
        cut:  image.Rect(20, 12, 30, 25),
        want: image.Rect(-4, -2, 30, 25),
    }, {
        name: "empty second source",
        api:  union,
        want: origin,
    }, {
        name: "clip left",
        api:  subtract,
        cut:  image.Rect(-6, -5, 2, 12),
        want: image.Rect(2, -2, 8, 10),
    }, {
        name: "clip top",
        api:  subtract,
        cut:  image.Rect(-4, 2, 8, 10),
        want: image.Rect(-4, -2, 8, 2),
    }, {
        name: "hole",
        api:  subtract,
        cut:  image.Rect(0, 0, 5, 4),
        want: origin,
    }, {
        name: "covered",
        api:  subtract,
        cut:  origin,
    }}

    for _, tc := range cases {
        m.putGPIRect(src, origin)
        m.putGPIRect(clip, tc.cut)
        m.putGPIRect(dst, origin)

        got := callOrdinal(t, m, tc.api, pmAnchor, dst, src, clip)

        if got != guestBool(!tc.want.Empty()) || m.gpiRect(dst) != tc.want ||
            m.gpiRect(src) != origin || m.gpiRect(clip) != tc.cut {
            t.Fatalf("%s returned %d, wrote %v, want %v", tc.name, got, m.gpiRect(dst), tc.want)
        }
    }

    if callOrdinal(t, m, subtract, pmAnchor, src, src, clip) != pmFalse ||
        m.gpiRect(src) != origin {
        t.Fatal("WinSubtractRect requires three distinct structures")
    }

    m.putGPIRect(clip, image.Rect(-8, 1, 2, 4))

    if callOrdinal(t, m, intersect, pmAnchor, src, src, clip) != pmTrue ||
        m.gpiRect(src) != image.Rect(-4, 1, 2, 4) {
        t.Fatal("in-place intersection changed its source too soon")
    }
}
