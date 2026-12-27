package pm

import "image"

// scrollLineUp and the other commands occupy the high word of WM_VSCROLL.
// Slider messages carry the signed position in the low word.
const (
    scrollLineUp = iota + 1
    scrollLineDown
    scrollPageUp
    scrollPageDown
    scrollTrack
    scrollPosition
    scrollEnd
)

// scrollbar stores the signed range and the application's visible and
// total units. Without a size request the slider uses a fixed extent.
type scrollbar struct {
    position, first, last int
    visible, total        int
}

// scrollMessage handles the WC_SCROLLBAR state messages for a frame or
// child control. It returns a packed query result or success for a setter.
func (m *Machine) scrollMessage(hwnd, msg, a, b int, bar scrollbar) int {
    switch msg {
        case sbmSetScrollbar: // SBM_SETSCROLLBAR
            bar.first, bar.last = int(int16(b)), int(int16(b >> wordBits))
            requested := int(int16(a))
            bar.position = max(bar.first, min(bar.last, requested))

            //only notify once if a guest keeps requesting an invalid position
            key := pair{hwnd, scrollCorrection}

            if bar.position != requested && hwnd == m.children[pair{m.frameHWND, fidVertScroll}] {
                if m.values[key] == 0 {
                    correction := scrollPosition << wordBits | bar.position & wordMask

                    m.post(event{m.clientHWND, wmVScroll, fidVertScroll, correction})

                    m.values[key] = 1
                }
            } else {
                delete(m.values, key)
            }

        case sbmSetPos: // SBM_SETPOS
            bar.position = int(int16(a))

        case sbmQueryPos: // SBM_QUERYPOS
            return bar.position & wordMask

        case sbmQueryRange: // SBM_QUERYRANGE
            return bar.first & wordMask | (bar.last & wordMask) << wordBits

        case sbmSetThumbSize: // SBM_SETTHUMBSIZE
            bar.visible, bar.total = a & wordMask, (a >> wordBits) & wordMask

        default:
            return 0
    }

    if m.scrollbars[hwnd] != bar {
        m.scrollbars[hwnd] = bar

        m.paintSerial++
    }

    return 1
}

// verticalBar describes the visible frame control in top-left logical
// pixels. The track excludes the arrow buttons and the inset border.
type verticalBar struct {
    scrollbar

    left, width, height int
    arrow, track        int
    top, length         int // Zero length indicates an inactive scrollbar.
    pressed             int // Scroll command to draw recessed, or zero.
    delay               int // Milliseconds to the next repeat, or zero.
}

// scrollDrag retains the pressed part, the pointer and the original grab
// point until button release. A held arrow or shaft uses two repeat rates.
type scrollDrag struct {
    code     int
    x, y     int
    offset   int  // Vertical distance from the thumb's leading edge.
    repeated bool // The initial delay has elapsed.
}

// verticalControl returns the standard frame control, excluding scrollbars
// owned and positioned by a custom frame or a guest dialog.
func (p *Presentation) verticalControl() int {
    if p.frameFlags & fcfVertScroll == 0 || p.manualFrame || p.FixedDialog() {
        return 0
    }

    h := p.children[pair{p.frameHWND, fidVertScroll}]

    if h == 0 || p.destroying[h] {
        return 0
    }

    return h
}

// frameBar calculates the same slider geometry for drawing and hit testing.
func (p *Presentation) frameBar() verticalBar {
    h := p.verticalControl()

    if h == 0 {
        return verticalBar{}
    }

    extent := p.sizes[h]
    bar := verticalBar{
        scrollbar: p.scrollbars[h],
        left:      p.origins[h][0],
        width:     extent[0],
        height:    extent[1],
        arrow:     min(systemValue(svCyVScrollArrow), max(0, (extent[1] - 2) / 2)),
    }
    bar.track = bar.height - 2 * (bar.arrow + 1)

    if bar.track <= 1 || bar.last <= bar.first || p.Disabled[h] ||
        bar.total > 0 && bar.visible >= bar.total {
        return bar
    }

    length := bar.arrow

    if bar.total > 0 {
        length = bar.track * bar.visible / bar.total
    }

    bar.length = min(bar.track - 1, max(bar.width, length))
    travel := bar.track - bar.length
    distance := bar.last - bar.first
    offset := min(distance, max(0, bar.position - bar.first))
    bar.top = bar.arrow + 1 + (travel * offset + distance / 2) / distance

    if p.thumbDrag != nil {
        bar.trackPress(p.thumbDrag)
    }

    return bar
}

// contains checks the full vertical strip, including a disabled scrollbar.
func (bar verticalBar) contains(x, y int) bool {
    return x >= bar.left && x < bar.left + bar.width && y >= 0 && y < bar.height
}

