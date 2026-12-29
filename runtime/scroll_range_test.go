package pm

import (
    "math"
    "testing"
)

// TestScrollRangeBounds exercises each documented bound substitution in
// SBM_SETSCROLLBAR. Both bounds are SHORT values at the ABI boundary.
func TestScrollRangeBounds(t *testing.T) {
    const (
        id      = 0x3a25 // Arbitrary child scrollbar, independent of frame IDs.
        minimum = 0      // Lowest documented slider position.
        upper   = 27     // Positive lower bound for an inverted range.
        lower   = 8      // A valid position in the ordinary range.
    )

    m := newAPIMachine(t)

    h := m.winCreateWindow(params{
        m.clientHWND, systemClassPrefix | wcScrollbar, nullPointer, wsVisible,
        0, 0, apiSurfaceExtent, systemValue(svCyHScroll), m.clientHWND, hwndTop, id,
    })

    if h == nullHandle {
        t.Fatal("missing horizontal scrollbar")
    }

    type boundsTest struct {
        name                         string
        first, last, requested       int
        wantFirst, wantLast, wantPos int
    }

    cases := []boundsTest{{
        name:      "negative bounds",
        first:     math.MinInt16,
        last:      -lower,
        requested: lower,
        wantFirst: minimum,
        wantLast:  minimum,
        wantPos:   minimum,
    }, {
        name:      "negative last",
        first:     lower,
        last:      math.MinInt16,
        requested: -upper,
        wantFirst: lower,
        wantLast:  lower,
        wantPos:   lower,
    }, {
        name:      "positive reversed",
        first:     upper,
        last:      lower,
        requested: math.MaxInt16,
        wantFirst: upper,
        wantLast:  upper,
        wantPos:   upper,
    }, {
        name:      "ordinary",
        first:     minimum,
        last:      math.MaxInt16,
        requested: lower,
        wantFirst: minimum,
        wantLast:  math.MaxInt16,
        wantPos:   lower,
    }}

    for _, c := range cases {
        bounds := c.first & wordMask | (c.last & wordMask) << wordBits
        want := c.wantFirst | c.wantLast << wordBits

        if m.send(h, sbmSetScrollbar, c.requested & wordMask, bounds) != pmTrue ||
            m.send(h, sbmQueryRange, unusedParam, unusedParam) != want ||
            m.send(h, sbmQueryPos, unusedParam, unusedParam) != c.wantPos {
            t.Errorf("%s returned %+v", c.name, m.scrollbars[h])
        }
    }
}
