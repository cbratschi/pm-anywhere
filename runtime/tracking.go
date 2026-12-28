package pm

import (
    "image"
    "strings"
    "unicode"
)

// trackRectOffset follows the three POINTL pairs in TRACKINFO.
// The remaining fields hold two RECTLs, two size pairs and a ULONG.
// These byte offsets are independent of host word size.
const (
    trackRectOffset   = 3 * pointBytes
    trackBoundsOffset = trackRectOffset + rectBytes
    trackMinOffset    = trackBoundsOffset + rectBytes
    trackMaxOffset    = trackMinOffset + pointBytes
    trackFlagsOffset  = trackMaxOffset + pointBytes
    trackInfoBytes    = trackFlagsOffset + dwordBytes
)

// tfLeft and the other TF_* flags identify movable edges and tracking
// restrictions in TRACKINFO.fs.
const (
    tfLeft          = 0x0001
    tfTop           = 0x0002
    tfRight         = 0x0004
    tfBottom        = 0x0008
    tfMove          = tfLeft | tfTop | tfRight | tfBottom
    tfGrid          = 0x0020
    tfAllInBoundary = 0x0080
)

// rectangleTrack holds the absolute constraints from TRACKINFO and a
// relative pointer delta. Only an accepted gesture modifies guest memory.
type rectangleTrack struct {
    window   int
    initial  image.Rectangle
    bounds   image.Rectangle
    minSize  image.Point
    maxSize  image.Point
    grid     image.Point
    step     image.Point
    border   image.Point
    flags    int
    anchor   image.Point
    position image.Point
    current  image.Rectangle
    done     bool
    cancel   bool
}

// scanCode translates host text and PM virtual keys to PC scan codes for
// the duration of the input event. It never queries the host keyboard.
func scanCode(ch rune, vk int) int {
    keys := map[int]int{
        vkBackspace: 14,
        vkTab:       15,
        vkNewline:   28,
        vkShift:     scanShiftLeft,
        vkCtrl:      scanCtrl,
        vkAlt:       scanAlt,
        vkF11:       scanF11,
        vkF12:       scanF12,
        vkEsc:       1,
        vkSpace:     57,
        vkPageUp:    73,
        vkPageDown:  81,
        vkEnd:       79,
        vkHome:      71,
        vkLeft:      75,
        vkUp:        72,
        vkRight:     77,
        vkDown:      80,
        vkInsert:    82,
        vkDelete:    83,
        vkEnter:     28,
    }

    if code := keys[vk]; code != 0 {
        return code
    }

    if vk >= vkF1 && vk <= vkF10 {
        return scanF1 + vk - vkF1
    }

    for i, row := range []string{"1234567890-=", "qwertyuiop[]", "asdfghjkl;'", "zxcvbnm,./"} {
        if offset := strings.IndexRune(row, unicode.ToLower(ch)); offset >= 0 {
            return [...]int{2, 16, 30, 44}[i] + offset
        }
    }

    return 0
}

// physicalKey reports pressed keys as a set high bit, with no access to
// physical keystrokes outside the guest session.
func (m *Machine) physicalKey(code int) int {
    mods := m.dragModifiers | m.windows.keyModifiers

    if _, down := m.display.held[code]; down {
        return keyPressed
    }

    if code != 0 && code == m.windows.scan ||
        (code == scanShiftLeft || code == scanShiftRight) && mods & kcShift != 0 ||
        code == scanCtrl && mods & kcCtrl != 0 ||
        code == scanAlt && mods & kcAlt != 0 {
        return keyPressed
    }

    return 0
}

// constrainAxis applies one side's size limits or translates the whole
// interval. A zero maximum denotes the available range on that axis.
func constrainAxis(start, end, delta, minimum, maximum int, low, high bool) (int, int) {
    if low && high {
        return start + delta, end + delta
    }

    if maximum <= 0 {
        maximum = 1 << 30
    }

    minimum = max(1, minimum)
    maximum = max(minimum, maximum)

    if low {
        start = min(end - minimum, max(end - maximum, start + delta))
    } else if high {
        end = min(start + maximum, max(start + minimum, end + delta))
    }

    return start, end
}

