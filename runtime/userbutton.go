package pm

import (
    "image"
    "image/color"
    "image/draw"
    "slices"

    "pmanywhere/internal/chrome"
)

// maxToolbarDepth bounds walks of the guest's parent hierarchy, including
// malformed trees with a cycle between nested toolbar containers.
const maxToolbarDepth = 32

// toolbarLimit caps the minimum in logical pels to keep oversized toolbars resizable.
const toolbarLimit = 900

// ToolbarMinimumWidth returns the minimum width including the two PM frame edges.
func (p *Presentation) ToolbarMinimumWidth() int {
    width := p.ToolbarContentMinimumWidth()

    if width <= 0 {
        return 0
    }

    return min(width + 2 * chrome.FrameInset, toolbarLimit)
}

// ToolbarContentMinimumWidth measures the visible buttons in logical PM
// pels. A divider can push buttons against the strip's clip edge. Limit
// the margin to the actual strip before accounting for any frame edges.
func (p *Presentation) ToolbarContentMinimumWidth() int {
    const trailingMargin = 6 // Seamless clearance after the last button.

    strip := p.sizes[p.toolbarHandle()]

    if strip[1] <= 0 {
        return 0
    }

    extent := 0

    for _, button := range p.Buttons {
        if !button.covered() {
            extent = max(extent, button.X + button.visibleFace().Max.X)
        }
    }

    if extent <= 0 {
        return 0
    }

    return min(extent + trailingMargin, toolbarLimit, strip[0])
}

// toolbarPosition maps a visible control into the upper frame strip. A
// control outside the strip or below a detached group has no host surface.
func (p *Presentation) toolbarPosition(handle int) (pair, int) {
    var pos pair

    for range maxToolbarDepth {
        parent := p.parents[handle]

        if parent == nullHandle || parent == p.clientHWND || p.destroying[handle] || p.hiddenWindow(handle) {
            break
        }

        if parent == p.frameHWND {
            if handle == p.toolbarHandle() {
                return pos, handle
            }

            break
        }

        origin := p.origins[handle]
        pos[0] += origin[0]
        pos[1] += origin[1]
        handle = parent
    }

    return pair{}, nullHandle
}

// positionToolbarGroup refreshes the whole strip after a change to its
// stacking order or geometry. A moved child may uncover unrelated siblings.
func (p *Presentation) positionToolbarGroup(h int) {
    if h == nullHandle || !p.formatted || h == p.frameHWND {
        return
    }

    if h == p.clientHWND || p.parents[h] == p.frameHWND ||
        !p.isDescendant(h, p.clientHWND) && p.isDescendant(h, p.toolbarHandle()) {
        p.layoutToolbar()
    }
}

// ToolbarMarks returns the background and container edges of the complete
// strip, including strips containing only stock controls or text.
func (m *Machine) ToolbarMarks() []Mark {
    if strip := m.ToolbarContent(); strip != nil {
        return strip.Marks
    }

    return nil
}

// layoutToolbar follows the guest's WM_FORMATFRAME result. Registered
// controls include nested strips and those parked outside the frame during
// creation. A later WM_SIZE can reposition individual buttons again.
func (p *Presentation) layoutToolbar() {
    if !p.formatted {
        return
    }

    strip := p.toolbarHandle()
    height := p.sizes[strip][1]
    items := p.stripItems(strip)

    var visible [][]image.Rectangle

    if len(items) != 0 {
        visible, _ = p.controlRegions(height, items, p.stripPanes(strip))
    }

    var buttons []Button

    for i, item := range items {
        button, ok := p.projectToolbarButton(item, visible[i], height)

        if ok {
            check(len(buttons) < maxFrameButtons, "toolbar limit")

            buttons = append(buttons, button)
        }
    }

    //post BN_PAINT requests in creation order even when the same ID is reused
    slices.SortFunc(buttons, func(a, b Button) int { return a.Handle - b.Handle })

    for i := range buttons {
        previous, _ := p.toolbarControl(buttons[i].Handle)

        p.refreshToolbarButton(&buttons[i], previous)
    }

    _, hot := p.toolbarControl(p.hotWindow)
    _, held := p.toolbarControl(p.buttonOrigin)
    p.Buttons = buttons

    if _, live := p.toolbarControl(p.hotWindow); hot && !live {
        p.hotWindow = nullHandle
        p.pointerShape = nullHandle
    }

    if _, live := p.toolbarControl(p.buttonOrigin); held && !live {
        p.clearPress()
    }
}

// bnPaint identifies BN_PAINT in the high word of WM_CONTROL. The high byte
// of USERBUTTON.fsState holds BDS_* flags and the low byte holds check state.
const (
    bnPaint            = 3
    bdsHilited         = 0x0100
    bdsDisabled        = 0x0200
    bdsDefault         = 0x0400
    userButtonBytes    = 4 * dwordBytes // HWND, HPS, fsState and fsStateOld.
    sysClrButtonMiddle = -40            // SYSCLR_BUTTONMIDDLE is the initial face color.
)

