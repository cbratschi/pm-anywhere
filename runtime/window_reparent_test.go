package pm

import (
    "image"
    "slices"
    "testing"
)

// TestReparentExposure exchanges visible and object parents without changing
// the child's dimensions. The guest decides whether PM redraws either side.
func TestReparentExposure(t *testing.T) {
    const (
        class    = systemClassPrefix | wcStatic
        panel    = wsVisible | wsClipChildren
        edge     = 0  // Panels align with the client's lower edge.
        side     = 48 // Logical dimensions in PM pels.
        x        = 3
        y        = 8
        width    = 23
        height   = 14
        id       = 47 // A private child ID, independent of the frame controls.
        observer = 0  // The only guest procedure in the synthetic module.
    )

    m := newCallbackMachine(t, nil)
    frame := m.winCreateStdWindow(params{hwndDesktop, wsVisible, nullPointer, class})
    client := m.clientHWND
    left := m.winCreateWindow(params{client, class, nullPointer, panel, edge, edge, side, side})
    right := m.winCreateWindow(params{client, class, nullPointer, panel, side, edge, side, side})
    child := m.winCreateWindow(params{hwndObject, class, nullPointer, wsVisible, x, y, width, height, client, hwndTop, id})

    if frame == nullHandle || m.parents[frame] != hwndDesktop || m.parents[client] != frame {
        t.Fatal("incomplete standard frame")
    }

    var paints []int

    observe := func(m *Machine, p params) int {
        if p[1] == paint {
            paints = append(paints, p[0])

            ps := m.winBeginPaint(params{p[0]})

            m.winEndPaint(params{ps})
        }

        return pmFalse
    }

    m.imports = []boundImport{{flatExport: &flatExport{name: "Observe", call: observe}}}

    for _, h := range []int{left, right, child} {
        m.winUpdateWindow(params{h})
        m.winSubclassWindow(params{h, trapAddress(observer)})
    }

    m.winSetVisibleRegionNotify(params{child, pmTrue})

    enabled := event{child, wmVRNEnabled}
    disabled := event{child, wmVRNDisabled}
    start := len(m.queue)

    if callOrdinal(t, m, "PMWIN.865", child, left, pmTrue) != pmTrue ||
        !slices.Equal(m.updateParts(child), []image.Rectangle{image.Rect(edge, edge, width, height)}) ||
        m.winUpdateWindow(params{child}) != pmTrue || !slices.Equal(paints, []int{child}) ||
        !slices.Equal(queuedEvents(m.queue[start:]), []event{enabled}) {
        t.Fatalf(
            "reattaching a visible child left updates %v, paints %v and messages %v",
            m.updateParts(child),
            paints,
            queuedEvents(m.queue[start:]),
        )
    }

    if m.winSetParent(params{left, child, pmTrue}) != pmFalse ||
        m.takePMError(false) & wordMask != pmerrInvalidHWND || m.parents[left] != client {
        t.Fatal("an ancestor was moved into its own subtree")
    }

    start = len(m.queue)

    m.winSetParent(params{child, left, pmTrue})
    m.winSetParent(params{child, right, pmFalse})

    if !slices.Equal(queuedEvents(m.queue[start:]), []event{disabled, enabled}) {
        t.Fatalf("moving without redraw produced %v", queuedEvents(m.queue[start:]))
    }

    if len(m.updateParts(child)) != 0 || len(m.updateParts(left)) != 0 || len(m.updateParts(right)) != 0 {
        t.Fatal("an unchanged parent or disabled redraw damaged a window")
    }

    if m.parents[child] != right || m.children[pair{right, id}] != child || m.owners[child] != client ||
        m.origins[child] != (pair{x, y}) || m.sizes[child] != (pair{width, height}) {
        t.Fatal("reparenting changed child identity, owner or geometry")
    }

    start = len(m.queue)

    m.winSetParent(params{child, hwndObject, pmTrue})

    if !slices.Contains(queuedEvents(m.queue[start:]), disabled) {
        t.Fatal("detaching a child left its visible region enabled")
    }

    old := image.Rect(x, y, x + width, y + height)

    if !slices.Equal(m.updateParts(right), []image.Rectangle{old}) || len(m.updateParts(child)) != 0 {
        t.Fatalf("detaching a child exposed parent %v and child %v", m.updateParts(right), m.updateParts(child))
    }

    m.winShowWindow(params{left, pmFalse})
    m.winSetParent(params{child, left, pmTrue})

    if len(m.updateParts(child)) != 0 {
        t.Fatal("reattaching below a hidden parent requested a paint")
    }
}

