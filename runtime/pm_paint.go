package pm

import "image"

// maxClipDepth limits nested WinBeginPaint calls on a presentation.
const maxClipDepth = 64

// winGetScreenPS borrows a cache space covering the virtual display.
func (m *Machine) winGetScreenPS(_ params) int {
    return m.borrowWindowPS(windowPS{target: hwndDesktop, screen: true})
}

// spaceFrame resolves a live HPS without creating an implicit space.
// A modal dialog can borrow its owner's window for measurement or drawing.
// Synchronous callbacks can refer back to spaces held by their sender.
func (p *Presentation) spaceFrame(h int) *Presentation {
    if h == nullHandle || p.spaces[h] != nil {
        return p
    }

    for view := range p.messageFrames {
        if view.spaces[h] != nil {
            return view
        }
    }

    return p
}

// winGetPS supplies the window's system clip and a fresh PS in default
// color index mode. Independent borrows retain their own GPI attributes.
func (m *Machine) winGetPS(p params) int {
    h := p[0]

    if owner := m.messageFrame(h); owner != m.Presentation {
        defer m.enterFrame(owner)()
    }

    if !m.liveWindow(h) {
        return m.pmFailure(pmerrInvalidHWND)
    }

    return m.borrowWindowPS(windowPS{target: h, relative: hwndTop, standard: true})
}

// windowPS separates the target and system clipping from an application's
// own clip region. A nil limit is unrestricted. An empty slice hides all.
type windowPS struct {
    serial   uint64 // Identifies this loan across nested owner callbacks.
    target   int
    relative int
    flags    int
    standard bool // WinGetPS uses the window's current class and style bits.
    screen   bool // WinGetScreenPS has no window exclusions.
    size     pair
    revision uint64
    limit    []image.Rectangle
}

// borrowWindowPS allocates a micro PS or reuses a released handle without
// inheriting any application attributes from a previous user of the slot.
func (p *Presentation) borrowWindowPS(ps windowPS) int {
    hwnd := ps.target

    if len(p.spaces) >= maxPresentationSpaces || !p.refreshWindowPS(&ps) {
        return nullHandle
    }

    if p.cachedSpaces == nil {
        p.cachedSpaces = make(map[int]windowPS)
    }

    var h int

    if n := len(p.cacheFree); n != 0 {
        h = p.cacheFree[n - 1]
        p.cacheFree = p.cacheFree[:n - 1]
    } else {
        h = p.next()
    }

    size := p.clientRect(hwnd).Size()
    space := p.sparePS

    if space == nil {
        space = new(graphicsSpace)
    }

    p.sparePS = nil

    p.psSerial++

    ps.serial = p.psSerial

    space.initialize(hwnd, pair{size.X, size.Y})

    space.options |= microSpace
    p.spaces[h] = space
    p.cachedSpaces[h] = ps

    return h
}

// freeCachedPS releases the logical colors, selected clip and fonts
// of one borrowed presentation space without disturbing the target.
func (p *Presentation) freeCachedPS(h int) {
    space := p.spaces[h]

    p.discardSpace(h)
    p.clearDrawingAttributes(h)
    delete(p.values, pair{h, psAttrMode})
    delete(p.values, pair{h, psBitmap})
    delete(p.cachedSpaces, h)

    if space != nil && p.sparePS == nil {
        *space = graphicsSpace{}
        p.sparePS = space
    }

    p.cacheFree = append(p.cacheFree, h)
}

// winFillRect fills a device rectangle through the selected presentation-space clip.
func (m *Machine) winFillRect(p params) int {
    if p[1] == nullPointer {
        return pmTrue
    }

    first := m.gpiPoint(p[1])
    last := m.gpiPoint(p[1] + pointBytes)
    rect := image.Rect(first[0], first[1], last[0], last[1])

    //preserve previous strokes for a complex clipped background
    if region := m.values[pair{p[0], psClipRegion}]; region != nullHandle {
        rect = rect.Intersect(m.regions[region])
    }

    m.paintDevice(p[0], rect, int(int32(p[2])), false)

    return pmTrue
}

// winGetClipPS acquires a window space with clipping relative to other windows.
func (m *Machine) winGetClipPS(p params) int {
    h, relative, flags := p[0], p[1], p[2]

    if owner := m.messageFrame(h); owner != m.Presentation {
        defer m.enterFrame(owner)()
    }

    if !m.liveWindow(h) || !m.validClipReference(h, relative) {
        return m.pmFailure(pmerrInvalidHWND)
    }

    return m.borrowWindowPS(windowPS{target: h, relative: relative, flags: flags})
}

