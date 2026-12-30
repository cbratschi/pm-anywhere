package pm

import (
    "image"
    "image/draw"
)

// lineMixROP maps PMGPI.H foreground mix selectors to the source and
// destination truth table used by combinePixels. A pattern is unnecessary.
var lineMixROP = [...]int{
    0xc, // FM_DEFAULT, overpaint.
    0xe, // FM_OR
    0xc, // FM_OVERPAINT
    0xc, // Reserved selector.
    0x6, // FM_XOR
    0xa, // FM_LEAVEALONE
    0x8, // FM_AND
    0x2, // FM_SUBTRACT
    0x4, // FM_MASKSRCNOT
    0x0, // FM_ZERO
    0x1, // FM_NOTMERGESRC
    0x9, // FM_NOTXORSRC
    0x5, // FM_INVERT
    0xd, // FM_MERGESRCNOT
    0x3, // FM_NOTCOPYSRC
    0xb, // FM_MERGENOTSRC
    0x7, // FM_NOTMASKSRC
    0xf, // FM_ONE
}

// pelAddress identifies a device point and, for a raster target, the
// corresponding top-down storage location. A nil surface uses retained marks.
type pelAddress struct {
    device image.Point
    pixel  image.Point
    image  image.Image
}

// locatePel transforms a world point, checks clipping and resolves its
// current storage. Reading a pel must leave the current position unchanged.
func (m *Machine) locatePel(h, at int, write bool) (pelAddress, int) {
    s := m.checkedSpace(h)

    if s == nil {
        return pelAddress{}, pmerrInvHPS
    }

    if !m.guestBuffer(at, pointBytes, readAccess) {
        return pelAddress{}, pmerrParameterRange
    }

    point := m.gpiPoint(at)
    device, valid := s.worldToDevice().apply(point)

    if !valid {
        return pelAddress{}, pmerrInvCoordinate
    }

    if write {
        if _, visible := m.outputPoint(h, point); !visible {
            return pelAddress{}, pmerrPelClipped
        }
    }

    loc := pelAddress{device: image.Pt(device[0], device[1])}

    if parts, clipped := m.drawingClip(h); clipped {
        inside := false

        for _, part := range parts {
            if loc.device.In(part) {
                inside = true

                break
            }
        }

        if !inside {
            return pelAddress{}, pmerrPelClipped
        }
    }

    if m.metafileOutput(h) != nil {
        if !write {
            return pelAddress{}, pmerrInvDCType
        }

        return loc, rcOK
    }

    window := m.drawingWindow(h)
    size := m.sizes[window]
    bitmap := m.bitmaps[m.values[pair{h, psBitmap}]]

    switch {
        case bitmap != nil:
            loc.image = bitmap
            bounds := bitmap.Bounds()
            loc.pixel = image.Pt(bounds.Min.X + device[0], bounds.Max.Y - 1 - device[1])

        case m.devices[s.device] == memoryDevice:
            return pelAddress{}, pmerrNoBitmapSelected

        case m.containers[h] != nil && m.containers[h].target != nil:
            loc.image = m.containers[h].target
            loc.pixel = image.Pt(device[0], size[1] - 1 - device[1])

        case m.workerFrame && window == m.clientHWND && m.surface != nil:
            loc.image = m.surface.image
            loc.pixel = image.Pt(device[0], loc.image.Bounds().Max.Y - 1 - device[1])

        case size[0] <= 0 || size[1] <= 0:
            return pelAddress{}, pmerrPelUnavailable

        case !loc.device.In(image.Rect(0, 0, size[0], size[1])):
            return pelAddress{}, pmerrPelClipped
    }

    if loc.image != nil && !loc.pixel.In(loc.image.Bounds()) {
        return pelAddress{}, pmerrPelClipped
    }

    return loc, rcOK
}

// pelRGB samples the selected raster, visible bitmap layer or retained mark.
func (p *Presentation) pelRGB(h int, loc pelAddress) int {
    if loc.image != nil {
        return packedRGB(loc.image.At(loc.pixel.X, loc.pixel.Y))
    }

    window := p.drawingWindow(h)

    if picture := p.windowPicture(window); picture != nil && picture.Image != nil {
        point := image.Pt(loc.device.X, p.sizes[window][1] - 1 - loc.device.Y)

        if window == p.clientHWND {
            point = point.Sub(image.Pt(picture.X, picture.Y))
        }

        if rgb, visible := picture.samplePel(point); visible {
            return rgb
        }
    }

    return p.markColor(window, loc.device.X, loc.device.Y)
}

// samplePel selects the source pel at the center of a logical device
// pel, matching the nearest-neighbor sampler in composeClient. Empty
// pixels between separate bitmap bands expose the retained background.
func (d *Drawing) samplePel(point image.Point) (int, bool) {
    const halfPels = 2 // Express a pel center as a whole number of half-pels.

    if point.X < 0 || point.Y < 0 || point.X >= d.W || point.Y >= d.H {
        return 0, false
    }

    bounds := d.Image.Bounds()
    x := bounds.Min.X + (point.X * halfPels + 1) * bounds.Dx() / (d.W * halfPels)
    y := bounds.Min.Y + (point.Y * halfPels + 1) * bounds.Dy() / (d.H * halfPels)
    color := d.Image.At(x, y)
    _, _, _, alpha := color.RGBA()

    return packedRGB(color), alpha != 0
}

// gpiQueryPel returns an exact index in the current logical table or a
// packed RGB color in direct mode. A clipped read reports a PM error.
func (m *Machine) gpiQueryPel(p params) int {
    h := p[0]
    loc, code := m.locatePel(h, p[1], false)

    if code != rcOK {
        return m.gpiAltFailure(code)
    }

    rgb := m.pelRGB(h, loc)
    table, format, _ := m.colorEntries(h)

    if format == directRGB {
        return rgb
    }

    for i, entry := range table {
        if entry >= 0 && entry & rgbMask == rgb {
            return i
        }
    }

    return noColorIndex
}

// gpiSetPel applies the current line color and foreground mix immediately.
// PM neither moves the pen nor adds a pel to an open retained segment.
func (m *Machine) gpiSetPel(p params) int {
    h := p[0]
    loc, code := m.locatePel(h, p[1], true)

    if code == pmerrPelClipped {
        return pmTrue
    }

    if code != rcOK {
        return m.pmFailure(code)
    }

    mix := m.values[pair{h, psMix}]

    if mix < 0 || mix >= len(lineMixROP) {
        return m.pmFailure(pmerrParameterRange)
    }

    ink := m.resolveColor(h, m.gpiQueryColor(params{h}))

    if page := m.metafileOutput(h); page != nil {
        point := pair{loc.device.X, loc.device.Y}

        page.line(point, point, ink)

        return pmTrue
    }

    color := combinePixels(lineMixROP[mix], ink, m.pelRGB(h, loc))
    rgb := m.deviceRGB(h, color)

    if loc.image == nil {
        x, y := loc.device.X, loc.device.Y

        m.colorMark(h, x, y, x + linePel, y + linePel, rgb, false)

        return pmTrue
    }

    target, ok := loc.image.(draw.Image)

    if !ok {
        target = m.writableBitmap(h)
    }

    target.Set(loc.pixel.X, loc.pixel.Y, rasterColor(rgb))

    if m.surface != nil && loc.image == m.surface.image {
        m.surface.dirty = true
    }

    return pmTrue
}