// part returns the scroll command for a pointer inside the bar. Disabled
// arrows and the inactive shaft consume input without moving the client.
func (bar verticalBar) part(x, y int) int {
    if !bar.contains(x, y) || bar.length == 0 {
        return 0
    }

    switch {
        case y <= bar.arrow && bar.position > bar.first:
            return scrollLineUp

        case y >= bar.height - 1 - bar.arrow && bar.position < bar.last:
            return scrollLineDown

        case y > bar.arrow && y < bar.top:
            return scrollPageUp

        case y >= bar.top + bar.length && y < bar.height - 1 - bar.arrow:
            return scrollPageDown

        case y >= bar.top && y < bar.top + bar.length:
            return scrollTrack
    }

    return 0
}

// trackPress keeps the thumb engaged outside the bar. Arrows and page
// repeats pause when the pointer leaves or the slider reaches it.
func (bar *verticalBar) trackPress(drag *scrollDrag) {
    const (
        initialDelay = 380 // Milliseconds before the first repeated command.
        repeatDelay  = 70  // Milliseconds between subsequent commands.
    )

    if drag.code == scrollTrack {
        bar.pressed = scrollTrack

        return
    }

    if bar.part(drag.x, drag.y) != drag.code {
        return
    }

    bar.pressed = drag.code
    bar.delay = initialDelay

    if drag.repeated {
        bar.delay = repeatDelay
    }
}

// pressScroll handles a direct click or starts a captured press. An arrow
// or page command takes effect immediately, before the first repeat.
func (m *Machine) pressScroll(x, y int, capture bool) (bool, error) {
    bar := m.frameBar()

    if !bar.contains(x, y) {
        return false, nil
    }

    code := bar.part(x, y)

    if code == 0 {
        return true, nil
    }

    if capture {
        m.thumbDrag = &scrollDrag{
            code:   code,
            x:      x,
            y:      y,
            offset: y - bar.top,
        }

        m.paintSerial++
    }

    if code == scrollTrack {
        return true, nil
    }

    return true, m.notifyScroll(code, 0)
}

// RepeatScroll repeats the captured arrow or page command after the host
// timer fires. It ignores stale ticks and returns any guest dispatch error.
func (m *Machine) RepeatScroll() error {
    bar := m.frameBar()

    if bar.delay == 0 {
        return nil
    }

    m.thumbDrag.repeated = true

    return m.notifyScroll(bar.pressed, 0)
}

// dragScroll tracks a held button or maps the thumb to signed guest units.
// Clamping outside the window still allows either endpoint to be selected.
func (m *Machine) dragScroll(x, y int, finish bool) error {
    bar := m.frameBar()
    drag := m.thumbDrag

    if bar.length == 0 {
        m.thumbDrag = nil

        return nil
    }

    drag.x, drag.y = x, y

    if finish {
        m.thumbDrag = nil

        m.paintSerial++
    }

    if drag.code != scrollTrack {
        if finish {
            return m.notifyScroll(scrollEnd, 0)
        }

        if bar.pressed != m.frameBar().pressed {
            m.paintSerial++
        }

        return nil
    }

    travel := bar.track - bar.length
    offset := min(travel, max(0, y - drag.offset - bar.arrow - 1))
    position := bar.position
    code := scrollTrack

    //many guest positions can map to the same pixel on a long document
    if bar.arrow + 1 + offset != bar.top {
        position = bar.first + (offset * (bar.last - bar.first) + travel / 2) / travel
    }

    if finish {
        code = scrollPosition
    }

    return m.notifyScroll(code, position)
}

// notifyScroll delivers WM_VSCROLL and lets the original window procedure
// update its display and position. Only a completed gesture sends SB_ENDSCROLL.
func (m *Machine) notifyScroll(code, position int) error {
    m.post(event{m.clientHWND, wmVScroll, fidVertScroll, code << wordBits | position & wordMask})

    if m.thumbDrag == nil && code != scrollEnd {
        m.post(event{m.clientHWND, wmVScroll, fidVertScroll, scrollEnd << wordBits})
    }

    return m.Run()
}

// scrollHighlight and scrollShadow reproduce the two edges of PM controls.
// The active shaft uses a different shade from the disabled button face.
const (
    scrollHighlight = 0xffffff
    scrollShadow    = 0x808080
    scrollShaft     = 0xc0c0c0
)

