package pm

import "image"

// maxClipDepth bounds nested paint and presentation space acquisitions.
const maxClipDepth = 64

// winGetScreenPS returns the private screen presentation space.
func (m *Machine) winGetScreenPS(_ params) int {
    const screenPS = 2 // Virtual screen drawing target.

    return screenPS
}

// winGetPS borrows a window drawing space with an independent clip level.
func (m *Machine) winGetPS(p params) int {
    h := max(p[0], hwndDesktop)

    if active := m.clipSessions[h]; len(active) > 0 {
        if len(active) >= maxClipDepth {
            return nullHandle
        }

        m.clipSessions[h] = append(active, clipSession{})
    }

    return h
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
    return m.clipWindow(p)
}

// winReleasePS restores the previous clip and publishes completed worker text when
// needed.
func (m *Machine) winReleasePS(p params) int {
    m.releaseClip(p[0])

    //a worker can redraw part of a line after the main thread's last paint
    if m.workerID != mainThreadID && m.hasCaret && p[0] == m.clientHWND {
        m.repaintClient()
    }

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
    m.drawBorder(p)

    return pmTrue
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

    if !view.beginPaintClip(hwnd, p[1], parts) {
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

    if p[1] != nullHandle && view.drawingWindow(p[1]) == hwnd {
        return p[1]
    }

    return hwnd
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

// winEndPaint restores the paint window's clip for implicit and private spaces.
func (m *Machine) winEndPaint(p params) int {
    view := m.messageFrame(p[0])

    view.endPaintClip(view.drawingWindow(p[0]))

    return pmTrue
}
