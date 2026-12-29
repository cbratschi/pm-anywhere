package pm

import (
    "image"
    "slices"
)

// Mark is a retained GPI primitive in top-left logical pixels. Dotted lines
// use every second pixel. Disk fills the circle inside its inclusive PM bounds.
// Scrollbar arrows retain three vertices via Triangle until device scaling.
// RGB is independent of host palettes.
type Mark struct {
    X, Y, W, H, RGB int
    Dotted          bool
    Disk            bool
    arrow           scrollDirection
    pixels          *image.RGBA // Immutable copy of a dense child blit, in original device bounds.
}

// pmPalette holds the default GPI colors in CLR index order.
var pmPalette = [...]int{
    0xffffff, // CLR_BACKGROUND
    0x0000ff, // CLR_BLUE
    0xff0000, // CLR_RED
    0xff00ff, // CLR_PINK
    0x00ff00, // CLR_GREEN
    0x00ffff, // CLR_CYAN
    0xffff00, // CLR_YELLOW
    0x000000, // CLR_NEUTRAL
    0x808080, // CLR_DARKGRAY
    0x000080, // CLR_DARKBLUE
    0x800000, // CLR_DARKRED
    0x800080, // CLR_DARKPINK
    0x008000, // CLR_DARKGREEN
    0x008080, // CLR_DARKCYAN
    0x804000, // CLR_BROWN
    0xcccccc, // CLR_PALEGRAY
}

// pmColorEntry distinguishes a defined black color from an unused index.
type pmColorEntry struct {
    rgb     int
    defined bool
}

// pmSpecialColors is indexed by the magnitude of a negative GPI or PM
// system color index. Gaps fall back to the caller's packed RGB value.
var pmSpecialColors = [...]pmColorEntry{
    1: {0x000000, true}, // CLR_BLACK
    2: {0xffffff, true}, // CLR_WHITE
    5: {0x808080, true}, // CLR_FALSE
    6: {0xffffff, true}, // Legacy white alias.

    17: {0x000000, true}, // SYSCLR_WINDOWTEXT
    18: {0x000000, true}, // SYSCLR_MENUTEXT
    19: {0x000000, true}, // SYSCLR_WINDOWFRAME
    20: {0xffffff, true}, // SYSCLR_WINDOW
    21: {0xcccccc, true}, // SYSCLR_MENU
    26: {0x000000, true}, // SYSCLR_WINDOWSTATICTEXT
    27: {0x000000, true}, // SYSCLR_OUTPUTTEXT
    32: {0x000080, true}, // SYSCLR_HILITEBACKGROUND
    33: {0xffffff, true}, // SYSCLR_HILITEFOREGROUND
    34: {0xcccccc, true}, // SYSCLR_DIALOGBACKGROUND
    38: {0x000000, true}, // SYSCLR_BUTTONDEFAULT
    39: {0x808080, true}, // SYSCLR_BUTTONDARK
    40: {0xcccccc, true}, // SYSCLR_BUTTONMIDDLE
    41: {0xffffff, true}, // SYSCLR_BUTTONLIGHT
    42: {0xffffff, true}, // SYSCLR_FIELDBACKGROUND
    43: {0xffffff, true}, // SYSCLR_PAGEBACKGROUND
    44: {0x000080, true}, // SYSCLR_MENUHILITEBGND
    45: {0xffffff, true}, // SYSCLR_MENUHILITE
    46: {0x808080, true}, // SYSCLR_MENUDISABLEDTEXT
}

// pmColor resolves a PM color index and treats unrecognized values as 24-bit RGB.
func pmColor(index int) int {
    if index >= 0 && index < len(pmPalette) {
        return pmPalette[index]
    }

    if index < 0 && index > -len(pmSpecialColors) {
        color := pmSpecialColors[-index]

        if color.defined {
            return color.rgb
        }
    }

    return index & rgbMask
}

// coveredBy tests complete containment in a top-left client rectangle.
func (r Mark) coveredBy(bounds image.Rectangle) bool {
    return r.X >= bounds.Min.X && r.X + r.W <= bounds.Max.X &&
        r.Y >= bounds.Min.Y && r.Y + r.H <= bounds.Max.Y
}

// dropCoveredMarks discards older strokes fully covered by an opaque
// rectangle. The area uses bottom-left PM coordinates.
func (p *Presentation) dropCoveredMarks(h int, area image.Rectangle) {
    height := p.sizes[h][1]
    bounds := image.Rect(area.Min.X, height - area.Max.Y, area.Max.X, height - area.Min.Y)
    old := p.marks[h]
    kept := old[:0]

    for _, r := range old {
        if r.coveredBy(bounds) {
            continue
        }

        kept = append(kept, r)
    }

    p.markCount -= len(old) - len(kept)

    clear(old[len(kept):])

    p.marks[h] = kept
}

// mark records only the visible part of a primitive for a window PS.
func (p *Presentation) mark(h, x1, y1, x2, y2, ink int, dotted bool) {
    p.colorMark(h, x1, y1, x2, y2, p.resolveColor(h, ink), dotted)
}

