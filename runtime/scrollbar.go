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

// noScrollCommand indicates that the pointer is outside an active bar part.
const noScrollCommand = 0

// unusedScrollPosition clears the low word for line, page and end messages.
const unusedScrollPosition = 0

// scrollInitialDelay and scrollRepeatDelay are the SV_FIRSTSCROLLRATE
// and SV_SCROLLRATE defaults for arrow and page presses, in milliseconds.
const (
    scrollInitialDelay = 380
    scrollRepeatDelay  = 70
    noScrollRepeat     = 0 // No repeat timer is needed.
)

// shaftInset is the recessed border between each arrow and the track, in pels.
const shaftInset = 1

// sbsVert selects SBS_VERT on a WC_SCROLLBAR. SBS_HORZ is the default.
const sbsVert = 1

// scrollbar stores the signed range and the application's visible and
// total units. Without a size request the slider uses a fixed extent.
type scrollbar struct {
    position, first, last int
    visible, total        int
    configured            bool // SBM_SETSCROLLBAR supplied the standard control's range.
}

// scrollMessage handles the WC_SCROLLBAR state messages for a frame or
// child control. It returns a packed query result or success for a setter.
func (m *Machine) scrollMessage(hwnd, msg, a, b int, bar scrollbar) int {
    switch msg {
        case sbmSetScrollbar: // SBM_SETSCROLLBAR
            bar.configured = true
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

            if bar.configured {
                bar.position = max(bar.first, min(bar.last, bar.position))
            }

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
    handle   int // A replacement child must not inherit a previous press.
    code     int
    x, y     int
    offset   int  // Vertical distance from the thumb's leading edge.
    repeated bool // The initial delay has elapsed.
}

// frameScrollControl finds an automatically positioned frame scrollbar.
// Custom frames and dialogs keep their own controls and message routing.
func (p *Presentation) frameScrollControl(flag, id int) int {
    if p.frameFlags & flag == 0 || p.manualFrame || p.FixedDialog() {
        return nullHandle
    }

    h := p.children[pair{p.frameHWND, id}]

    if p.destroying[h] {
        return nullHandle
    }

    return h
}

// verticalControl returns the live FID_VERTSCROLL of the standard frame.
func (p *Presentation) verticalControl() int {
    return p.frameScrollControl(fcfVertScroll, fidVertScroll)
}

// horizontalControl returns the live FID_HORZSCROLL of the standard frame.
func (p *Presentation) horizontalControl() int {
    return p.frameScrollControl(fcfHorzScroll, fidHorzScroll)
}

// horizontalBar locates the frame's lower strip but sends WM_HSCROLL to
// the client, as the standard frame procedure does for both axes.
func (p *Presentation) horizontalBar() scrollTarget {
    if p.horizontalControl() == nullHandle {
        return scrollTarget{}
    }

    target := p.childBar(p.frameHWND, fidHorzScroll, wmHScroll, 0, 0)
    target.owner = p.clientHWND

    return target
}

// frameBar calculates the same slider geometry for drawing and hit testing.
func (p *Presentation) frameBar() verticalBar {
    h := p.verticalControl()

    if h == 0 {
        return verticalBar{}
    }

    extent := p.sizes[h]

    return p.layoutBar(h, p.origins[h][0], extent[0], extent[1], svCyVScrollArrow)
}

// layoutBar lays out a scrollbar along its local vertical axis. A horizontal
// child exchanges its axes at the input and output boundaries.
func (p *Presentation) layoutBar(h, left, width, height, arrowMetric int) verticalBar {
    bar := p.scrollbars[h].layout(left, width, height, arrowMetric, p.Disabled[h])

    if bar.length > 0 && p.thumbDrag != nil && p.thumbDrag.handle == h {
        bar.trackPress(p.thumbDrag)
    }

    return bar
}

// layout computes the shaft and proportional thumb for both guest controls
// and the list displayed by a host combo box. All distances are PM pels.
func (s scrollbar) layout(left, width, height, arrowMetric int, disabled bool) verticalBar {
    const (
        ends      = 2 // One arrow at each end of the shaft.
        minTravel = 1 // Leave room for the thumb to travel at least one pel.
    )

    bar := verticalBar{
        scrollbar: s,
        left:      left,
        width:     width,
        height:    height,
        arrow:     min(systemValue(arrowMetric), max(0, height / ends - shaftInset)),
    }
    bar.track = bar.height - ends * (bar.arrow + shaftInset)

    if bar.track <= minTravel || bar.last <= bar.first || disabled ||
        bar.total > 0 && bar.visible >= bar.total {
        return bar
    }

    length := bar.arrow

    if bar.total > 0 {
        length = bar.track * bar.visible / bar.total
    }

    bar.length = min(bar.track - minTravel, max(bar.width, length))
    travel := bar.track - bar.length
    distance := bar.last - bar.first
    offset := min(distance, max(0, bar.position - bar.first))
    bar.top = bar.arrow + shaftInset + (travel * offset + distance / 2) / distance

    return bar
}

// scrollTarget connects a live PM control to the owner receiving scroll
// messages. The frame uses client coordinates. Child coordinates start at
// the upper left of the child and may run horizontally.
type scrollTarget struct {
    bar           verticalBar
    handle, owner int
    id, message   int
    bounds        ControlBox
}

// local maps a host point to the vertical coordinate system used by the
// shared arrow, shaft and slider logic, including points outside the thumb.
func (target scrollTarget) local(x, y int) (int, int) {
    x -= target.bounds.X
    y -= target.bounds.Y

    if target.message == wmHScroll {
        return y, x
    }

    return x, y
}

// childBar resolves the live position of a WC_SCROLLBAR inside an owner.
// It draws into its existing rectangle without changing the frame size.
func (p *Presentation) childBar(owner, id, message, left, top int) scrollTarget {
    h := p.children[pair{owner, id}]
    size, pos := p.sizes[h], p.origins[h]

    if _, ok := p.scrollbars[h]; !ok || p.destroying[h] ||
        size[0] <= 0 || size[1] <= 0 || size[0] > maxSurfaceAxis || size[1] > maxSurfaceAxis {
        return scrollTarget{}
    }

    bounds := ControlBox{
        X: left + pos[0],
        Y: top + p.sizes[owner][1] - pos[1] - size[1],
        W: size[0],
        H: size[1],
    }
    width, height, metric := bounds.W, bounds.H, svCyVScrollArrow

    if message == wmHScroll {
        width, height, metric = height, width, svCxHScrollArrow
    }

    const localOrigin = 0 // Child marks and hits share a local origin.

    return scrollTarget{
        bar:     p.layoutBar(h, localOrigin, width, height, metric),
        handle:  h,
        owner:   owner,
        id:      id,
        message: message,
        bounds:  bounds,
    }
}

// childMarks reuses the standard PM scrollbar painter. Map its local
// rectangles and arrow directions to the owner before device scaling.
func (target scrollTarget) childMarks(face int) []Mark {
    if target.handle == nullHandle {
        return nil
    }

    view := ClientView{Width: target.bar.width, Height: target.bar.height}

    view.drawFrameBar(target.bar, face)

    marks := append(view.ControlMarks(), view.scrollGrip(logicalDPI)...)

    for i := range marks {
        mark := &marks[i]

        if target.message == wmHScroll {
            mark.X, mark.Y = mark.Y, mark.X
            mark.W, mark.H = mark.H, mark.W

            switch mark.arrow {
                case arrowUp:
                    mark.arrow = arrowLeft

                case arrowDown:
                    mark.arrow = arrowRight
            }
        }

        mark.X += target.bounds.X
        mark.Y += target.bounds.Y
    }

    return marks
}

// dialogBar resolves a standard child scrollbar, including subclasses that
// use the system range and painting. A custom-painted control keeps its
// own marks and handles its input through the guest procedure.
func (p *Presentation) dialogBar(item dialogItem) scrollTarget {
    const clientOrigin = 0 // The PM dialog already uses client-relative coordinates.

    if item.Class != wcScrollbar || item.Style & wsVisible == 0 ||
        p.parents[item.Handle] != p.clientHWND {
        return scrollTarget{}
    }

    if p.procs[item.Handle] != nullPointer &&
        (!p.scrollbars[item.Handle].configured || len(p.marks[item.Handle]) != 0) {
        return scrollTarget{}
    }

    message := wmHScroll

    if item.Style & sbsVert != 0 {
        message = wmVScroll
    }

    return p.childBar(p.clientHWND, item.ID, message, clientOrigin, clientOrigin)
}

// activeScroll finds the captured child, or the standard frame control.
func (m *Machine) activeScroll() scrollTarget {
    if m.thumbDrag != nil && m.FixedDialog() {
        for _, item := range m.dialogItems {
            if item.Handle == m.thumbDrag.handle {
                return m.dialogBar(item)
            }
        }
    }

    if m.InBrowser() {
        return m.fileBar()
    }

    if m.thumbDrag != nil && m.thumbDrag.handle == m.horizontalControl() {
        return m.horizontalBar()
    }

    return scrollTarget{
        bar:     m.frameBar(),
        handle:  m.verticalControl(),
        owner:   m.clientHWND,
        id:      fidVertScroll,
        message: wmVScroll,
    }
}

// contains checks the full vertical strip, including a disabled scrollbar.
func (bar verticalBar) contains(x, y int) bool {
    return x >= bar.left && x < bar.left + bar.width && y >= 0 && y < bar.height
}

// part returns the scroll command for a pointer inside the bar. Disabled
// arrows and the inactive shaft consume input without moving the client.
func (bar verticalBar) part(x, y int) int {
    if !bar.contains(x, y) || bar.length == 0 {
        return noScrollCommand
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

    return noScrollCommand
}

// trackPress keeps the thumb engaged outside the bar. Arrows and page
// repeats pause when the pointer leaves or the slider reaches it.
func (bar *verticalBar) trackPress(drag *scrollDrag) {
    if drag.code == scrollTrack {
        bar.pressed = scrollTrack

        return
    }

    if bar.part(drag.x, drag.y) != drag.code {
        return
    }

    bar.pressed = drag.code
    bar.delay = scrollInitialDelay

    if drag.repeated {
        bar.delay = scrollRepeatDelay
    }
}

// pressScroll handles a direct click or starts a captured press. An arrow
// or page command takes effect immediately, before the first repeat.
func (m *Machine) pressScroll(x, y int, capture bool) (bool, error) {
    target := m.activeScroll()

    if bottom := m.horizontalBar(); bottom.handle != nullHandle && bottom.bar.contains(bottom.local(x, y)) {
        target = bottom
    }

    if m.FixedDialog() {
        for _, item := range m.dialogItems {
            child := m.dialogBar(item)

            if child.handle != nullHandle && child.bar.contains(child.local(x, y)) {
                target = child

                break
            }
        }
    }

    bar := target.bar
    x, y = target.local(x, y)

    if !bar.contains(x, y) {
        return false, nil
    }

    code := bar.part(x, y)

    if code == 0 {
        return true, nil
    }

    if capture {
        m.thumbDrag = &scrollDrag{
            handle: target.handle,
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

    return true, m.notifyScroll(target, code, unusedScrollPosition)
}

// RepeatScroll repeats the captured arrow or page command after the host
// timer fires. It ignores stale ticks and returns any guest dispatch error.
func (m *Machine) RepeatScroll() error {
    target := m.activeScroll()
    bar := target.bar

    if bar.delay == noScrollRepeat {
        return nil
    }

    m.thumbDrag.repeated = true

    return m.notifyScroll(target, bar.pressed, unusedScrollPosition)
}

// dragScroll tracks a held button or maps the thumb to signed guest units.
// Clamping outside the window still allows either endpoint to be selected.
func (m *Machine) dragScroll(x, y int, finish bool) error {
    target := m.activeScroll()
    bar := target.bar
    drag := m.thumbDrag

    if bar.length == 0 || target.handle != drag.handle {
        m.thumbDrag = nil

        return nil
    }

    drag.x, drag.y = target.local(x, y)

    if finish {
        m.thumbDrag = nil

        m.paintSerial++
    }

    if drag.code != scrollTrack {
        if finish {
            return m.notifyScroll(target, scrollEnd, unusedScrollPosition)
        }

        if bar.pressed != m.activeScroll().bar.pressed {
            m.paintSerial++
        }

        return nil
    }

    position := bar.dragPosition(drag)
    code := scrollTrack

    if finish {
        code = scrollPosition
    }

    return m.notifyScroll(target, code, position)
}

// dragPosition maps a captured thumb to the closest position. Many positions
// can map to the same pixel on a long document, so keep an unmoved thumb stable.
func (bar verticalBar) dragPosition(drag *scrollDrag) int {
    travel := bar.track - bar.length
    offset := min(travel, max(0, drag.y - drag.offset - bar.arrow - shaftInset))

    if travel <= 0 || bar.arrow + shaftInset + offset == bar.top {
        return bar.position
    }

    return bar.first + (offset * (bar.last - bar.first) + travel / 2) / travel
}

// notifyScroll delivers WM_VSCROLL or WM_HSCROLL to the PM owner. Only a
// completed gesture sends SB_ENDSCROLL. The guest updates its own position.
func (m *Machine) notifyScroll(target scrollTarget, code, position int) error {
    m.post(event{target.owner, target.message, target.id, code << wordBits | position & wordMask})

    if m.thumbDrag == nil && code != scrollEnd {
        m.post(event{target.owner, target.message, target.id, scrollEnd << wordBits})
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
    const maxBands = 6 // Number of dark and light pairs on a full-size grip.

    if v.grip.Empty() {
        return nil
    }

    dpi = min(maxControlDPI, max(logicalDPI, dpi))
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

// scrollDirection identifies the tip of an arrow within its logical bounds.
type scrollDirection uint8

// noArrow leaves an ordinary mark unchanged. Other values select the
// direction of the tip before mapping a vertical bar to a horizontal one.
const (
    noArrow scrollDirection = iota
    arrowUp
    arrowDown
    arrowLeft
    arrowRight
)

// Triangle returns the three corners of a scrollbar arrow or nil for another
// primitive. Adapters scale the vertices before rasterization to keep the tip.
func (m Mark) Triangle() []image.Point {
    start := image.Pt(m.X, m.Y)
    end := start.Add(image.Pt(m.W, m.H))
    middle := start.Add(image.Pt(m.W / 2, m.H / 2))

    switch m.arrow {
        case arrowUp:
            return []image.Point{image.Pt(start.X, end.Y), image.Pt(middle.X, start.Y), end}

        case arrowDown:
            return []image.Point{start, image.Pt(middle.X, end.Y), image.Pt(end.X, start.Y)}

        case arrowLeft:
            return []image.Point{image.Pt(end.X, start.Y), image.Pt(start.X, middle.Y), end}

        case arrowRight:
            return []image.Point{start, image.Pt(end.X, middle.Y), image.Pt(start.X, end.Y)}
    }

    return nil
}

// scrollArrow appends the shared system triangle at the given control center.
func (v *ClientView) scrollArrow(center, y int, down, disabled, pressed bool) {
    v.Marks = append(v.Marks, systemArrow(center, y, down, disabled, pressed))
}

// systemArrow uses a vector triangle for both directions. The disabled
// state keeps the same outline in the PM shadow color. A pressed arrow
// shifts one logical pixel into the recessed button.
func systemArrow(center, y int, down, disabled, pressed bool) Mark {
    const (
        halfWidth  = 4        // Eight logical pixels across the base on standard PM bars.
        halfHeight = 3        // Six logical pixels from the base to the tip.
        arrowInk   = 0x000000 // Enabled system arrows use black ink.
    )

    if pressed {
        center++
        y++
    }

    direction, ink := arrowUp, arrowInk

    if down {
        direction = arrowDown
    }

    if disabled {
        ink = scrollShadow
    }

    return Mark{
        X:     center - halfWidth,
        Y:     y - halfHeight,
        W:     2 * halfWidth,
        H:     2 * halfHeight,
        RGB:   ink,
        arrow: direction,
    }
}