// drawFrameBar paints the recessed shaft, beveled arrows and proportional
// thumb outside the client. No guest drawing is scaled to make room.
func (v *ClientView) drawFrameBar(bar verticalBar, face int) {
    const (
        minWidth       = 8  // Six-pixel arrow plus the shaft edges.
        minHeight      = 12 // Two beveled buttons and the outer border.
        minArrowButton = 7  // Three rows of ink plus two bevels.
        gripHalfWidth  = 2  // Four logical pixels centered on the slider.
        bevel          = 2  // Keep the grip within the flat face of the thumb.
    )

    x, width, height := bar.left, bar.width, bar.height

    v.fillControl(x, 0, width, height, face)

    if width < minWidth || height < minHeight {
        return
    }

    v.controlEdge(x, 0, width, height, scrollShadow, scrollHighlight)
    v.fillControl(x, 0, width, 1, scrollShadow)
    v.fillControl(x, height - 1, 1, 1, scrollShadow)

    if bar.length > 0 {
        v.fillControl(x + 1, bar.arrow + 1, width - 2, bar.track, scrollShaft)
    }

    v.fillControl(x + 1, bar.arrow + 1, 1, bar.track, scrollShadow)
    v.fillControl(x + 1, bar.arrow + 1, width - 2, 1, scrollShadow)

    up := bar.pressed == scrollLineUp
    down := bar.pressed == scrollLineDown

    v.scrollButton(x + 1, 1, width - 2, bar.arrow, face, up)
    v.scrollButton(x + 1, height - 1 - bar.arrow, width - 2, bar.arrow, face, down)

    if bar.arrow >= minArrowButton {
        upDisabled := bar.position <= bar.first || bar.length == 0
        downDisabled := bar.position >= bar.last || bar.length == 0

        v.scrollArrow(x + width / 2, 1 + bar.arrow / 2, false, upDisabled, up)
        v.scrollArrow(x + width / 2, height - 2 - bar.arrow / 2, true, downDisabled, down)
    }

    if bar.length == 0 {
        return
    }

    switch bar.pressed {
        case scrollPageUp:
            v.fillControl(x + 2, bar.arrow + 2, width - 3, bar.top - bar.arrow - 2, scrollShadow)

        case scrollPageDown:
            start := bar.top + bar.length

            v.fillControl(x + 2, start, width - 3, height - 1 - bar.arrow - start, scrollShadow)
    }

    v.scrollButton(x + 1, bar.top, width - 2, bar.length, face, bar.pressed == scrollTrack)

    if bar.top + bar.length < height - bar.arrow - 1 {
        v.fillControl(x + 1, bar.top + bar.length, width - 2, 1, scrollShadow)
    }

    if bar.length > 2 * bevel {
        center := x + width / 2

        v.grip = image.Rect(
            center - gripHalfWidth,
            bar.top + bevel,
            center + gripHalfWidth,
            bar.top + bar.length - bevel,
        )
    }
}

// scrollGrip returns the slider ridges in physical pixels for a display DPI.
// Align the pattern to a fixed device grid so that an overlapping row keeps
// its color during motion. Only the grip is snapped, never the thumb itself.
func (v *ClientView) scrollGrip(dpi int) []Mark {
    const (
        logicalDPI = 96 // PM coordinates at normal size.
        maxBands   = 6  // Number of dark and light pairs on a full-size grip.
    )

    if v.grip.Empty() {
        return nil
    }

    dpi = min(4 * logicalDPI, max(logicalDPI, dpi))
    px := func(n int) int {
        return (n * dpi + logicalDPI / 2) / logicalDPI
    }

    //reserve one pitch for rounding the start to the closest full band
    pitch := px(2)
    bands := min(maxBands, v.grip.Dy() * dpi / (logicalDPI * pitch) - 1)

    if bands <= 0 {
        return nil
    }

    left := px(v.grip.Min.X)
    width := px(v.grip.Max.X) - left
    start := px(v.grip.Min.Y)
    end := px(v.grip.Max.Y)
    top := (start + end - bands * pitch + pitch) / (2 * pitch) * pitch
    dark := pitch / 2
    marks := make([]Mark, 0, 2 * bands)

    for i := range bands {
        y := top + i * pitch

        marks = append(marks, Mark{
            X: left,
            Y: y,
            W: width,
            H: dark,
        }, Mark{
            X:   left,
            Y:   y + dark,
            W:   width,
            H:   pitch - dark,
            RGB: scrollHighlight,
        })
    }

    return marks
}

// scrollButton draws the two-pixel PM bevel shared by the arrows and thumb.
func (v *ClientView) scrollButton(x, y, width, height, face int, pressed bool) {
    light, dark := scrollHighlight, scrollShadow

    if pressed {
        light, dark = dark, light
    }

    v.fillControl(x, y, width, height, face)

    for i := range 2 {
        v.fillControl(x + i, y + i, width - 2 * i, 1, light)
        v.fillControl(x + i, y + i, 1, height - 2 * i, light)
        v.fillControl(x + width - i - 1, y + i + 1, 1, height - 2 * i - 1, dark)
        v.fillControl(x + i + 1, y + height - i - 1, width - 2 * i - 1, 1, dark)
    }
}

// scrollArrow uses a vector triangle for both directions. The disabled
// state keeps the same outline in the PM shadow color. A pressed arrow
// shifts one logical pixel into the recessed button.
func (v *ClientView) scrollArrow(center, y int, down, disabled, pressed bool) {
    const (
        halfWidth  = 3 // Six logical pixels across the base.
        halfHeight = 2 // Four logical pixels from the base to the tip.
    )

    if pressed {
        center++
        y++
    }

    tip, base := y - halfHeight, y + halfHeight
    ink := 0

    if down {
        tip, base = base, tip
    }

    if disabled {
        ink = scrollShadow
    }

    v.polygon(
        ink,
        image.Pt(center - halfWidth, base),
        image.Pt(center, tip),
        image.Pt(center + halfWidth, base),
    )
}
