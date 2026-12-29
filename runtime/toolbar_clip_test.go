package pm

import (
    "bytes"
    "image"
    "slices"
    "testing"
)

// clipButtonWidth and the related fixture dimensions use logical PM pels.
// All four sides overhang a holder nested in the frame's top strip.
const (
    clipButtonWidth  = 40
    clipButtonHeight = 24
    holderLeft       = 15
    holderBottom     = 8
    holderWidth      = 29
    holderHeight     = 16
    overLeft         = 3
    overBottom       = 5
    clipButtonID     = 0x71ab // Guest-defined ID independent of either parent.
)

// clippedToolbar creates a standard frame, two holders and a single
// WC_BUTTON whose notification owner remains the original strip.
func clippedToolbar(t *testing.T, kind int) (m *Machine, button, holder, other int) {
    t.Helper()

    const (
        class       = systemClassPrefix | wcStatic
        stripHeight = 32
        origin      = 0  // Align the strip with the client and the second holder with the strip.
        stripID     = 47 // Private IDs for unrelated frame children.
        firstID     = 48
        secondID    = 49
        owner       = 0 // Index of the guest's BN_PAINT callback.
    )

    m = newCallbackMachine(t, nil)
    m.imports = []boundImport{{flatExport: &flatExport{name: "Holder", call: paintToolbarBackground}}}
    m.process.mainSuspended = true
    frame := m.winCreateStdWindow(params{hwndDesktop, wsVisible, nullPointer, class})
    size := m.sizes[m.clientHWND]
    strip := m.winCreateWindow(params{
        frame, class, nullPointer, wsVisible,
        origin, size[1], size[0], stripHeight, frame, hwndTop, stripID,
    })

    m.winSubclassWindow(params{strip, trapAddress(owner)})

    holder = m.winCreateWindow(params{
        strip, class, nullPointer, wsVisible,
        holderLeft, holderBottom, holderWidth, holderHeight, strip, hwndTop, firstID,
    })
    other = m.winCreateWindow(params{
        strip, class, nullPointer, wsVisible,
        size[0] / 2, origin, clipButtonWidth, stripHeight, strip, hwndTop, secondID,
    })
    button = m.winCreateWindow(params{
        holder, systemClassPrefix | wcButton, nullPointer, wsVisible | kind | bsNoPointerFocus,
        -overLeft, -overBottom, clipButtonWidth, clipButtonHeight, strip, hwndTop, clipButtonID,
    })
    m.formatted = true

    m.layoutToolbar()
    m.winUpdateWindow(params{button})

    return m, button, holder, other
}

// TestToolbarAncestorClip checks both stock and owner-drawn buttons.
// Reparenting and clearing the crop must keep the same complete art.
func TestToolbarAncestorClip(t *testing.T) {
    const (
        single  = 1                  // The only push button in the strip.
        density = logicalDPI * 3 / 2 // Fractional scale exercises both edges.
        start   = 0                  // Move to the second holder's lower left.
    )

    for _, kind := range []int{bsPushButton, bsUserButton} {
        m, h, group, other := clippedToolbar(t, kind)
        top := clipButtonHeight - overBottom - holderHeight
        expected := image.Rect(overLeft, top, overLeft + holderWidth, top + holderHeight)

        if len(m.Buttons) != single || m.Buttons[0].Clip != expected {
            t.Fatalf("kind %#x expected visible local bounds %v, got %+v", kind, expected, m.Buttons)
        }

        old := m.Buttons[0]
        art := m.ToolbarSurface(old, density)
        minimum := m.ToolbarMinimumWidth()

        if old.X != holderLeft - overLeft || old.Y != holderBottom - overBottom ||
            old.W != clipButtonWidth || old.H != clipButtonHeight || art == nil ||
            art.Bounds().Size() != image.Pt(clipButtonWidth * density / logicalDPI, clipButtonHeight * density / logicalDPI) ||
            old.OwnerDraw && old.surface == nil {
            t.Fatal("the holder changed the original button surface", old)
        }

        m.winSetWindowPos(params{group, hwndTop, start, start, unusedParam, unusedParam, swpMove})

        if len(m.Buttons) != single || m.Buttons[0].Clip != expected ||
            m.Buttons[0].X != -overLeft || m.Buttons[0].Y != -overBottom {
            t.Fatal("a negative origin suppressed a partially visible button", m.Buttons)
        }

        m.winSetParent(params{h, other, pmTrue})
        m.winSetWindowPos(params{h, hwndTop, start, start, unusedParam, unusedParam, swpMove})

        if len(m.Buttons) != single || !m.Buttons[0].Clip.Empty() || m.Buttons[0].Handle != h ||
            m.Buttons[0].X != m.origins[other][0] || m.Buttons[0].Y != start {
            t.Fatal("the button retained the old ancestor clip after reparenting", m.Buttons)
        }

        full := m.Buttons[0]
        after := m.ToolbarSurface(full, density)
        delta := full.X + full.W - (holderLeft + holderWidth)

        if after == nil || !bytes.Equal(art.Pix, after.Pix) || full.surface != old.surface ||
            m.ToolbarMinimumWidth() != minimum + delta {
            t.Fatal("the original pixels or visible right edge changed after removing the crop")
        }

        m.winSetWindowPos(params{other, hwndTop, unusedParam, unusedParam, holderWidth, holderHeight, swpSize})

        resized := image.Rect(start, clipButtonHeight - holderHeight, holderWidth, clipButtonHeight)

        if len(m.Buttons) != single || m.Buttons[0].Clip != resized {
            t.Fatal("resizing the holder lost the upper or right crop", m.Buttons)
        }

        m.winSetParent(params{h, group, pmTrue})
        m.winSetWindowPos(params{h, hwndTop, holderWidth, start, unusedParam, unusedParam, swpMove})

        if len(m.Buttons) != 0 || m.ToolbarMinimumWidth() != 0 || m.ToolbarSurface(full, density) != nil {
            t.Fatal("a completely clipped button still occupied the toolbar")
        }
    }
}

