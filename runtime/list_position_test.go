package pm

import "testing"

// TestListPositionFlags exercises both PM positioning calls with the same
// partial row. SWP_NOADJUST bypasses adjustment for a single request.
// LS_NOADJUSTPOS preserves the height for every request.
func TestListPositionFlags(t *testing.T) {
    const (
        skipAdjust = 0x0040 // SWP_NOADJUST in PMWIN.H.
        moveSize   = swpMove | swpSize
        oneRecord  = 1
        normal     = 0 // No class-specific style.
        reserved   = 0 // Unused fields of the guest SWP.
        listID     = 115
        origin     = 0 // Parent-relative coordinates in PM pels.
        x          = 17
        y          = 13
        pitch      = 11
        borders    = 4 // Both recessed Warp 4 edges.
        whole      = 2 * pitch + borders
        partial    = whole + 5 // Five surplus pels below the second row.
    )

    type trial struct {
        style, flags, want int
    }

    cases := []trial{
        {normal, moveSize | skipAdjust, partial},
        {normal, moveSize, whole},
        {lsNoAdjustPos, moveSize, partial},
        {lsNoAdjustPos, moveSize | skipAdjust, partial},
    }

    for _, batch := range []bool{false, true} {
        m := newAPIMachine(t)

        for i, c := range cases {
            h := m.addSystemControl(
                listID + i,
                wcListBox,
                c.style,
                "",
                origin,
                origin,
                registryHeight,
                registryHeight,
            )
            m.controls[h].port.height = pitch

            var rc int

            if batch {
                m.words(rasterPage, c.flags, partial, registryWidth, y, x, hwndTop, h, reserved, reserved)

                rc = callOrdinal(t, m, "PMWIN.863", unusedParam, rasterPage, oneRecord)
            } else {
                rc = callOrdinal(t, m, "PMWIN.875", h, hwndTop, x, y, registryWidth, partial, c.flags)
            }

            if rc != pmTrue || callOrdinal(t, m, "PMWIN.837", h, rasterPage) != pmTrue {
                t.Fatalf("failed list positioning or query, batch %t", batch)
            }

            got := swpRequest(m.read(rasterPage, swpBytes))

            if got[2] != x || got[3] != y || got[4] != registryWidth || got[5] != c.want {
                t.Errorf(
                    "style %#x flags %#x batch %t got %v, want height %d",
                    c.style,
                    c.flags,
                    batch,
                    got[2:6],
                    c.want,
                )
            }
        }
    }
}
