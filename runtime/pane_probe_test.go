package pm

import (
    "fmt"
    "image"
    "strings"
    "testing"
)

// paneProbeClick presses and releases a point in PM client coordinates.
// Both delivery rows must name the target and report its local coordinates.
func paneProbeClick(t *testing.T, m *Machine, point image.Point, target string, local image.Point) {
    t.Helper()

    if err := m.Click(point.X, m.Canvas().Height - 1 - point.Y); err != nil {
        t.Fatal(err)
    }

    suffix := fmt.Sprintf(" %s x=%d y=%d", target, local.X, local.Y)

    var down, up string

    for _, run := range m.Canvas().Runs {
        text := strings.Join(strings.Fields(run.Text), " ")

        if strings.HasPrefix(text, "Down ") {
            down = text
        }

        if strings.HasPrefix(text, "Up ") {
            up = text
        }
    }

    if !strings.HasSuffix(down, suffix) || !strings.HasSuffix(up, suffix) {
        t.Fatalf("at %v want both events on%s, got %q and %q", point, suffix, down, up)
    }
}

// paneProbeView checks text and solid fills at the same parent boundaries.
// The first visible row and column start inside the back pane, whose actual
// origin is 28 pels left and 20 pels below its parent.
func paneProbeView(t *testing.T, m *Machine, edge int, visible, hidden []string) *image.RGBA {
    t.Helper()

    const (
        leftA   = 36 // BoardAX and BoardBX in PMPANE.PAS.
        leftB   = 336
        bottom  = 126 // BoardY in PM coordinates.
        across  = 191 // Horizontal Direct stroke through the square.
        upright = 16  // Center of the vertical stroke in each board.
    )

    v := m.Canvas()

    if v == nil || m.Busy() {
        t.Fatal("PM Pane Probe has no idle client")
    }

    labels := make(map[string]bool)

    for _, run := range v.Runs {
        labels[run.Text] = true
    }

    for _, text := range visible {
        if !labels[text] {
            t.Fatalf("missing pane text %q in %v", text, labels)
        }
    }

    for _, text := range append([]string{"L", "D"}, hidden...) {
        if labels[text] {
            t.Fatalf("covered pane text leaked: %q", text)
        }
    }

    layer := v.ControlLayer(logicalDPI)

    if layer == nil {
        t.Fatal("missing pane and control layer")
    }

    y := v.Height - 1 - across
    base := v.Height - 1 - bottom
    outside := layer.RGBAAt(0, base)
    inside := rasterColor(edge)

    for _, x := range []int{leftA, leftB} {
        if layer.RGBAAt(x, y) != inside || layer.RGBAAt(x + upright, base) != inside ||
            layer.RGBAAt(x - 1, y) != outside || layer.RGBAAt(x + upright, base + 1) != outside {
            t.Fatalf("incorrect parent clipping at x=%d or y=%d, expected edge color #%06x", x, bottom, edge)
        }
    }

    return layer
}

// paneProbeColor reads an uncluttered PM fill from the control layer at
// the given bottom-left client point, independently of any text drawn there.
func paneProbeColor(layer *image.RGBA, point image.Point) int {
    return packedRGB(layer.RGBAAt(point.X, layer.Rect.Dy() - 1 - point.Y))
}

// TestPaneProbe drives a real PMApp client with standard controls and six
// registered windows. Set PMANYWHERE_TEST_PMPANE to the private executable.
// The effect of direct writes behind the unclipped sibling on board B is
// deliberately reserved for observation on eCS.
func TestPaneProbe(t *testing.T) {
    const (
        back      = 0x008080 // CLR_DARKCYAN in the default OS/2 palette.
        alternate = 0x008000 // CLR_DARKGREEN after Paint back.
        direct    = 0xff00ff // CLR_PINK applied without invalidation.
    )

    m := runControlSample(t, "PMANYWHERE_TEST_PMPANE")
    front := []string{"A base", "A back", "A front", "B base", "B back", "B front"}
    joint := []string{"A joint", "B joint"}
    layer := paneProbeView(t, m, back, front, joint)

    //the same yellow spot maps to different controls after Move and Hide
    spotA := image.Pt(139, 191)
    spotB := image.Pt(439, 191)
    frontLocal := image.Pt(21, 23)
    backLocal := image.Pt(131, 85)
    gap := image.Pt(14, 160)    // Outside A, inside the overhanging rear layer.
    moved := image.Pt(203, 157) // Spot center after the front moves.
    base := image.Pt(260, 276)  // Upper right of the exposed base.
    yellow := pmColor(clrYellow)

    if m.Title() != "PM Pane Probe 1.0" ||
        paneProbeColor(layer, spotA) != yellow ||
        paneProbeColor(layer, spotB) != yellow {
        t.Fatal("missing original PM pane projection")
    }

    paneProbeClick(t, m, spotA, "A front", frontLocal)
    paneProbeClick(t, m, spotB, "B front", frontLocal)
    paneProbeClick(t, m, gap, "client", gap)
    paneProbeClick(t, m, base, "A base", image.Pt(224, 150))
    clickTrace(t, m, "Move")

    layer = paneProbeView(t, m, back, append(front, joint...), nil)

    if paneProbeColor(layer, spotA) != back || paneProbeColor(layer, moved) != yellow {
        t.Fatal("moving the front lost the yellow square or left a stale copy")
    }

    paneProbeClick(t, m, moved, "A front", frontLocal)
    paneProbeClick(t, m, spotA, "A back", backLocal)
    clickTrace(t, m, "Move")
    clickTrace(t, m, "Hide")
    paneProbeView(t, m, back, joint, []string{"A front", "B front"})
    paneProbeClick(t, m, spotB, "B back", backLocal)
    clickTrace(t, m, "Show")
    paneProbeView(t, m, back, front, joint)
    paneProbeClick(t, m, spotA, "A front", frontLocal)
    clickTrace(t, m, "Direct")

    layer = paneProbeView(t, m, direct, front, joint)

    if paneProbeColor(layer, spotA) != yellow {
        t.Fatal("direct draw crossed a WS_CLIPSIBLINGS boundary")
    }

    clickTrace(t, m, "Redraw all")
    paneProbeView(t, m, back, front, joint)
    clickTrace(t, m, "Paint back")
    paneProbeView(t, m, alternate, []string{"A back", "A front"}, []string{"A joint"})
    clickTrace(t, m, "Paint base")

    layer = paneProbeView(t, m, alternate, []string{"A base", "A front"}, []string{"A joint"})

    if paneProbeColor(layer, base) != pmColor(clrBlue) || paneProbeColor(layer, spotA) != yellow {
        t.Fatal("painting the base did not respect the WS_CLIPCHILDREN boundary")
    }

    clickTrace(t, m, "Redraw all")
    paneProbeView(t, m, alternate, front, joint)
}
