package pm

import (
    "image"
    "testing"

    "pmanywhere/internal/pmfont"
)

// TestWindowPSOwner borrows an inactive document's HPS from a nested
// dialog. PMGPI measurement and PMWIN drawing must use the owner's state.
func TestWindowPSOwner(t *testing.T) {
    const (
        family = "Courier"
        childX = 8 // Offset of the excluded child in client pels.
        childY = 6
        side   = 4
    )

    m := newAPIMachine(t)
    owner := m.Presentation
    window, child := owner.clientHWND, owner.next()
    owner.fonts[pair{window, defaultSetID}] = logicalFace(family, pmfont.Default.Size())
    owner.parents[child] = window
    owner.origins[child] = pair{childX, childY}
    owner.sizes[child] = pair{side, side}
    owner.values[pair{child, qwlStyle}] = wsVisible
    owner.values[pair{window, qwlStyle}] = wsVisible | wsClipChildren

    m.pushFrame()
    m.pushFrame()

    dialog := m.Presentation
    last := m.serial
    ps := callOrdinal(t, m, "PMWIN.757", window)
    clipped := callOrdinal(t, m, "PMWIN.749", window, hwndTop, psfClipChildren)

    if ps <= last || clipped <= ps || m.next() <= clipped || dialog != m.Presentation ||
        owner.cachedSpaces[ps].target != window || owner.cachedSpaces[clipped].target != window {
        t.Fatal("window spaces collided with a dialog or were borrowed from it")
    }

    if callOrdinal(t, m, "PMGPI.453", ps, testFontMetricsBytes, rasterPage) != pmTrue ||
        m.text(rasterPage) != family || m.Presentation != dialog {
        t.Fatal("measurement ignored the inactive client's font or activated the client")
    }

    m.putGPIRect(rasterPage, owner.clientRect(window))

    if callOrdinal(t, m, "PMWIN.743", ps, rasterPage, clrBlack) != pmTrue {
        t.Fatal("WinFillRect failed")
    }

    excluded := image.Rect(childX, childY, childX + side, childY + side)

    for y := range apiSurfaceExtent {
        for x := range apiSurfaceExtent {
            drawn := owner.surface.image.RGBAAt(x, apiSurfaceExtent - y - 1).A != 0

            if drawn == image.Pt(x, y).In(excluded) {
                t.Fatalf("owner clip failed at (%d, %d)", x, y)
            }
        }
    }

    if callOrdinal(t, m, "PMWIN.848", ps) != pmTrue ||
        callOrdinal(t, m, "PMWIN.848", clipped) != pmTrue ||
        m.Presentation != dialog || len(m.spaces) != 0 || len(owner.cachedSpaces) != 0 {
        t.Fatal("cross-frame release changed the active dialog or left a live PS")
    }

    checkGPIError(t, m, m.winReleasePS(params{ps}), pmFalse, pmerrInvHPS)
}

// TestWindowPSCallback enters a synchronous callback in the owner while
// the suspended sender still owns a PS. An HAB with the same numeric value
// must create a private PS in the caller's presentation.
func TestWindowPSCallback(t *testing.T) {
    m := newAPIMachine(t)
    owner := m.Presentation

    m.pushFrame()

    dialog := m.Presentation
    ps := m.winGetPS(params{dialog.clientHWND})
    restore := m.enterFrame(owner)
    private := callOrdinal(t, m, "PMGPI.369", ps, nullHandle, nullPointer, pagePixels)

    if private == nullHandle || owner.spaces[private] == nil || dialog.spaces[private] != nil {
        t.Fatal("an anchor was treated as a presentation space")
    }

    if callOrdinal(t, m, "PMGPI.517", ps, clrBlue) != pmTrue ||
        callOrdinal(t, m, "PMGPI.437", ps) != clrBlue ||
        owner.spaces[ps] != nil || m.Presentation != owner || m.messageSource() != dialog {
        t.Fatal("HPS dispatch did not preserve the suspended sender")
    }

    restore()

    if m.gpiQueryColor(params{ps}) != clrBlue || m.winReleasePS(params{ps}) != pmTrue ||
        m.Presentation != dialog || m.next() <= private {
        t.Fatal("the callback lost the selected color or the allocation sequence")
    }
}

// TestWindowPSLifetime keeps an owner paint separate from a sibling cache
// borrow. Destruction must retire every remaining HPS of the dying HWND.
func TestWindowPSLifetime(t *testing.T) {
    m := newAPIMachine(t)
    owner := m.Presentation
    window := owner.clientHWND

    m.pushFrame()

    dialog := m.Presentation
    last := m.serial
    paintPS := m.winBeginPaint(params{window})
    ps := m.winGetPS(params{window})

    if paintPS <= last || ps <= paintPS || m.next() <= ps || owner.activePaint(paintPS) == nil {
        t.Fatal("cross-frame paint allocation did not share the process handle sequence")
    }

    checkGPIError(t, m, m.winReleasePS(params{paintPS}), pmFalse, pmerrInvHPS)
    checkGPIError(t, m, m.winEndPaint(params{ps}), pmFalse, pmerrInvHPS)

    if m.winEndPaint(params{paintPS}) != pmTrue || owner.spaces[paintPS] != nil ||
        m.Presentation != dialog || owner.spaces[ps] == nil {
        t.Fatal("WinEndPaint released the wrong space")
    }

    restore := m.enterFrame(owner)
    owner.destroying[window] = true

    m.releaseWindowState(window)
    restore()
    checkGPIError(t, m, m.winGetPS(params{window}), nullHandle, pmerrInvalidHWND)
    checkGPIError(t, m, m.winReleasePS(params{ps}), pmFalse, pmerrInvHPS)

    if len(owner.cachedSpaces) != 0 || m.Presentation != dialog {
        t.Fatal("destroyed owner retained an HPS or reactivated")
    }
}