// userButton identifies a WC_BUTTON with BS_USERBUTTON after subclassing.
func (p *Presentation) userButton(handle int) bool {
    return p.systemClasses[handle] == wcButton &&
        p.values[pair{handle, qwlStyle}] & buttonKindMask == bsUserButton
}

// buttonPaint retains the drawing order of GPI strokes and bitmap copies
// during a synchronous BN_PAINT callback. Each repaint owns a new surface.
type buttonPaint struct {
    handle   int
    face     *image.RGBA
    consumed int          // Number of marks already rasterized before the next blit.
    copies   []buttonCopy // Bitmap destinations in GPI drawing order.
}

// paintUserButton asks the control owner to paint a USERBUTTON structure.
// The last 24 bytes of each callback's SWP slot are free for this record.
// A toolbar keeps scalable GPI marks and runs. A dialog or palette retains
// the completed raster in the same layer as its other child windows.
func (m *Machine) paintUserButton(handle int) int {
    if m.buttonPaint != nil && m.buttonPaint.handle == handle {
        return unhandledMessage
    }

    dimensions := m.sizes[handle]
    id := m.windowID(handle)

    owner := m.controlOwner(handle)

    if owner == nullHandle || dimensions[0] <= 0 || dimensions[0] > maxButtonWidth ||
        dimensions[1] <= 0 || dimensions[1] > maxButtonHeight {
        return unhandledMessage
    }

    state := m.buttonState(handle)
    key := pair{handle, buttonDrawState}
    old, painted := m.values[key]

    if !painted {
        old = state
    }

    m.values[key] = state

    ptr := frameSWP + frameScratchSize + notificationStride * (m.depth + 1) - userButtonBytes
    target := &buttonPaint{
        handle: handle,
        face:   image.NewRGBA(image.Rect(0, 0, dimensions[0], dimensions[1])),
    }
    previous := m.buttonPaint
    m.buttonPaint = target

    m.clearText(handle)
    target.fill(target.face.Bounds(), pmColor(sysClrButtonMiddle))
    m.words(ptr, handle, handle, state, old)

    result := m.send(owner, wmControl, id | bnPaint << wordBits, ptr)
    m.buttonPaint = previous

    target.flush(m.marks[handle])

    for i := range m.Buttons {
        button := &m.Buttons[i]

        if button.Handle == handle {
            m.captureToolbarPaint(button, target)

            return result
        }
    }

    if !m.destroying[handle] {
        m.retainButtonFace(handle, target.face)
    }

    return result
}

// retainButtonFace preserves both GPI fills and bitmap copies after BN_PAINT.
// If a dense image exceeds the mark budget, keep the owner's original fills.
func (p *Presentation) retainButtonFace(h int, face *image.RGBA) {
    view := ClientView{Width: face.Bounds().Dx(), Height: face.Bounds().Dy()}
    item := dialogItem{W: view.Width, H: view.Height, icon: face}

    view.drawStaticIcon(item, 0, 0)

    total := p.markCount - len(p.marks[h]) + len(view.Marks)

    if len(view.Marks) <= maxWindowMarks && total <= maxSessionMarks {
        p.marks[h] = view.Marks
        p.markCount = total
    }
}

// redrawButton reports a change of pressed state to a BS_USERBUTTON owner.
// Its paint callback may run guest code, so propagate any execution error.
func (m *Machine) redrawButton(previous int) error {
    if previous == m.pressed {
        return nil
    }

    handle := m.pressed

    if handle == nullHandle {
        handle = previous
    }

    if !m.userButton(handle) || m.destroying[handle] {
        return nil
    }

    m.post(event{handle, paint})

    return m.Run()
}

// fill draws an opaque RGB rectangle in top-down host coordinates.
func (target *buttonPaint) fill(rect image.Rectangle, rgb int) {
    ink := color.RGBA{byte(rgb >> 16), byte(rgb >> 8), byte(rgb), 255}

    draw.Draw(target.face, rect, image.NewUniform(ink), image.Point{}, draw.Src)
}

// flush draws any pending solid rectangles before the next raster operation.
func (target *buttonPaint) flush(marks []Mark) {
    for _, mark := range marks[min(target.consumed, len(marks)):] {
        area := image.Rect(mark.X, mark.Y, mark.X + mark.W, mark.Y + mark.H)

        if mark.pixels != nil {
            draw.Draw(target.face, area, mark.pixels, mark.pixels.Bounds().Min, draw.Src)
        } else {
            target.fill(area, mark.RGB)
        }
    }

    target.consumed = len(marks)
}