// winReleasePS recycles a borrowed micro PS and publishes direct window
// drawing without asking a button owner to repeat its paint callback.
func (m *Machine) winReleasePS(p params) int {
    h := p[0]
    view := m.spaceFrame(h)
    window := view.cachedSpaces[h].target

    if window == nullHandle || view.activePaint(h) != nil {
        return m.pmFailure(pmerrInvHPS)
    }

    view.freeCachedPS(h)
    view.publishToolbarPS(window)

    view.fixedEdit = nil

    return pmTrue
}

// winRealizePalette reports no remapping on the virtual true-color display.
func (m *Machine) winRealizePalette(p params) int {
    const unchanged = 0 // Number of palette entries remapped on a true-color display.

    if p[2] != nullPointer {
        m.words(p[2], unchanged)
    }

    return unchanged
}

// winDrawText draws or measures guest text using the selected window font.
func (m *Machine) winDrawText(p params) int {
    return m.windowText(p)
}

// winDrawBitmap draws a bitmap at the requested location.
func (m *Machine) winDrawBitmap(p params) int {
    return m.drawBitmap(p)
}

// winDrawBorder draws a guest border using the supplied style and colors.
func (m *Machine) winDrawBorder(p params) int {
    return m.drawBorder(p)
}

// winInvertRect reverses the selected rectangle using the active clip.
func (m *Machine) winInvertRect(p params) int {
    m.invertRect(p[0], p[1])

    return pmTrue
}

// winEnableWindowUpdate acknowledges the guest update policy without disabling the
// host renderer.
func (m *Machine) winEnableWindowUpdate(_ params) int {
    return pmTrue
}

// winLockWindowUpdate acknowledges a guest drawing lock in the serialized PM loop.
func (m *Machine) winLockWindowUpdate(_ params) int {
    return pmTrue
}

// winScrollWindow invalidates the window after its logical scroll origin changes.
func (m *Machine) winScrollWindow(p params) int {
    // Repaint from the new logical scroll origin instead of blitting the
    // previous host canvas. Smooth-scroll steps coalesce into one paint.
    m.post(event{p[0], paint})

    return pmTrue
}

// winBeginPaint consumes the pending area and returns its bounding RECTL.
// A directly sent WM_PAINT has no queued damage and uses the whole window.
// An explicitly supplied presentation space retains its graphics and view.
func (m *Machine) winBeginPaint(p params) int {
    hwnd := p[0]
    view := m.messageFrame(hwnd)
    bounds := view.clientRect(hwnd)
    parts := view.updates[hwnd].parts

    if !view.liveWindow(hwnd) {
        return m.pmFailure(pmerrInvalidHWND)
    }

    if view != m.Presentation {
        defer m.enterFrame(view)()
    }

    h := view.beginPaintClip(hwnd, p[1], parts)

    if h == nullHandle {
        return nullHandle
    }

    view.finishUpdate(hwnd)

    //a later validation cannot clear invalidations received during this paint
    view.updates[hwnd] = windowUpdate{observed: true}

    if len(parts) == 0 {
        view.clearPaintSurface(hwnd)
    } else {
        bounds = regionBounds(parts).Intersect(bounds)
    }

    if p[2] != nullPointer {
        m.putGPIRect(p[2], bounds)
    }

    return h
}

// clearPaintSurface retires retained content only for a complete repaint.
// A partial update must preserve pixels outside its clip.
func (p *Presentation) clearPaintSurface(hwnd int) {
    p.clearText(hwnd)

    if p.modal != nil && p.modal.pictures[hwnd] != nil {
        delete(p.modal.pictures, hwnd)

        p.modal.picture = nil

        if p.bandTarget == hwnd {
            p.bandSurface = nil
        }
    }

    if hwnd == p.clientHWND && p.bandTarget == nullHandle {
        p.Drawing = nil
    }
}

// winEndPaint restores the clip for implicit and private spaces and
// publishes any toolbar drawing completed by a guest window procedure.
func (m *Machine) winEndPaint(p params) int {
    view := m.spaceFrame(p[0])
    window := view.drawingWindow(p[0])

    if !view.endPaintClip(p[0]) {
        return m.pmFailure(pmerrInvHPS)
    }

    view.publishToolbarPS(window)

    view.fixedEdit = nil

    return pmTrue
}