// TestFrameStripExtent checks a frame whose guest puts a status panel below
// the client and a nested panel above it. All positions use bottom-up PM pels.
func TestFrameStripExtent(t *testing.T) {
    const (
        class    = systemClassPrefix | wcStatic
        left     = 0  // Each strip spans the full frame width.
        base     = 0  // The status panel starts at the frame's lower edge.
        lower    = 17 // Heights in logical pels, independent of frame border metrics.
        upper    = 26
        cropped  = 7  // Number of top rows outside the virtual desktop.
        lowerID  = 37 // Guest-assigned sibling IDs.
        upperID  = 38
        desktopX = 51 // Frame offset from the desktop in logical PM pels.
        desktopY = 28
        outside  = -1 // A pel below the local lower edge.
    )

    for _, flags := range []int{noFrameBorder, fcfBorder, fcfSizeBorder, fcfDlgBorder} {
        m := newAPIMachine(t)

        m.words(rasterPage, flags)

        frame := m.winCreateStdWindow(params{hwndDesktop, wsVisible, rasterPage, class})
        client := m.clientHWND
        width, height := m.sizes[frame][0], m.sizes[frame][1]
        top := lower + height

        m.winSetWindowPos(params{client, hwndTop, left, lower, width, height, swpMove})
        m.winCreateWindow(params{frame, class, nullPointer, wsVisible, left, base, width, lower, frame, hwndTop, lowerID})

        strip := m.winCreateWindow(params{frame, class, nullPointer, wsVisible, left, top, width, upper, frame, hwndTop, upperID})
        nested := m.winCreateWindow(params{strip, class, nullPointer, wsVisible, left, base, width, upper})
        bounds := image.Rect(left, base, width, upper)

        if frame == nullHandle || m.parents[frame] != hwndDesktop || m.parents[client] != frame ||
            m.parents[strip] != frame || m.parents[nested] != strip || m.ToolbarHeight() != upper {
            t.Fatalf("frame flags %#x did not produce a complete strip hierarchy", flags)
        }

        region := m.next()
        m.regions[region] = image.Rectangle{}

        if m.winQueryVisibleRegion(params{nested, region}) != regionRectangle ||
            m.regions[region] != bounds || m.winIsWindowShowing(params{nested}) != pmTrue {
            t.Fatalf("frame flags %#x clipped the strip to %v, want %v", flags, m.regions[region], bounds)
        }

        m.winSetWindowPos(params{frame, hwndTop, desktopX, desktopY, width, height, swpMove})

        x, y := width / 2, top + upper / 2

        m.words(rasterPage, x, y)

        if hit := m.winWindowFromPoint(params{frame, rasterPage, pmTrue}); hit != nested ||
            m.winWindowFromPoint(params{frame, rasterPage, pmFalse}) != strip {
            t.Errorf("frame flags %#x local hit %#x, want nested panel %#x", flags, hit, nested)
        }

        m.words(rasterPage, x, outside)

        if m.winWindowFromPoint(params{frame, rasterPage, pmTrue}) != nullHandle {
            t.Errorf("frame flags %#x accepted a point below the parent", flags)
        }

        m.words(rasterPage, desktopX + x, desktopY + y)

        if hit := m.winWindowFromPoint(params{hwndDesktop, rasterPage, pmTrue}); hit != nested ||
            m.winWindowFromPoint(params{hwndDesktop, rasterPage, pmFalse}) != frame {
            t.Errorf("frame flags %#x desktop hit %#x, want nested panel %#x", flags, hit, nested)
        }

        m.winShowWindow(params{strip, pmFalse})

        if m.winWindowFromPoint(params{hwndDesktop, rasterPage, pmTrue}) != hwndDesktop {
            t.Errorf("frame flags %#x hidden panel extended the frame", flags)
        }

        m.winShowWindow(params{strip, pmTrue})

        bottom := systemValue(svCyScreen) - top - upper + cropped
        bounds.Max.Y -= cropped

        m.winSetWindowPos(params{frame, hwndTop, left, bottom, width, height, swpMove})

        if m.winQueryVisibleRegion(params{nested, region}) != regionRectangle || m.regions[region] != bounds {
            t.Fatalf("frame flags %#x lost desktop clip, got %v, want %v", flags, m.regions[region], bounds)
        }
    }
}
