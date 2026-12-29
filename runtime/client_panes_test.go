package pm

import (
    "image"
    "image/draw"
    "testing"
)

// TestDialogBorderChildren checks that a direct child does not obscure
// the controls of a guest panel. Frame trim changes only the outer geometry.
func TestDialogBorderChildren(t *testing.T) {
    const (
        panelLeft = 4       // Positions and sizes are client pels from the lower left.
        panelBase = 6
        panelW    = 36
        panelH    = 26
        inset     = 2       // Space between the panel and its button.
        buttonW   = panelW - 2 * inset
        buttonH   = panelH - 2 * inset
        directID  = 101     // Independent direct child at the top of the client.
        nestedID  = 102     // Push button parented by a guest panel.
        title     = "OK"
        center    = 2       // Divisor to sample the center of the button.
    )

    for _, border := range []int{fcfBorder, fcfDlgBorder} {
        m := newAPIMachine(t)
        m.workerFrame = false
        m.frameFlags = border
        client := m.clientHWND
        panel := routingChild(m, client, pair{panelLeft, panelBase}, pair{panelW, panelH})
        button := m.childWindow(params{
            panel, systemClassPrefix | wcButton, nullPointer, wsVisible | bsPushButton,
            inset, inset, buttonW, buttonH, panel, hwndTop, nestedID,
        })
        m.titles[button] = title

        m.childWindow(params{
            client, systemClassPrefix | wcStatic, nullPointer, wsVisible | ssText,
            panelLeft, apiSurfaceExtent - buttonH, buttonW, buttonH, client, hwndTop, directID,
        })

        //the parent moves after both controls exist
        moved := apiSurfaceExtent - panelW - panelLeft
        m.origins[panel] = pair{moved, panelBase}
        x := moved + inset + buttonW / center
        y := apiSurfaceExtent - (panelBase + inset + buttonH / center)
        visible := func() bool {
            for _, run := range m.Canvas().Runs {
                if run.Window == button && run.Text == title {
                    return true
                }
            }

            return false
        }

        if target, _ := m.buttonAt(x, y); target != button || !visible() {
            t.Fatalf("frame %#x lost a nested button after its panel moved", border)
        }

        m.values[pair{panel, qwlStyle}] &^= wsVisible

        if target, _ := m.buttonAt(x, y); target != nullHandle || visible() {
            t.Fatalf("frame %#x retained a button on a hidden panel", border)
        }
    }
}

// TestClientPanes checks a clipped nested child below a different sibling.
// Its text, icon and XOR border are separate layers in both host adapters.
func TestClientPanes(t *testing.T) {
    const (
        backdrop    = 0x001163 // Distinct solid colors expose leaks from any layer.
        parentFace  = 0x523302
        childFace   = 0x851533
        siblingFace = 0x556644
        clippedRows = 4                  // The child overhangs the bottom and left by four pels.
        iconSize    = 24                 // One-to-one source rectangle in the guest bitmap.
        hidden      = 0                  // WS_VISIBLE cleared.
        enlarged    = logicalDPI * 3 / 2 // 150 percent on a standard display.
        retina      = enlarged * 2       // The same scale with two physical pixels per point.
    )

    m := newAPIMachine(t)
    client := m.clientHWND
    parent := routingChild(m, client, pair{6, 4}, pair{52, 54})
    child := routingChild(m, parent, pair{-clippedRows, -clippedRows}, pair{28, 28})
    sibling := routingChild(m, client, pair{21, 3}, pair{24, 61})
    m.marks[client] = []Mark{{W: apiSurfaceExtent, H: apiSurfaceExtent, RGB: backdrop}}
    m.marks[parent] = []Mark{{W: 52, H: 54, RGB: parentFace}}
    m.marks[child] = []Mark{{W: 28, H: 28, RGB: childFace}}
    m.marks[sibling] = []Mark{{W: 24, H: 61, RGB: siblingFace}}
    m.Labels = []TextRun{{Window: child, X: 0, Y: 7, Text: "covered"}}
    art := image.NewRGBA(image.Rect(0, 0, iconSize, iconSize))

    draw.Draw(art, art.Rect, image.White, image.Point{}, draw.Src)

    m.icons = []IconRun{{Window: child, artwork: art, W: iconSize, H: iconSize, Source: art.Rect}}

    if !m.inversions.replace(child, []image.Rectangle{image.Rect(0, 0, 28, 28)}) {
        t.Fatal("could not record the child inversion")
    }

    view := m.Canvas()

    if view == nil || !m.TracksClientPointer() || m.InBrowser() {
        t.Fatal("plain frame lost its custom children")
    }

    //the child's full box is (2,36)-(30,64), exposed at (6,36)-(21,60)
    if len(view.Runs) != 1 || view.Runs[0].Left() + view.Runs[0].clip.Min.X != 6 ||
        view.Runs[0].Left() + view.Runs[0].clip.Max.X != 21 {
        t.Fatalf("child text lost its original origin or clip: %+v", view.Runs)
    }

    if len(view.Icons) != 1 || view.Icons[0].destination() != image.Rect(6, 40, 21, 60) ||
        view.Icons[0].Source != image.Rect(4, 0, 19, 20) {
        t.Fatalf("cropped icon: %+v", view.Icons)
    }

    if len(view.Outline) != 1 || view.Outline[0] != (Mark{X: 6, Y: 36, W: 15, H: 24, RGB: rgbMask}) {
        t.Fatalf("inverse clip: %+v", view.Outline)
    }

    for _, dpi := range []int{logicalDPI, enlarged, retina} {
        screen := image.NewRGBA(view.deviceClient(dpi))

        view.PaintAtDPI(screen, dpi)

        //all edges are absolute and half-open, including odd fractional boundaries
        for y := range screen.Rect.Dy() {
            for x := range screen.Rect.Dx() {
                pt := image.Pt(x, y)
                expected := backdrop

                switch {
                    case pt.In(scaledImage(21, 0, 24, 61, dpi)):
                        expected = siblingFace

                    case pt.In(scaledImage(6, 36, 15, 24, dpi)):
                        continue

                    case pt.In(scaledImage(6, 6, 52, 54, dpi)):
                        expected = parentFace
                }

                if got := screen.RGBAAt(x, y); got != rasterColor(expected) {
                    t.Fatalf("%d DPI at %v: %v, want %06x", dpi, pt, got, expected)
                }
            }
        }
    }

    m.values[pair{parent, qwlStyle}] = hidden

    if v := m.Canvas(); v == nil || len(v.Icons) != 0 || len(v.Runs) != 0 || len(v.Outline) != 0 {
        t.Fatal("hidden parent exposed child layers")
    }
}

