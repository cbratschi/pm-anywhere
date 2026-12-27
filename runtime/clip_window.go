package pm

import "image"

// paintClip separates a temporary paint PS from a retained WinGetPS on the
// same window. Both use the window handle to address the drawing surface.
type paintClip struct {
    window   int
    saved    int
    serial   int  // Last handle allocated before this paint.
    implicit bool // True when the caller passed a null presentation space.
}

// beginPaintClip preserves the application's clip. A cache PS starts with
// the current window bounds, even after a resize or a modal dialog.
func (p *Presentation) beginPaintClip(window, ps int) bool {
    if len(p.paintClips) >= 64 {
        return false
    }

    key := pair{window, psClipRegion}
    clip := paintClip{
        window:   window,
        saved:    p.values[key],
        serial:   p.serial,
        implicit: ps == 0,
    }

    p.paintClips = append(p.paintClips, clip)

    if clip.implicit {
        delete(p.values, key)
    }

    return true
}

// endPaintClip restores the previous clip and retires the temporary PS's
// selected region. It returns false if no active paint matched the window.
// Regions borrowed from the caller remain available.
func (p *Presentation) endPaintClip(window int) bool {
    for i := len(p.paintClips) - 1; i >= 0; i-- {
        clip := p.paintClips[i]

        if clip.window != window {
            continue
        }

        p.paintClips = append(p.paintClips[:i], p.paintClips[i + 1:]...)

        key := pair{window, psClipRegion}
        current := p.values[key]

        if clip.implicit && current > clip.serial {
            delete(p.regions, current)
            delete(p.bands, current)
        }

        if clip.saved != 0 && p.regionType(clip.saved) != 0 {
            p.values[key] = clip.saved
        } else {
            delete(p.values, key)
        }

        return true
    }

    return false
}

// clipSession remembers the caller's application clip while a window PS
// uses a temporary visible region. A zero handle represents a nested WinGetPS.
type clipSession struct {
    region int
    saved  int
}

// clipWindow intersects the application clip with a guest window, its
// ancestors and optional sibling or child exclusions. No host HWND is used.
func (m *Machine) clipWindow(p params) int {
    h, relative, flags := p[0], p[1], p[2]

    if flags &^ 0x3f != 0 || m.pmAPI("WinIsWindow", params{0, h}) == 0 ||
        relative != 0 && m.pmAPI("WinIsWindow", params{0, relative}) == 0 ||
        len(m.clipSessions[h]) >= 64 || len(m.regions) >= 1024 {
        return 0
    }

    base := m.origin(h)
    bounds := m.clipWindowRect(h, base)

    if relative != 0 && relative != h {
        bounds = bounds.Intersect(m.clipWindowRect(relative, base))
    }

    if flags & 0x26 != 0 {
        for parent, depth := m.parents[h], 0; parent != 0 && depth < 64; depth++ {
            bounds = bounds.Intersect(m.clipWindowRect(parent, base))

            if parent == relative || parent == hwndDesktop || m.parents[parent] == parent {
                break
            }

            parent = m.parents[parent]
        }
    }

    parts := []image.Rectangle{bounds}
    previous := m.values[pair{h, psClipRegion}]

    if previous != 0 {
        var ok bool

        parts, ok = combineParts(parts, m.regionParts(previous), 6)

        if !ok {
            return 0
        }
    }

    if flags & 0x18 != 0 {
        for child, parent := range m.parents {
            sibling := flags & 8 != 0 && parent == m.parents[h] && child > h
            descendant := flags & 16 != 0 && parent == h

            if !sibling && !descendant || m.destroying[child] ||
                m.values[pair{child, qwlStyle}] & wsVisible == 0 {
                continue
            }

            next, ok := subtractRegion(parts, []image.Rectangle{m.clipWindowRect(child, base)})

            if !ok {
                return 0
            }

            parts = next
        }
    }

    if m.clipSessions == nil {
        m.clipSessions = make(map[int][]clipSession)
    }

    id := m.next()

    m.replaceRegion(id, parts)

    m.values[pair{h, psClipRegion}] = id
    m.clipSessions[h] = append(m.clipSessions[h], clipSession{region: id, saved: previous})

    return h
}

// clipWindowRect converts the guest desktop or window bounds to a local PS.
func (m *Machine) clipWindowRect(h int, base pair) image.Rectangle {
    origin, size := m.origin(h), m.sizes[h]

    if h == 1 {
        size = pair{systemValue(svCxScreen), systemValue(svCyScreen)}
    }

    x, y := origin[0] - base[0], origin[1] - base[1]

    return image.Rect(x, y, x + size[0], y + size[1])
}

// releaseClip restores the previous application region after a nested PS.
func (p *Presentation) releaseClip(h int) {
    stack := p.clipSessions[h]

    if len(stack) == 0 {
        return
    }

    top := stack[len(stack) - 1]

    if len(stack) == 1 {
        delete(p.clipSessions, h)
    } else {
        p.clipSessions[h] = stack[:len(stack) - 1]
    }

    if top.region != 0 {
        p.values[pair{h, psClipRegion}] = top.saved

        delete(p.regions, top.region)
        delete(p.bands, top.region)
    }
}
