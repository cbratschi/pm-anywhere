package pm

import (
    "image"
    "image/color"
    "image/draw"
    "slices"
)

// maxToolbarDepth bounds walks of the guest's parent hierarchy, including
// malformed trees with a cycle between nested toolbar containers.
const maxToolbarDepth = 32

// toolbarPosition maps a nested control into a bar above the client.
// Bound the parent walk because the guest supplies the window hierarchy.
func (p *Presentation) toolbarPosition(handle int) (pair, bool) {
    var pos pair

    for range maxToolbarDepth {
        parent := p.parents[handle]

        if parent == 0 || parent == p.clientHWND || p.destroying[handle] {
            break
        }

        origin := p.origins[handle]

        if parent == p.frameHWND {
            top := p.origins[p.clientHWND][1] + p.sizes[p.clientHWND][1]

            return pos, origin[1] >= top && p.sizes[handle][1] > 0
        }

        pos[0] += origin[0]
        pos[1] += origin[1]
        handle = parent
    }

    return pair{}, false
}

// ToolbarMarks returns the background and edges painted by the containers
// around owner-drawn toolbar buttons. The outer strip can span a whole frame
// while an inner bevel ends at the last button. Browser bars already include
// their own address controls and background in BrowserView.ToolMarks.
func (m *Machine) ToolbarMarks() []Mark {
    if len(m.Buttons) == 0 || m.InBrowser() {
        return nil
    }

    var marks []Mark
    var chain []int

    height := m.ToolbarHeight()
    seen := make(map[int]bool)

    for _, button := range m.Buttons {
        if !button.OwnerDraw || button.Face == nil {
            continue
        }

        chain = chain[:0]
        h := m.parents[button.Handle]

        for range maxToolbarDepth {
            if h == nullHandle || h == m.frameHWND || h == m.clientHWND || seen[h] {
                break
            }

            seen[h] = true
            chain = append(chain, h)
            h = m.parents[h]
        }

        for _, parent := range slices.Backward(chain) {
            pos, visible := m.toolbarPosition(parent)

            if visible {
                top := height - pos[1] - m.sizes[parent][1]
                marks = offsetMarks(marks, m.marks[parent], pos[0], top)
            }
        }
    }

    return marks
}

// layoutUserButtons follows the guest's WM_FORMATFRAME result. Keep the
// last painted surfaces while visible and repaint newly exposed controls.
func (m *Machine) layoutUserButtons() {
    old := m.Buttons

    var buttons []Button

    for _, button := range old {
        if !m.userButton(button.Handle) {
            buttons = append(buttons, button)
        }
    }

    for key, handle := range m.children {
        if !m.userButton(handle) {
            continue
        }

        pos, visible := m.toolbarPosition(handle)
        size := m.sizes[handle]

        if !visible || size[0] < 1 || size[1] < 1 ||
            size[0] > 256 || size[1] > 256 || pos[0] < 0 || pos[1] < 0 ||
            pos[0] > maxSurfaceAxis || pos[1] > 256 {
            continue
        }

        check(len(buttons) < 128, "toolbar limit")

        button := Button{
            Handle:    handle,
            OwnerDraw: true,
            Command:   key[1],
            X:         pos[0],
            Y:         pos[1],
            W:         size[0],
            H:         size[1],
        }

        for _, previous := range old {
            if previous.Handle == handle && previous.W == button.W && previous.H == button.H {
                button.Face = previous.Face

                break
            }
        }

        if button.Face == nil {
            m.post(event{handle, paint})
        }

        buttons = append(buttons, button)
    }

    slices.SortFunc(buttons, func(a, b Button) int {
        return a.Handle - b.Handle
    })

    m.Buttons = buttons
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
    consumed int // Number of marks already rasterized before the next blit.
}

