package pm

import (
    "cmp"
    "image"
    "slices"
    "strconv"
    "strings"
)

// setCaption decodes the PM bitmap resource syntax. BS_TEXT allows the
// image ID and caption to share a tab-delimited string. Other captions,
// including text that begins with a number sign, are literal.
func (b *Button) setCaption(style int, title string) {
    const decimal = 10 // Resource IDs in PM button text use decimal digits.

    b.Label, b.Resource = title, nullHandle

    if style & bsBitmap == 0 || !strings.HasPrefix(title, "#") {
        return
    }

    number, text, hasText := strings.Cut(title[1:], "\t")
    id, err := strconv.ParseUint(number, decimal, wordBits)

    if err != nil || hasText && style & bsText == 0 {
        return
    }

    b.Label, b.Resource = text, int(id)
}

// toolbarControl looks up an exposed or captured WC_BUTTON by HWND.
// Buttons stay in handle order independently of their PM stack order.
func (p *Presentation) toolbarControl(h int) (Button, bool) {
    i, found := slices.BinarySearchFunc(p.Buttons, h, func(b Button, h int) int {
        return cmp.Compare(b.Handle, h)
    })

    if !found {
        return Button{}, false
    }

    return p.Buttons[i], true
}

// ToolbarButtonImage paints the live stock WC_BUTTON in logical toolbar
// bounds at the requested device density. A stale handle, unsuitable size
// or owner-drawn button returns nil. The owner retains its BN_PAINT surface.
func (m *Machine) ToolbarButtonImage(button Button, dpi int) *image.RGBA {
    if button.OwnerDraw || dpi < logicalDPI || dpi > maxControlDPI {
        return nil
    }

    live, ok := m.toolbarControl(button.Handle)

    if !ok || live.OwnerDraw || live.W != button.W || live.H != button.H {
        return nil
    }

    item := m.controls[button.Handle].dialogItem
    item.X, item.Y, item.W, item.H = 0, 0, live.W, live.H
    view := ClientView{Width: live.W, Height: live.H}

    m.drawItem(&view, item)

    return view.toolbarImage(dpi)
}

// positionToolbarControl updates one button after a caption or state
// change. A style change can also add or remove a push button.
func (p *Presentation) positionToolbarControl(h int) {
    if !p.formatted || p.systemClasses[h] != wcButton {
        return
    }

    if c := p.controls[h]; c != nil && c.pushButton() {
        for i, previous := range p.Buttons {
            if previous.Handle == h {
                p.refreshToolbarButton(&p.Buttons[i], previous)

                return
            }
        }
    }

    p.positionToolbarGroup(h)
}

// refreshToolbarButton reuses the guest's complete immutable art when
// only its origin or clip changes. A new owner state needs a fresh paint.
func (p *Presentation) refreshToolbarButton(button *Button, previous Button) {
    h := button.Handle
    style := p.controls[h].Style
    button.OwnerDraw = p.userButton(h)
    button.Highlighted = p.buttonHighlighted(h)
    button.Default = style & bsDefault != 0
    button.NoPointerFocus = style & bsNoPointerFocus != 0
    button.Disabled = p.windowDisabled(h)
    button.Command = p.windowID(h)

    button.setCaption(style, p.titles[h])

    if button.W == previous.W && button.H == previous.H &&
        button.OwnerDraw == previous.OwnerDraw && button.Resource == previous.Resource &&
        button.Label == previous.Label && button.Command == previous.Command {
        button.Face = previous.Face
        button.surface = previous.surface

        return
    }

    button.Face, button.surface = nil, nil

    if button.OwnerDraw {
        p.post(event{h, paint})
    }
}

// ToolbarButton activates a visible button by HWND after a pointer click.
// A stale or disabled button cannot dispatch another control's command.
func (m *Machine) ToolbarButton(handle int) error {
    return m.activateToolbarButton(handle, true)
}

// ToolbarKey activates the same HWND from the keyboard. PM distinguishes
// the two input sources in the high word of WM_COMMAND's second parameter.
func (m *Machine) ToolbarKey(handle int) error {
    return m.activateToolbarButton(handle, false)
}

// toolbarEnabled checks the control and the ancestors that can suppress
// input to its enclosing frame. The parent walk is bounded for guest cycles.
func (p *Presentation) toolbarEnabled(h int) bool {
    if !p.formatted || p.windows.inputDisabled {
        return false
    }

    for range maxToolbarDepth {
        if h == nullHandle || p.Disabled[h] || p.destroying[h] || p.hiddenWindow(h) {
            return false
        }

        if h == p.frameHWND {
            return true
        }

        h = p.parents[h]
    }

    return false
}