// TestClientPaneSource checks magnification, reduction and an offset crop
// of an original bitmap. A visible fraction of one source pel is retained.
func TestClientPaneSource(t *testing.T) {
    full := image.Rect(10, 20, 50, 60)
    left := image.Rect(10, 20, 25, 60)
    detail := image.Rect(4, 4, 24, 24)
    large := image.Rect(0, 0, 80, 80)

    if got := paneSource(detail, full, left); got != image.Rect(4, 4, 12, 24) {
        t.Fatalf("magnified source %v", got)
    }

    if got := paneSource(large, full, left); got != image.Rect(0, 0, 30, 80) {
        t.Fatalf("reduced source %v", got)
    }
}

// TestClientPaneFrame checks a frame sibling and its own child whose
// positions do not coincide with either edge of the toolbar or status bar.
func TestClientPaneFrame(t *testing.T) {
    m := newAPIMachine(t)
    client := m.clientHWND
    m.origins[client] = pair{29, 11}
    panel := routingChild(m, m.frameHWND, pair{3, 16}, pair{24, 46})
    nested := routingChild(m, panel, pair{2, 2}, pair{31, 47})

    panes := m.clientPanes(true)
    expected := clientPane{
        handle: nested,
        box:    image.Rect(5, 10, 36, 57),
        clip:   image.Rect(5, 13, 27, 57),
    }

    if len(panes) != 3 || panes[0].handle != client || panes[1].handle != panel || panes[2] != expected {
        t.Fatalf("unexpected frame projection: %+v", panes)
    }
}

// TestClientPanePointer checks child-relative PM input with no toolbar.
// A disabled or destroyed child must not intercept an active click.
func TestClientPanePointer(t *testing.T) {
    const (
        hostX  = 13 // Logical host coordinates in the visible portion of the child.
        hostY  = 47
        localX = 4 // Corresponding PM coordinates within the child.
        localY = 7
    )

    m := newCallbackMachine(t, nil)
    m.process.mainSuspended = true
    m.imports = []boundImport{{flatExport: &flatExport{name: "CustomPane", call: (*Machine).winDefWindowProc}}}
    m.sizes[m.clientHWND] = pair{apiSurfaceExtent, apiSurfaceExtent}
    parent := routingChild(m, m.clientHWND, pair{6, 4}, pair{52, 54})
    child := routingChild(m, parent, pair{3, 5}, pair{32, 32})

    //the host point maps to (13,16) in the client and (4,7) in the child
    target, pt, hit, err := m.dialogSurface(hostX, hostY)

    if err != nil || target != child || pt != localX | localY << wordBits || hit != htNormal {
        t.Fatalf("child %d, point %#x, hit %#x: %v", target, pt, hit, err)
    }

    if _, err := m.MovePointer(hostX, hostY); err != nil || m.hotWindow != child {
        t.Fatalf("motion over %d, want %d: %v", m.hotWindow, child, err)
    }

    m.Disabled[parent] = true

    if target, _, _, err := m.dialogSurface(hostX, hostY); err != nil || target != nullHandle {
        t.Fatalf("disabled ancestor leaked input to %d: %v", target, err)
    }

    m.Disabled[parent] = false
    m.destroying[child] = true

    if target, _, _, err := m.dialogSurface(hostX, hostY); err != nil || target != parent {
        t.Fatalf("retired child obscured the parent, target %d: %v", target, err)
    }
}