// paintUserButton asks the control owner to paint a USERBUTTON structure.
// The last 24 bytes of each callback's SWP slot are free for this record.
// Toolbar faces remain bitmaps. A dialog or palette retains the completed
// raster in the same layer as its other child windows.
func (m *Machine) paintUserButton(handle int) int {
    if m.buttonPaint != nil && m.buttonPaint.handle == handle {
        return unhandledMessage
    }

    dimensions := m.sizes[handle]
    id := m.windowID(handle)

    for _, button := range m.Buttons {
        if button.Handle == handle {
            dimensions = pair{button.W, button.H}
            id = button.Command

            break
        }
    }

    owner := m.owners[handle]

    if owner == nullHandle {
        owner = m.parents[handle]
    }

    if owner == nullHandle || dimensions[0] <= 0 || dimensions[0] > maxButtonWidth ||
        dimensions[1] <= 0 || dimensions[1] > maxButtonHeight {
        return unhandledMessage
    }

    state := m.checks[handle]

    if m.Disabled[handle] {
        state |= bdsDisabled
    }

    if m.pressed == handle {
        state |= bdsHilited
    }

    if m.values[pair{handle, qwlStyle}] & bsDefault != 0 {
        state |= bdsDefault
    }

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
        if m.Buttons[i].Handle == handle {
            m.Buttons[i].Face = target.face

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
        target.fill(image.Rect(mark.X, mark.Y, mark.X + mark.W, mark.Y + mark.H), mark.RGB)
    }

    target.consumed = len(marks)
}

// buttonBitBlt copies a selected memory bitmap into a user button PS.
// Three POINTLs specify an exclusive destination rectangle and a source
// origin. PM uses lower-left coordinates for both. Return GPI_ERROR for
// unsupported operations or presentation spaces.
func (m *Machine) buttonBitBlt(p params) int {
    target := m.buttonPaint
    source := m.bitmaps[m.values[pair{p[1], psBitmap}]]

    if target == nil || target.handle != p[0] || source == nil || p[2] != 3 ||
        (p[4] != 0xcc && p[4] != 0x66 && p[4] != 0x88) {
        return 0
    }

    points := m.read(p[3], 24)

    var xy [6]int

    for i := range xy {
        xy[i] = int(int32(le.Uint32(points[i * 4:])))
    }

    if mono, ok := source.(*image.Paletted); ok && len(mono.Palette) == 2 {
        //expand a monochrome mask using the destination PS without changing the shared bitmap
        mask := *mono
        mask.Palette = color.Palette{
            m.buttonColor(p[0], m.values[pair{p[0], psBackColor}]),
            m.buttonColor(p[0], m.inks[p[0]]),
        }

        source = &mask
    }

    target.flush(m.marks[p[0]])
    target.blit(source, xy, p[4])

    return 1
}

// buttonColor resolves a monochrome blit's foreground or background color.
func (p *Presentation) buttonColor(handle, ink int) color.RGBA {
    if ink < 0 || p.values[pair{handle, psColorFormat}] != 3 {
        ink = pmColor(int(int32(ink)))
    }

    return color.RGBA{byte(ink >> 16), byte(ink >> 8), byte(ink), 255}
}

// blit clips both planes and combines opaque source and destination pixels.
// ROP_SRCINVERT and ROP_SRCAND let the owner composite monochrome masks.
func (target *buttonPaint) blit(source image.Image, xy [6]int, op int) {
    bounds := target.face.Bounds()
    src := source.Bounds()

    for y := max(0, xy[1]); y < min(bounds.Dy(), xy[3]); y++ {
        for x := max(0, xy[0]); x < min(bounds.Dx(), xy[2]); x++ {
            sx, sy := xy[4] + x - xy[0], xy[5] + y - xy[1]

            if sx < 0 || sy < 0 || sx >= src.Dx() || sy >= src.Dy() {
                continue
            }

            r, g, b, _ := source.At(src.Min.X + sx, src.Max.Y - 1 - sy).RGBA()
            ink := color.RGBA{byte(r >> 8), byte(g >> 8), byte(b >> 8), 255}
            row := bounds.Max.Y - 1 - y
            dst := target.face.RGBAAt(x, row)

            switch op {
                case 0x66:
                    ink.R ^= dst.R
                    ink.G ^= dst.G
                    ink.B ^= dst.B

                case 0x88:
                    ink.R &= dst.R
                    ink.G &= dst.G
                    ink.B &= dst.B
            }

            target.face.SetRGBA(x, row, ink)
        }
    }
}