// activateToolbarButton posts the original control ID to its current owner.
// The window procedure can route it to a client, a frame or a menu action.
func (m *Machine) activateToolbarButton(handle int, pointer bool) error {
    if button, ok := m.toolbarControl(handle); !ok || button.covered() || !m.toolbarEnabled(handle) {
        return nil
    }

    item := m.controls[handle].dialogItem

    if !pointer || item.Style & bsNoPointerFocus == 0 {
        m.inputFocus = handle
    }

    m.postControl(m.pushNotification(item, pointer))

    return m.Run()
}

// ToolbarPointer delivers a local pointer transition to the live WC_BUTTON
// subclass. Coordinates are logical pels from the upper left. An owner can
// draw its own hover image or start a timer before delegating to PM.
func (m *Machine) ToolbarPointer(handle int, phase string, x, y int) error {
    if phase == "down" {
        m.clientPress = clientPress{}
    }

    if handle == nullHandle {
        return nil
    }

    if phase == "leave" && m.hotWindow == handle {
        m.hotWindow = nullHandle
        m.pointerShape = nullHandle
    }

    button, ok := m.toolbarControl(handle)

    if !ok || phase != "leave" && (!m.toolbarEnabled(handle) ||
        m.Context != nil || m.popupWindow() != nullHandle) {
        if m.buttonOrigin == handle {
            m.endToolbarPress(button)
        }

        return nil
    }

    point := m.surfacePoint(handle, x, y)
    hit := htNormal

    //a captured motion or release must still reach the original subclass
    if phase == "enter" || phase == "down" || phase == "context" {
        if !button.contains(image.Pt(x, y)) {
            return nil
        }

        //use the same PM hit hierarchy as a client press, including WM_HITTEST
        local := image.Pt(button.X + x, button.Y + button.H - 1 - y)
        target, code, err := m.inputPointer(m.toolbarHandle(), local)

        if err != nil || target != handle {
            return err
        }

        hit = code
    }

    if phase == "enter" || phase == "down" && m.hotWindow != handle {
        //allow the new child to select a pointer without inheriting a previous link or sizing grip
        m.pointerShape = nullHandle
    }

    switch phase {
        case "enter":
            m.hotWindow = handle

            m.post(event{handle, wmMouseEnter, point})
            m.post(event{handle, wmMouseMove, point, hit})

        case "leave":
            m.post(event{handle, wmMouseLeave, point})

        case "down":
            m.hotWindow = handle

            m.post(event{handle, wmButton1Down, point, hit})

        case "move":
            m.post(event{handle, wmMouseMove, point})

        case "up":
            m.post(event{handle, wmButton1Up, point})

        case "context":
            m.post(event{handle, wmContextMenu, point, pmTrue})

        default:
            return nil
    }

    return m.Run()
}

// endToolbarPress retires an occluded capture target after the matching
// release or a cancel, including a popup opened by the original owner.
func (p *Presentation) endToolbarPress(button Button) {
    p.clearPress()

    if button.covered() {
        p.positionToolbarGroup(button.Handle)
    }
}

// trackToolbarButton implements the default WC_BUTTON press, drag and
// release when the guest passes a message through to PM. A subclass can
// cancel its own press by sending a release outside the original rectangle.
func (m *Machine) trackToolbarButton(handle, msg, point int) bool {
    if msg != wmButton1Down && (m.buttonOrigin != handle ||
        msg != wmMouseMove && msg != wmButton1Up) {
        return false
    }

    button, visible := m.toolbarControl(handle)

    if !visible {
        return false
    }

    x, y := int(int16(point)), int(int16(point >> wordBits))
    inside := button.contains(image.Pt(x, button.H - 1 - y)) && m.toolbarEnabled(handle)
    previous := m.pressed
    item := m.controls[handle].dialogItem

    if msg == wmButton1Down {
        if !inside {
            return true
        }

        m.clearPress()

        m.trackingButton = true
        m.buttonOrigin = handle

        if item.Style & bsNoPointerFocus == 0 {
            m.transferFocus(handle, fcDefault)
        }
    }

    if msg == wmButton1Up {
        m.endToolbarPress(button)
    } else if inside {
        m.pressed = handle
    } else {
        m.pressed = nullHandle
    }

    if previous != m.pressed {
        m.positionToolbarControl(handle)

        if button.OwnerDraw {
            m.post(event{handle, paint})
        }
    }

    if msg == wmButton1Up && inside && m.popupWindow() == nullHandle && m.Context == nil {
        m.postControl(m.pushNotification(item, true))
    }

    return true
}
