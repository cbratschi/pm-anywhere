package pm

import "testing"

// TestFrameStripRole changes the sibling IDs independently of the layout.
// The frame's lower strip remains visible when an adjacent tree takes space.
func TestFrameStripRole(t *testing.T) {
    const (
        width       = 480 // Frame width in logical pels.
        height      = 300
        left        = 105 // A full-height sibling to the left of the client.
        stripHeight = 20
        unrelatedID = 11    // This ID was formerly assumed to name a status bar.
        stripID     = 0x417 // Arbitrary guest-defined control ID.
    )

    p := newPresentation()
    strip, other := p.next(), p.next()
    p.sizes[p.frameHWND] = pair{width, height}
    p.sizes[p.clientHWND] = pair{width - left, height - stripHeight}
    p.origins[p.clientHWND] = pair{left, stripHeight}
    p.children[pair{p.frameHWND, unrelatedID}] = other
    p.children[pair{p.frameHWND, stripID}] = strip
    p.parents[strip], p.parents[other] = p.frameHWND, p.frameHWND
    p.sizes[strip], p.sizes[other] = pair{width, stripHeight}, pair{left, height - stripHeight}
    p.origins[other] = pair{0, stripHeight}
    p.values[pair{strip, qwlStyle}] = wsVisible

    if p.statusHandle() != strip || p.bottomStrip(other) {
        t.Fatal("a control ID overrode the frame layout")
    }

    p.systemClasses[strip] = wcScrollbar

    if p.statusHandle() != nullHandle {
        t.Fatal("a horizontal scrollbar was treated as a status bar")
    }

    delete(p.systemClasses, strip)
    p.setWindowStyle(strip, 0, wsVisible)

    if p.statusHandle() != nullHandle {
        t.Fatal("a hidden status bar was exposed to the host")
    }
}

// TestClippedTextReplacement refreshes the narrow end of a status strip.
// One stale glyph run extends beyond the right edge of the visible window.
func TestClippedTextReplacement(t *testing.T) {
    const (
        width       = 140 // Client width after the host has narrowed the frame.
        height      = 20
        inset       = 3 // Leave a margin inside each cell in logical pels.
        divider     = 90
        first       = "Files"
        last        = "31.544 MB free"
        repetitions = maxWindowLabels + 1
        wanted      = 2 // Repeated caption, distinct cell.
    )

    m := newRasterMachine(t, width, height)
    h := m.clientHWND
    run := TextRun{Window: h, X: inset, Y: inset, Text: first}

    for range repetitions {
        m.retainText(run, true)
    }

    run.X += divider

    m.retainText(run, true)

    if len(m.Labels) != wanted {
        t.Fatal("caption repaint dropped a cell or accumulated identical text")
    }

    m.mark(h, divider, 0, width, height, clrBlack, false)

    run.Text = last

    m.retainText(run, true)

    if run.Left() + run.Width() <= width {
        t.Fatal("the fixture must extend beyond the last visible cell")
    }

    m.mark(h, divider, 0, width, height, clrBlack, false)

    if len(m.Labels) != wanted - 1 || m.Labels[0].Text != first || m.Labels[0].X != inset {
        t.Fatal("opaque repaint left a clipped suffix or removed its neighbor")
    }
}
