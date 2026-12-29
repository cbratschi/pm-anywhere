package pm

import (
    "image"
    "slices"
)

// paintClip keeps paint damage on the exact HPS returned by WinBeginPaint.
// A second PS acquired for the same window has an independent visible region.
type paintClip struct {
    window int
    space  int
    serial int               // Last handle allocated before this paint.
    damage []image.Rectangle // In device coordinates relative to the target.
    prior  *privatePaint     // Nil for a new cache PS released at WinEndPaint.
}

// privatePaint holds an application's state during a temporary association
// with a PM window. Painting cannot consume any caller-owned save levels.
type privatePaint struct {
    state  savedSpace
    device int
    bitmap int
    saved  []savedSpace
}

// beginPaintClip reserves a fresh cache PS or temporarily binds a private
// space. The returned handle is the one required by WinEndPaint. Zero
// leaves damage pending if the PS or the system clip could not be created.
func (p *Presentation) beginPaintClip(window, h int, damage []image.Rectangle) int {
    if len(p.paintClips) >= maxClipDepth {
        return nullHandle
    }

    limit, ok := p.windowMask(window, hwndTop, p.windowClipFlags(window))

    if !ok {
        return nullHandle
    }

    clip := paintClip{window: window, serial: p.serial}
    clip.damage, ok = windowIntersection(damage, limit)

    if !ok {
        return nullHandle
    }

    if h == nullHandle {
        h = p.borrowWindowPS(windowPS{target: window})

        if h == nullHandle {
            return nullHandle
        }
    } else {
        space := p.checkedSpace(h)

        if space == nil {
            return nullHandle
        }

        clip.prior = &privatePaint{
            state:  p.captureGraphics(h, space),
            device: space.device,
            bitmap: p.values[pair{h, psBitmap}],
            saved:  space.saved,
        }
        space.saved = nil
        space.device = window

        delete(p.values, pair{h, psBitmap})
    }

    clip.space = h
    p.paintClips = append(p.paintClips, clip)

    return h
}

// activePaint returns the innermost active paint for the supplied HPS.
func (p *Presentation) activePaint(h int) *paintClip {
    for i := len(p.paintClips) - 1; i >= 0; i-- {
        if p.paintClips[i].space == h {
            return &p.paintClips[i]
        }
    }

    return nil
}

// paintDamage returns the system drawing limit independently of the
// selected application region. Nil permits the entire window.
func (p *Presentation) paintDamage(h int) []image.Rectangle {
    if clip := p.activePaint(h); clip != nil {
        return clip.damage
    }

    ps, ok := p.cachedSpaces[h]

    if !ok {
        return nil
    }

    if ps.revision != p.clipRevision || ps.size != p.sizes[ps.target] {
        if !p.refreshWindowPS(&ps) {
            ps.limit = []image.Rectangle{}
        }

        p.cachedSpaces[h] = ps
    }

    return ps.limit
}

// windowIntersection combines two optional device regions. A nil input
// permits all pixels. A disjoint intersection must keep a non-nil slice.
func windowIntersection(a, b []image.Rectangle) ([]image.Rectangle, bool) {
    if a == nil {
        return b, true
    }

    if b == nil {
        return a, true
    }

    visible, ok := combineParts(a, b, regionIntersection)

    if visible == nil && ok {
        visible = []image.Rectangle{}
    }

    return visible, ok
}

// drawingClip intersects the presentation-page field, application region
// and system paint limit in device space. A selected but empty clip still
// suppresses all drawing.
func (p *Presentation) drawingClip(hwnd int) ([]image.Rectangle, bool) {
    parts, clipped := p.regionAndDamage(hwnd)
    space := p.spaces[hwnd]

    if space == nil || space.field == nil {
        return parts, clipped
    }

    field := space.deviceField()

    if !clipped {
        return []image.Rectangle{field}, true
    }

    visible := make([]image.Rectangle, 0, len(parts))

    for _, part := range parts {
        if r := part.Intersect(field); !r.Empty() {
            visible = append(visible, r)
        }
    }

    return visible, true
}

// regionAndDamage preserves the active application region and applies the
// temporary WinBeginPaint bounds. Either may be absent.
func (p *Presentation) regionAndDamage(hwnd int) ([]image.Rectangle, bool) {
    id := p.values[pair{hwnd, psClipRegion}]
    damage := p.paintDamage(hwnd)

    if id == nullHandle {
        return damage, damage != nil
    }

    parts := p.regionParts(id)

    if damage == nil {
        return parts, true
    }

    visible, ok := combineParts(parts, damage, regionIntersection)

    if !ok {
        return nil, true
    }

    return visible, true
}

// endPaintClip retires the matching cache space or restores the
// application's GPI attributes, original device and save levels. The
// caller retains preexisting regions selected during a temporary paint.
func (p *Presentation) endPaintClip(h int) bool {
    for i := len(p.paintClips) - 1; i >= 0; i-- {
        clip := p.paintClips[i]

        if clip.space != h {
            continue
        }

        if clip.prior == nil {
            p.freeCachedPS(h)
        } else {
            space := p.space(h)

            p.discardSpaceClips(h, space, noSavedClips)

            if clip.prior.bitmap != nullHandle {
                p.values[pair{h, psBitmap}] = clip.prior.bitmap
            } else {
                delete(p.values, pair{h, psBitmap})
            }

            space.device = clip.prior.device
            space.saved = clip.prior.saved

            p.applyGraphics(h, space, clip.prior.state)
        }

        p.paintClips = slices.Delete(p.paintClips, i, i + 1)

        return true
    }

    return false
}

// clipWindowRect converts the guest desktop or window bounds to a local PS.
func (m *Presentation) clipWindowRect(h int, base pair) image.Rectangle {
    origin, size := m.origin(h), m.sizes[h]

    if h == 1 {
        size = pair{systemValue(svCxScreen), systemValue(svCyScreen)}
    }

    x, y := origin[0] - base[0], origin[1] - base[1]

    return image.Rect(x, y, x + size[0], y + size[1])
}
