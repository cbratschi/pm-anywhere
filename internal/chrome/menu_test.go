package chrome

import "testing"

// TestMenuArrow checks the transparent ordinary cascade and the conditional
// button on a gray and a selected row. The reference is PMView's File Open
// illustration in its English OS/2 help book.
func TestMenuArrow(t *testing.T) {
    const (
        normal    = 18 // Side of the reference button in PM pixels.
        enlarged  = 27 // Same reference at 150 percent.
        clear     = 0
        opaque    = 255
        shadow    = 130 // Left and top edges of the recessed button.
        highlight = 254 // Right and bottom edges.
        face      = 206
        stem      = 2  // Near-black arrow stem.
        stemX     = 7  // First painted column in the reference.
        tipX      = 12 // Last painted column at the center.
    )

    for _, size := range []int{normal, enlarged} {
        regular := MenuArrow(size, false)
        conditional := MenuArrow(size, true)
        mid := size / 2
        edge := size - 1

        if regular.NRGBAAt(0, mid).A != clear || conditional.NRGBAAt(0, mid).A != opaque ||
            conditional.NRGBAAt(0, mid).R != shadow || conditional.NRGBAAt(edge, mid).R != highlight ||
            conditional.NRGBAAt(mid / 2, mid).R != face {
            t.Fatalf("wrong cascade frame at size %d", size)
        }

        for _, point := range []struct {
            x     int
            shade uint8
        }{
            {stemX, stem},
            {tipX, highlight},
        } {
            x := (point.x * size + normal / 2) / normal
            arrow := regular.NRGBAAt(x, mid)

            if arrow.A != opaque || arrow.R != point.shade || arrow != conditional.NRGBAAt(x, mid) {
                t.Fatalf("wrong arrow at (%d,%d) in a %d pixel cell", x, mid, size)
            }
        }
    }
}