// colorMark clips and retains a resolved RGB stroke. A full background
// replacement on a retained PS also clears partly offscreen text. Compare
// the final color before coalescing adjacent bitmap scan lines.
func (p *Presentation) colorMark(h, x1, y1, x2, y2, rgb int, dotted bool) {
    space := p.spaces[h]
    h = p.drawingWindow(h)
    size, ok := p.sizes[h]

    if !ok || size[0] > maxSurfaceAxis || size[1] > maxSurfaceAxis {
        return
    }

    x1, y1 = max(0, x1), max(0, y1)
    x2, y2 = min(size[0], x2), min(size[1], y2)

    if x1 >= x2 || y1 >= y2 {
        return
    }

    // Subclassed controls often paint incremental updates with WinGetPS.
    // Drop fully covered rectangles to keep repeated changes bounded.
    //a status strip also repaints individual cells without WM_PAINT
    retained := space != nil && space.segments.mode & retainOnly != 0

    if !dotted && retained && x1 == 0 && y1 == 0 && x2 == size[0] && y2 == size[1] {
        p.clearText(h)
    } else if !dotted && (retained || len(p.dialogItems) > 0 ||
        h != nullHandle && h == p.children[pair{p.frameHWND, statusID}]) {
        area := image.Rect(x1, y1, x2, y2)

        p.dropCoveredMarks(h, area)
        p.dropCoveredText(h, area)
    }

    previous := p.marks[h]

    if !dotted && len(previous) > 0 && y2 - y1 == 1 {
        //a sampled trace can use thousands of consecutive one-pixel segments
        last := &previous[len(previous) - 1]

        if last.pixels == nil && !last.Dotted && last.arrow == noArrow && !last.Disk &&
            last.H == 1 && last.Y == size[1] - y2 &&
            last.RGB == rgb && x1 <= last.X + last.W && x2 >= last.X {
            left := min(x1, last.X)
            last.W = max(x2, last.X + last.W) - left
            last.X = left

            p.paintSerial++

            return
        }
    }

    if len(previous) >= maxWindowMarks || p.markCount >= maxSessionMarks {
        return
    }

    p.marks[h] = append(p.marks[h], Mark{
        X:      x1,
        Y:      size[1] - y2,
        W:      x2 - x1,
        H:      y2 - y1,
        RGB:    rgb,
        Dotted: dotted,
    })

    p.markCount++
    p.paintSerial++
}

// markColor resolves the retained destination under a PM point. A window's
// latest opaque fill covers earlier fills in the same presentation space.
func (p *Presentation) markColor(h, x, y int) int {
    y = p.sizes[h][1] - 1 - y

    for i := len(p.marks[h]) - 1; i >= 0; i-- {
        r := p.marks[h][i]

        if x >= r.X && y >= r.Y && x < r.X + r.W && y < r.Y + r.H {
            if r.pixels != nil {
                source := r.pixels.Bounds().Min

                return packedRGB(r.pixels.RGBAAt(source.X + x - r.X, source.Y + y - r.Y))
            }

            if r.arrow == arrowDown {
                //SBMP_COMBODOWN leaves the corners below the base transparent
                dx := 2 * (x - r.X) + 1 - r.W
                dy := 2 * (y - r.Y) + 1

                if max(dx, -dx) * 2 * r.H > r.W * (2 * r.H - dy) {
                    continue
                }
            }

            if r.Disk {
                radius := r.W / 2
                dx, dy := x - r.X - radius, y - r.Y - radius

                if dx * dx + dy * dy > radius * (radius + 1) {
                    continue
                }
            }

            return r.RGB
        }
    }

    return 0xcccccc
}

// rectMark records a packed color, bypassing any indexed GPI palette.
func (p *Presentation) rectMark(h, x1, y1, x2, y2, rgb int) {
    p.colorMark(h, x1, y1, x2, y2, rgb, false)
}

// invertRect toggles the background and any complete pointer copies inside
// the supplied lower-left PM rectangle.
func (m *Machine) invertRect(h, at int) {
    if at == 0 {
        return
    }

    l, b := int(int32(m.word(at))), int(int32(m.word(at + 4)))
    r, t := int(int32(m.word(at + 8))), int(int32(m.word(at + 12)))

    if l >= r || b >= t {
        return
    }

    m.rectMark(h, l, b, r, t, m.markColor(h, l, b) ^ 0xffffff)

    for i := range m.icons {
        icon := &m.icons[i]

        if icon.Window == h && icon.X >= l && icon.Y >= b &&
            icon.X + icon.W <= r && icon.Y + icon.H <= t {
            icon.Inverted = !icon.Inverted
        }
    }
}