// update computes the rectangle from the original press. Reversing the
// drag therefore restores a clipped or grid-aligned edge without drift.
func (t *rectangleTrack) update(point image.Point) {
    t.position = point
    delta := point.Sub(t.anchor)

    if t.flags & tfGrid != 0 {
        delta.X = delta.X / max(1, t.grid.X) * max(1, t.grid.X)
        delta.Y = delta.Y / max(1, t.grid.Y) * max(1, t.grid.Y)
    }

    r := t.initial
    r.Min.X, r.Max.X = constrainAxis(
        r.Min.X,
        r.Max.X,
        delta.X,
        t.minSize.X,
        t.maxSize.X,
        t.flags & tfLeft != 0,
        t.flags & tfRight != 0,
    )
    r.Min.Y, r.Max.Y = constrainAxis(
        r.Min.Y,
        r.Max.Y,
        delta.Y,
        t.minSize.Y,
        t.maxSize.Y,
        t.flags & tfBottom != 0,
        t.flags & tfTop != 0,
    )

    if !t.bounds.Empty() {
        if t.flags & tfMove == tfMove {
            dx := min(t.bounds.Max.X - r.Max.X, max(t.bounds.Min.X - r.Min.X, 0))
            dy := min(t.bounds.Max.Y - r.Max.Y, max(t.bounds.Min.Y - r.Min.Y, 0))

            if t.flags & tfAllInBoundary == 0 {
                dx = min(t.bounds.Max.X - r.Min.X - 1, max(t.bounds.Min.X - r.Max.X + 1, 0))
                dy = min(t.bounds.Max.Y - r.Min.Y - 1, max(t.bounds.Min.Y - r.Max.Y + 1, 0))
            }

            r = r.Add(image.Pt(dx, dy))
        } else if t.flags & tfAllInBoundary != 0 {
            r = r.Intersect(t.bounds)
        }
    }

    if !r.Empty() {
        t.current = r
    }
}

// trackRectangle runs a cooperative WinTrackRect loop. Host motion and
// keyboard events resume the suspended import until acceptance or escape.
func (m *Machine) trackRectangle(hwnd, address int) int {
    if m.yieldUI == nil || address == 0 || m.windows.tracking != nil ||
        m.winIsWindow(params{nullHandle, hwnd}) == 0 {
        return 0
    }

    block := m.read(address, trackInfoBytes)
    point := func(offset int) image.Point {
        x := int(int32(le.Uint32(block[offset:])))
        y := int(int32(le.Uint32(block[offset + dwordBytes:])))

        return image.Pt(x, y)
    }
    track := &rectangleTrack{
        window:  hwnd,
        border:  point(0),
        grid:    point(pointBytes),
        step:    point(2 * pointBytes),
        initial: image.Rectangle{Min: point(trackRectOffset), Max: point(trackRectOffset + pointBytes)},
        bounds:  image.Rectangle{Min: point(trackBoundsOffset), Max: point(trackBoundsOffset + pointBytes)},
        minSize: point(trackMinOffset),
        maxSize: point(trackMaxOffset),
        flags:   int(le.Uint32(block[trackFlagsOffset:])),
        anchor:  image.Pt(m.pointer[0], m.pointer[1]),
    }

    if track.initial.Empty() || track.flags & tfMove == 0 {
        return 0
    }

    previous := m.capture
    track.current = track.initial
    track.position = track.anchor
    m.windows.tracking = track
    m.capture = hwnd
    m.dragTarget = hwnd

    defer func() {
        m.windows.tracking = nil
        m.capture = previous
        m.dragTarget = 0
        m.dragBorder = nil
        m.dragModifiers = 0
    }()

    for !track.done {
        m.dragBorder = nil

        m.toggleOutline(hwnd, track.current, max(1, track.border.X), max(1, track.border.Y))

        if !m.yieldUI(nil) {
            return 0
        }
    }

    if track.cancel {
        return 0
    }

    rect := track.current

    m.words(address + trackRectOffset, rect.Min.X, rect.Min.Y, rect.Max.X, rect.Max.Y)

    return 1
}

// trackKey accepts, cancels or moves a keyboard-controlled tracking session.
func (t *rectangleTrack) trackKey(vk int) {
    pos := t.position

    switch vk {
        case vkEsc:
            t.done, t.cancel = true, true

        case vkNewline, vkEnter:
            t.done = true

        case vkLeft:
            pos.X -= max(1, t.step.X)

        case vkUp:
            pos.Y += max(1, t.step.Y)

        case vkRight:
            pos.X += max(1, t.step.X)

        case vkDown:
            pos.Y -= max(1, t.step.Y)
    }

    t.update(pos)
}
