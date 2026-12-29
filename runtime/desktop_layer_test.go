package pm

import (
    "image"
    "testing"
)

// TestDesktopOwnerChain combines newer, text-only owners with an earlier
// unrelated desktop child sharing the focused window's procedure. The
// normalized owner and the real PM stacking order decide what is presented.
func TestDesktopOwnerChain(t *testing.T) {
    const (
        layerWidth  = 42 // Each guest desktop window occupies a separate area.
        layerHeight = 26
        gap         = 6
        stride      = layerWidth + gap
        origin      = 0
        otherProc   = 1 // A distinct synthetic class procedure.
        single      = 1 // Expected visible owner.
    )

    m := newAPIMachine(t)
    size := pair{layerWidth, layerHeight}
    unrelated := routingChild(m, hwndDesktop, pair{}, size)
    leaf := routingChild(m, hwndDesktop, pair{stride, origin}, size)
    root := routingChild(m, hwndDesktop, pair{stride * 2, origin}, size)
    field := routingChild(m, root, pair{}, size)
    m.focus = leaf
    m.owners[leaf] = field
    m.owners[root] = m.clientHWND
    m.procs[root] = trapAddress(otherProc)
    m.Labels = []TextRun{{Window: root, Text: "Parent"}}
    m.marks[unrelated] = []Mark{{W: layerWidth, H: layerHeight}}
    view := m.popupView()

    if view == nil || view.Handle != leaf || len(view.Parents) != single ||
        view.Parents[0].Handle != root || len(view.Parents[0].Runs) != single ||
        !m.popupTarget(root) || m.popupTarget(unrelated) {
        t.Fatal("a popup followed creation order, procedure or fill color instead of its owner")
    }

    pointer := m.pointer
    m.values[pair{root, qwlStyle}] &^= wsVisible

    if err := m.PopupMove(root, origin, origin); err != nil ||
        m.pointer != pointer || len(m.popupView().Parents) != 0 {
        t.Fatal("a hidden owner consumed a stale event", err)
    }

    m.values[pair{root, qwlStyle}] |= wsVisible
    m.owners[root] = leaf

    if len(m.popupView().Parents) != single {
        t.Fatal("an ownership cycle duplicated a desktop layer")
    }

    m.values[pair{leaf, qwlStyle}] &^= wsVisible

    if m.popupView() != nil || m.popupTarget(root) {
        t.Fatal("a hidden focus window blocked the client")
    }
}

// TestDesktopHitOrder checks an exposed lower window when an unrelated
// higher sibling occupies a different point. Transparent and rejecting
// class callbacks return their actual PM hit codes to the shared resolver.
func TestDesktopHitOrder(t *testing.T) {
    const (
        probeClass = "LayerProbe"
        offset     = 7 // Bottom-left coordinate of the lower desktop child.
        side       = 18
        sample     = offset + side / 2
        other      = offset + side
    )

    m := newCallbackMachine(t, nil)
    m.process.mainSuspended = true
    m.sizes[m.frameHWND] = pair{apiSurfaceExtent, apiSurfaceExtent}
    m.sizes[m.clientHWND] = m.sizes[m.frameHWND]
    m.focus = m.clientHWND
    lower := routingChild(m, hwndDesktop, pair{offset, offset}, pair{side, side})
    upper := routingChild(m, hwndDesktop, pair{other, other}, pair{side, side})
    m.fields[lower] = windowFields{class: probeClass}
    m.classes[probeClass] = windowClass{style: csHitTest}
    hit := htNormal

    var received []event

    observe := func(_ *Machine, p params) int {
        received = append(received, event{p[0], p[1], p[2], p[3]})

        return int(uint32(hit))
    }

    m.imports = []boundImport{{flatExport: &flatExport{name: probeClass, call: observe}}}
    m.pointer = pair{sample, sample}
    point := image.Pt(sample, sample)

    for _, code := range []int{htNormal, htDiscard, htError, htTransparent} {
        hit = code
        received = nil

        h, _, err := m.surfaceHit(m.clientHWND, point)
        want := nullHandle

        switch code {
            case htNormal:
                want = lower

            case htTransparent:
                want = m.clientHWND
        }

        if err != nil || h != want || m.focus != m.clientHWND ||
            len(received) != 1 || received[0] != (event{lower, wmHitTest, m.localPointer(lower), unusedParam}) {
            t.Fatalf("hit %d returned %#x with messages %v: %v", code, h, received, err)
        }
    }

    m.origins[upper] = m.origins[lower]
    received = nil

    if h, _, err := m.surfaceHit(m.clientHWND, point); err != nil || h != upper || len(received) != 0 {
        t.Fatal("a covered lower window was hit", err)
    }
}