// toggleOutline applies DB_DESTINVERT to the captured selection. Redrawing
// the same clipped strips cancels the previous outline without changing the
// retained paint or using its mark budget. Corners belong to one strip only.
func (m *Machine) toggleOutline(h int, bounds image.Rectangle, dx, dy int) {
    size := m.sizes[h]
    clip := image.Rect(0, 0, size[0], size[1])
    l, b, r, t := bounds.Min.X, bounds.Min.Y, bounds.Max.X, bounds.Max.Y
    bottom := min(t, b + dy)
    top := max(bottom, t - dy)
    left := min(r, l + dx)
    edges := [...]image.Rectangle{
        image.Rect(l, b, r, bottom),
        image.Rect(l, top, r, t),
        image.Rect(l, bottom, left, top),
        image.Rect(max(left, r - dx), bottom, r, top),
    }

    var segments [4]Mark

    outline := segments[:0]

    for _, edge := range edges {
        part := edge.Intersect(clip)

        if part.Empty() {
            continue
        }

        outline = append(outline, Mark{
            X:   part.Min.X,
            Y:   size[1] - part.Max.Y,
            W:   part.Dx(),
            H:   part.Dy(),
            RGB: 0xffffff,
        })
    }

    if slices.Equal(m.dragBorder, outline) {
        m.dragBorder = m.dragBorder[:0]

        return
    }

    m.dragBorder = append(m.dragBorder[:0], outline...)
}

// WinDrawBorder uses the low DB_ROP bits for the raster operation and
// independent DB_RAISED and DB_DEPRESSED flags for the two PM edge colors.
const (
    dbDestInvert = 0x0002
    dbROP        = 0x0007
    dbRaised     = 0x0400
    dbDepressed  = 0x0800
)

// drawBorder draws the four inner strips requested by WinDrawBorder.
// A captured inversion remains separate so repainting selected rows cannot erase it.
func (m *Machine) drawBorder(p params) {
    h, at, flags := p[0], p[1], p[6]

    if at == nullPointer {
        return
    }

    rect := m.gpiRect(at)
    l, b := rect.Min.X, rect.Min.Y
    r, t := rect.Max.X, rect.Max.Y
    dx, dy := min(p[2], rect.Dx()), min(p[3], rect.Dy())

    if dx <= 0 || dy <= 0 {
        return
    }

    ink := pmColor(int(int32(p[4])))
    upper, lower := ink, ink

    switch {
        case flags & dbROP == dbDestInvert:
            if h != nullHandle && h == m.dragTarget {
                m.toggleOutline(h, rect, dx, dy)

                return
            }

            upper = m.markColor(h, l, b) ^ rgbMask
            lower = upper

        case flags & dbDepressed != 0:
            upper, lower = scrollShadow, scrollHighlight

        case flags & dbRaised != 0:
            upper, lower = scrollHighlight, scrollShadow
    }

    m.rectMark(h, l, b, r, b + dy, lower)
    m.rectMark(h, l, t - dy, r, t, upper)
    m.rectMark(h, l, b + dy, l + dx, t - dy, upper)
    m.rectMark(h, r - dx, b + dy, r, t - dy, lower)
}

// vector advances the current point and records or draws line segments.
// Coordinates stay in world units until each primitive reaches its destination.
func (m *Machine) vector(h, point, count int, draw bool) int {
    const maxPolylinePoints = 1024 // Bound guest POINTL decoding for a single order.

    if point == nullPointer || count < onePoint || count > maxPolylinePoints {
        return pmFalse
    }

    data := m.read(point, count * pointBytes)
    prev := m.positions[h]
    s := m.spaces[h]

    for i := range count {
        next := pointPair(data[i * pointBytes:])

        if s != nil && s.path.open {
            if draw {
                s.path.add([]pair{prev, next}, false)
            } else {
                s.path.moved = true
            }
        } else if draw {
            visible, ok := m.retainOrder(h, graphicOrder{kind: orderLine, start: prev, end: next})

            if !ok {
                return pmFalse
            }

            if visible {
                m.outputLine(h, prev, next)
            }
        }

        prev = next
    }

    m.positions[h] = prev

    return pmTrue
}

// dottedLine preserves the phase of an OS/2 stroke after direction changes,
// clipping and conversion to top-left coordinates. LINETYPE_ALTERNATE starts
// transparent, while LINETYPE_DOT starts with the foreground color.
func (p *Presentation) dottedLine(h, x0, y0, x1, y1 int, alternate bool) {
    start, end, limit := x0, x1, p.sizes[h][0]
    vertical := x0 == x1

    if vertical {
        start, end, limit = y0, y1, p.sizes[h][1]
    }

    low, high := max(0, min(start, end)), min(limit - 1, max(start, end))
    parity := start & 1

    if alternate {
        parity ^= 1
    }

    if low & 1 != parity {
        low++
    }

    if high & 1 != parity {
        high--
    }

    if high < low {
        return
    }

    if vertical {
        p.mark(h, x0, low, x0 + 1, high + 1, p.inks[h], true)
    } else {
        p.mark(h, low, y0, high + 1, y0 + 1, p.inks[h], true)
    }
}

// offsetMarks projects one child window into the host canvas.
func offsetMarks(out, src []Mark, x, y int) []Mark {
    for _, mark := range src {
        mark.X += x
        mark.Y += y
        out = append(out, mark)
    }

    return out
}

// RGB returns the color selected when the string was drawn. A control
// without explicit GPI attributes uses its standard PM color.
func (r TextRun) RGB() int {
    if r.resolved != 0 {
        return r.resolved - 1
    }

    if r.Color == 0 {
        return 0
    }

    return pmColor(r.Color)
}
