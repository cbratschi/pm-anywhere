package pm

import "testing"

// TestAlternateLine checks the transparent leading pixel in all four
// directions, including lines clipped against the left of a tree viewport.
func TestAlternateLine(t *testing.T) {
    type strokeCase struct {
        x0, y0, x1, y1 int
        want           Mark
    }

    //PM endpoints use a bottom-left origin, expected marks use the top-left of the test viewport
    cases := []strokeCase{
        {16, 8, 27, 8, Mark{X: 17, Y: 31, W: 11, H: 1, Dotted: true}},
        {28, 8, 17, 8, Mark{X: 17, Y: 31, W: 11, H: 1, Dotted: true}},
        {17, 9, 17, 20, Mark{X: 17, Y: 19, W: 1, H: 11, Dotted: true}},
        {17, 21, 17, 10, Mark{X: 17, Y: 19, W: 1, H: 11, Dotted: true}},
        {-2, 10, 6, 10, Mark{X: 1, Y: 29, W: 5, H: 1, Dotted: true}},
    }

    for _, tc := range cases {
        p := newPresentation()
        p.sizes[client] = pair{40, 40}
        p.inks[client] = -1

        p.dottedLine(client, tc.x0, tc.y0, tc.x1, tc.y1, true)

        if got := p.marks[client]; len(got) != 1 || got[0] != tc.want {
            t.Errorf(
                "stroke (%d,%d) to (%d,%d) = %v, want %v",
                tc.x0,
                tc.y0,
                tc.x1,
                tc.y1,
                got,
                tc.want,
            )
        }
    }
}

// TestPMColor checks palette limits, sparse system entries, and packed RGB fallback.
func TestPMColor(t *testing.T) {
    const (
        windowIndex = -20      // SYSCLR_WINDOW.
        pageIndex   = -43      // SYSCLR_PAGEBACKGROUND.
        white       = 0xffffff // PM's default RGB for windows and notebook pages.
    )

    type colorCase struct {
        index int
        want  int
    }

    cases := []colorCase{{
        index: 0,
        want:  0xffffff,
    }, {
        index: 15,
        want:  0xcccccc,
    }, {
        index: 16,
        want:  0x000010,
    }, {
        index: -17,
        want:  0x000000,
    }, {
        index: windowIndex,
        want:  white,
    }, {
        index: -32,
        want:  0x000080,
    }, {
        index: pageIndex,
        want:  white,
    }, {
        index: -46,
        want:  0x808080,
    }, {
        index: -47,
        want:  0xffffd1,
    }, {
        index: -1 << 31,
        want:  0x000000,
    }}

    for _, tc := range cases {
        got := pmColor(tc.index)

        if got != tc.want {
            t.Errorf("pmColor(%d) = %#06x, want %#06x", tc.index, got, tc.want)
        }
    }
}