// TestToolbarClipPointer checks the guest's original local coordinates.
// A captured release outside the holder must cancel, even inside the face.
func TestToolbarClipPointer(t *testing.T) {
    const (
        origin       = 0 // Left edge of the button, outside its holder.
        pointerClick = cmdSrcPushButton | pmTrue << wordBits
    )

    m, h, holder, _ := clippedToolbar(t, bsPushButton)
    inside := image.Pt(overLeft, clipButtonHeight - overBottom - holderHeight)
    outside := image.Pt(origin, inside.Y)
    at := m.origins[holder]
    strip := m.toolbarHandle()
    edges := []image.Point{inside, outside}

    for _, point := range edges {
        local := image.Pt(point.X - overLeft, clipButtonHeight - 1 - point.Y - overBottom)
        found := m.windowAt(strip, local.Add(image.Pt(at[0], at[1])), true)

        if (found == h) != (point == inside) {
            t.Fatal("the projected crop disagreed with PM hit testing", point, found)
        }
    }

    start := len(m.queue)

    for _, phase := range []string{"enter", "down", "context"} {
        if err := m.ToolbarPointer(h, phase, outside.X, outside.Y); err != nil {
            t.Fatal(err)
        }
    }

    if len(m.queue) != start || m.hotWindow == h {
        t.Fatal("a hidden part of the button received hover, press or context input")
    }

    send := func(msg int, pt image.Point) {
        point := m.surfacePoint(h, pt.X, pt.Y)

        m.winDefWindowProc(params{h, msg, point})
    }

    send(wmButton1Down, inside)
    send(wmMouseMove, outside)

    if m.pressed != nullHandle || m.buttonOrigin != h {
        t.Fatal("the button remained pressed outside the visible rectangle")
    }

    send(wmButton1Up, outside)

    if m.buttonOrigin != nullHandle || len(m.queue) != start {
        t.Fatal("release in a clipped area activated the button", queuedEvents(m.queue[start:]))
    }

    send(wmButton1Down, inside)
    send(wmButton1Up, inside)

    expected := event{strip, command, clipButtonID, pointerClick}

    if !slices.Equal(queuedEvents(m.queue[start:]), []event{expected}) {
        t.Fatal("visible release did not notify the owner exactly once", queuedEvents(m.queue[start:]))
    }

    send(wmButton1Down, inside)
    m.winSetWindowPos(params{h, hwndTop, holderWidth, origin, unusedParam, unusedParam, swpMove})

    if m.buttonOrigin != nullHandle || m.pressed != nullHandle {
        t.Fatal("the last visible pel disappeared during a press without ending tracking")
    }
}
