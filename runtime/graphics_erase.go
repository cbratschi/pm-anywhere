package pm

import (
    "image"
    "image/draw"

    xdraw "golang.org/x/image/draw"
)

// sysClrWindow is the display reset color in the default PM table.
const sysClrWindow = -20 // SYSCLR_WINDOW in PMWIN.H.

// oneEraseBand identifies a single rectangle that can replace an entire surface.
const oneEraseBand = 1

// eraseColor resolves CLR_BACKGROUND independently of GpiSetBackColor.
// The default table follows SYSCLR_WINDOW. A loaded palette uses entry
// zero and LCOLF_RGB interprets the same zero as literal black.
func (p *Presentation) eraseColor(h int) int {
    _, format, _ := p.colorEntries(h)

    if format == defaultColorTable {
        return p.systemColor(sysClrWindow)
    }

    return p.resolveColor(h, clrBackground)
}

// gpiErase resets the associated device through its current clip. The
// erase bypasses primitive mixing, drawing controls, boundary collection
// and segment storage, including when the caller has a segment open.
func (m *Machine) gpiErase(p params) int {
    h := p[0]
    space := m.checkedSpace(h)

    if space == nil {
        return m.pmFailure(pmerrInvHPS)
    }

    if space.path.open {
        return m.pmFailure(pmerrInPath)
    }

    if space.device == nullHandle {
        return m.pmFailure(pmerrPSNotAssociated)
    }

    rgb := m.eraseColor(h)
    window := m.drawingWindow(h)

    switch {
        case m.recorders[space.device] != nil:
            return m.eraseMetafile(h, space, rgb)

        case m.devices[space.device] == memoryDevice:
            return m.eraseBitmap(h, rgb)

        case m.containers[window] != nil && m.containers[window].target != nil:
            origin := image.Pt(0, m.sizes[window][1])

            m.eraseRaster(h, m.containers[window].target, origin, rgb)

        case m.workerFrame && window == m.clientHWND && m.surface != nil:
            dst := m.surface.image
            origin := image.Pt(0, dst.Bounds().Max.Y)

            if len(m.eraseRaster(h, dst, origin, rgb)) != 0 {
                m.surface.dirty = true
            }

        default:
            return m.eraseWindow(h, window, rgb)
    }

    return pmTrue
}

// eraseBitmap replaces only visible pels in the selected memory bitmap.
// On a monochrome device the nearest black or white is the reset color.
// Preserve indexed bitmap storage and its palette across a partial erase.
func (m *Machine) eraseBitmap(h, rgb int) int {
    id := m.values[pair{h, psBitmap}]
    bitmap := m.bitmaps[id]

    if bitmap == nil {
        return m.pmFailure(pmerrNoBitmapSelected)
    }

    if m.bitmapDepth(id) == bitmapMono {
        monochrome := [...]int{pmColor(clrBlack), pmColor(clrWhite)}
        rgb = monochrome[closestIndex(monochrome[:], rgb)]
    } else {
        rgb = m.deviceRGB(h, rgb)
    }

    dst, ok := bitmap.(draw.Image)

    if !ok {
        dst = m.writableBitmap(h)
    }

    bounds := dst.Bounds()
    origin := image.Pt(bounds.Min.X, bounds.Max.Y)
    parts := m.eraseRaster(h, dst, origin, rgb)

    if icon, ok := m.planes[id]; ok && len(parts) != 0 {
        m.erasePointerPlane(id, icon, dst, parts)
    }

    return pmTrue
}

// erasePointerPlane updates the retained GpiWCBitBlt source as well as
// the memory bitmap. A partial erase preserves the remaining artwork and
// any older copies of the icon already published to a window.
func (m *Machine) erasePointerPlane(id int, icon IconRun, bitmap image.Image, parts []image.Rectangle) {
    bounds := bitmap.Bounds()
    device := image.Rectangle{Max: bounds.Size()}

    if len(parts) == oneEraseBand && parts[0] == bounds {
        delete(m.planes, id)

        return
    }

    art := m.Image.PointerIcon(icon)

    if art == nil || device.Dx() > maxIconAxis || device.Dy() > maxIconAxis {
        delete(m.planes, id)

        return
    }

    pixels := image.NewRGBA(device)

    xdraw.NearestNeighbor.Scale(pixels, device, art, art.Bounds(), draw.Src, nil)

    for _, part := range parts {
        draw.Draw(pixels, part.Sub(bounds.Min), bitmap, part.Min, draw.Src)
    }

    icon.artwork, icon.Source, icon.Inverted = pixels, device, false
    m.planes[id] = icon
}

