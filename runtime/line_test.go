package pm

import "testing"

// TestAlternateLine checks the transparent leading pixel in all four
// directions, including lines clipped against the left of a tree viewport.
func TestAlternateLine(t *testing.T) {
    type strokeCase struct {
        x0, y0, x1, y1 int
        want           Mark
    }

    cases := []strokeCase{
        {16, 8, 27, 8, Mark{17, 31, 11, 1, 0, true}},
        {28, 8, 17, 8, Mark{17, 31, 11, 1, 0, true}},
        {17, 9, 17, 20, Mark{17, 19, 1, 11, 0, true}},
        {17, 21, 17, 10, Mark{17, 19, 1, 11, 0, true}},
        {-2, 10, 6, 10, Mark{1, 29, 5, 1, 0, true}},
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
        index: -32,
        want:  0x000080,
    }, {
        index: -43,
        want:  0xffffd5,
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
