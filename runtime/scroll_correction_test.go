package pm

import "testing"

// TestScrollProgrammaticClamp checks SBM_SETSCROLLBAR updates from the
// application. The control moves and repaints without reporting a user drag.
func TestScrollProgrammaticClamp(t *testing.T) {
    const (
        flags   = fcfVertScroll | fcfHorzScroll
        first   = 4 // A range with room above and below each endpoint.
        last    = 12
        outside = 1 // Unit beyond each inclusive endpoint.
        bounds  = first | last << wordBits
    )

    m := newAPIMachine(t)

    m.words(rasterPage, flags)

    frame := m.winCreateStdWindow(params{hwndDesktop, wsVisible, rasterPage, systemClassPrefix | wcStatic})

    if frame == nullHandle {
        t.Fatal("failed to create the standard frame")
    }

    m.queue = nil

    for _, h := range []int{m.verticalControl(), m.horizontalControl()} {
        serial := m.paintSerial

        requests := []struct{ pos, want int }{
            {first - outside, first},
            {first, first},
            {last + outside, last},
            {first - outside, first},
        }

        for _, request := range requests {
            if m.send(h, sbmSetScrollbar, request.pos, bounds) != pmTrue ||
                m.send(h, sbmQueryPos, unusedParam, unusedParam) != request.want ||
                m.send(h, sbmQueryRange, unusedParam, unusedParam) != bounds {
                t.Fatalf("scrollbar %#x lost range or position for %d", h, request.pos)
            }

            if len(m.queue) != 0 {
                t.Fatalf("setting %#x to %d queued an input message %v", h, request.pos, queuedEvents(m.queue))
            }
        }

        if m.paintSerial == serial {
            t.Fatal("moving the slider did not invalidate its appearance")
        }
    }
}