// eraseRaster maps the PM origin to the bottom-left edge of the target.
// A memory bitmap uses its own origin. An owner-drawn item uses the
// window origin even when the image only stores its visible icon.
// Return the modified rectangles in top-down storage coordinates.
func (m *Machine) eraseRaster(h int, dst draw.Image, origin image.Point, rgb int) []image.Rectangle {
    offset := image.Pt(origin.X, 0)
    device := bitmapRows(dst.Bounds().Sub(offset), origin.Y)
    areas := m.transferAreas(h, device)
    ink := image.NewUniform(rasterColor(rgb))

    for i, area := range areas {
        areas[i] = bitmapRows(area, origin.Y).Add(offset)

        draw.Draw(dst, areas[i], ink, image.Point{}, draw.Src)
    }

    return areas
}

// eraseWindow retires overwritten strokes and foreground objects while
// preserving other windows and all holes in a disjoint device clip.
func (m *Machine) eraseWindow(h, window, rgb int) int {
    bounds := m.clientRect(window)

    if _, drawable := m.sizes[window]; !drawable || !m.liveWindow(window) {
        return m.pmFailure(pmerrInvDCType)
    }

    if bounds.Dx() > maxSurfaceAxis || bounds.Dy() > maxSurfaceAxis {
        return m.pmFailure(pmerrResourceDepletion)
    }

    areas := m.transferAreas(h, bounds)

    if len(areas) == 0 {
        return pmTrue
    }

    replacement := len(areas) == oneEraseBand && areas[0] == bounds &&
        (m.buttonPaint == nil || m.buttonPaint.handle != window)

    if (window != m.clientHWND || !replacement) && m.windowPicture(window) != nil {
        return m.erasePicture(window, bounds, areas, rgb)
    }

    room := min(maxWindowMarks - len(m.marks[window]), maxSessionMarks - m.markCount)

    if replacement {
        room += len(m.marks[window])
    }

    if len(areas) > room {
        return m.pmFailure(pmerrResourceDepletion)
    }

    if replacement {
        m.clearPaintSurface(window)
        m.recordMark(window, bounds, rgb, false)

        return pmTrue
    }

    for _, area := range areas {
        m.colorMark(h, area.Min.X, area.Min.Y, area.Max.X, area.Max.Y, rgb, false)
    }

    return pmTrue
}

// erasePicture updates a previously published WinDrawBitmap plane. The
// client and child hosts present that plane above ordinary GPI marks.
func (m *Machine) erasePicture(window int, bounds image.Rectangle, areas []image.Rectangle, rgb int) int {
    plan := screenBitmap{area: bounds, dest: bounds, parts: make([]image.Rectangle, len(areas))}
    ink := image.NewUniform(rasterColor(rgb))

    for i, area := range areas {
        plan.parts[i] = bitmapRows(area, bounds.Dy())
    }

    if window == m.clientHWND {
        //the partial client plan preserves every uncovered source pel
        if m.composeClient(plan, ink, false) != pmTrue {
            return m.pmFailure(pmerrResourceDepletion)
        }
    } else {
        if bounds.Dx() * bounds.Dy() > maxControlPixels {
            return m.pmFailure(pmerrResourceDepletion)
        }

        //freeze a preceding reversible selection and detach the published band
        if m.modal == nil {
            m.Drawing = m.DisplayDrawing()
        }

        m.bandSurface = nil

        if m.composeBand(window, bounds, plan, ink) != pmTrue {
            return m.pmFailure(pmerrResourceDepletion)
        }
    }

    for _, area := range areas {
        if m.buttonPaint == nil || m.buttonPaint.handle != window {
            m.dropCoveredMarks(window, area)
        }

        m.dropCoveredContent(window, area)
    }

    m.paintSerial++

    return pmTrue
}

// eraseMetafile records the reset as opaque device-space fills. GBOX
// includes the final pel, whereas device rectangles exclude their limit.
func (m *Machine) eraseMetafile(h int, space *graphicsSpace, rgb int) int {
    page := m.recorders[space.device]

    for _, area := range m.transferAreas(h, space.view) {
        page.box(pair{area.Min.X, area.Min.Y}, pair{area.Max.X - 1, area.Max.Y - 1}, metBoxFill, rgb)
    }

    if page.failed {
        return m.pmFailure(pmerrResourceDepletion)
    }

    return pmTrue
}
