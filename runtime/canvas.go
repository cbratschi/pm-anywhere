package pm

import (
    "image"
    "slices"
    "strings"
)

// ClientView replays the controls and paint operations of a standard PM
// text client or a dialog. All coordinates here use a top-left origin.
type ClientView struct {
    Width, Height      int             // Logical host area including any frame scrollbar.
    ScrollWidth        int             // Width reserved at the right edge for FID_VERTSCROLL.
    ScrollDelay        int             // Milliseconds before repeating an arrow or page, zero when idle.
    scroll             *ClientView     // Frame control drawn separately from the guest's GPI fills.
    grip               image.Rectangle // Logical strip available for the frame slider's ridges.
    Dialog             bool
    Focus              int  // Focused control HWND for keyboard traversal, or zero outside a dialog.
    TextInput          bool // The guest created a caret in this client.
    Marks, StatusMarks []Mark
    Outline            []Mark        // WinTrackRect inverts these strips after the client has painted.
    paths              []controlPath // Vector outlines interleaved with the solid fills.
    Runs, StatusText   []TextRun
    StatusHeight       int
    Picture            *Drawing // Image painted by a child of a program-built dialog.
    CaretStyle         int      // OS/2 CURSOR_* flags, including frame and flash.
    Caret              *Mark
    ScrollControls     []ControlBox // Visible child and lower frame scrollbar hit areas.
    Fields             []FieldView  // Active entry fields and choices on the visible dialog page.
}

// documentPane identifies the registered drawing window inside a manual
// frame's client. The surrounding static owns the recessed pane border.
func (p *Presentation) documentPane() int {
    if !p.manualFrame || p.modal != nil {
        return nullHandle
    }

    child := p.children[pair{p.clientHWND, fidClient}]

    if child == nullHandle || p.parents[child] != p.clientHWND || p.destroying[child] ||
        p.systemClasses[child] != registeredClass || p.procs[child] == nullPointer ||
        p.values[pair{child, qwlStyle}] & wsVisible == 0 {
        return nullHandle
    }

    return child
}

// usesCanvas includes owner-drawn PM clients without a caret or dialog.
// A full-screen image can lose its status bar while its child still handles
// pointer input. Plain bitmap viewers and file managers use separate paths.
func (m *Machine) usesCanvas() bool {
    if m.InBrowser() {
        return false
    }

    if m.hasCaret || len(m.dialogItems) > 0 || m.documentPane() != nullHandle {
        return true
    }

    if m.Drawing != nil {
        return m.manualFrame && (m.statusHandle() != nullHandle ||
            m.bandTarget != nullHandle && m.isDescendant(m.bandTarget, m.clientHWND))
    }

    marks := m.marks[m.clientHWND]

    if len(marks) > 1 || len(marks) == 1 && marks[0].Disk ||
        m.verticalControl() != nullHandle || m.horizontalControl() != nullHandle {
        return true
    }

    for _, label := range m.Labels {
        if label.Window == m.clientHWND {
            return true
        }
    }

    return false
}

// Canvas returns a snapshot of the current drawing for both host adapters.
// The application owns its document buffer, status text and control state.
func (m *Machine) Canvas() *ClientView {
    if !m.usesCanvas() {
        return nil
    }

    size := m.sizes[m.clientHWND]
    v := &ClientView{Width: size[0], Height: size[1], Dialog: m.FixedDialog()}

    if m.viewer != nil {
        v.Picture = m.viewer.picture
    } else if m.modal != nil {
        v.Picture = m.modal.childPicture(size)
    }

    v.TextInput = m.hasCaret
    status := m.statusHandle()
    v.StatusHeight = min(128, max(0, m.sizes[status][1]))
    v.StatusMarks = m.statusMarks(status)

    if v.Dialog {
        if rgb, ok := m.presentationColor(m.clientHWND, ppBackgroundColor, ppBackgroundColorIndex); ok {
            v.fillControl(0, 0, v.Width, v.Height, rgb)
        }
    }

    if m.Drawing == nil {
        v.Marks = append(v.Marks, m.marks[m.clientHWND]...)
    }

    if bar := m.frameBar(); bar.width > 0 {
        v.ScrollWidth = bar.width
        v.ScrollDelay = bar.delay
        v.Width += bar.width
        v.scroll = &ClientView{Width: bar.width, Height: bar.height}

        v.scroll.drawFrameBar(bar, m.controlFace())
    }

    for _, run := range m.Labels {
        switch run.Window {
            case m.clientHWND:
                if v.ScrollWidth > 0 {
                    available := size[0] - run.Left()

                    if available <= 0 {
                        continue
                    }

                    if run.clipWidth == 0 || run.clipWidth > available {
                        run.clipWidth = available
                    }
                }

                run.Y = v.Height - run.Y - run.Font.Metrics().Height()
                v.Runs = append(v.Runs, run)

            case status:
                run.Y = v.StatusHeight - run.Y - run.Font.Metrics().Height()
                v.StatusText = append(v.StatusText, run)
        }
    }

    if c := m.caret; c.hideLevel == visibleLevel &&
        c.window == m.clientHWND &&
        c.width > 0 &&
        c.width <= 256 &&
        c.height > 0 &&
        c.height <= 512 {
        v.CaretStyle = c.style
        v.Caret = &Mark{X: c.x, Y: v.Height - c.y - c.height, W: c.width, H: c.height}
    }

    if pane := m.documentPane(); pane != nullHandle {
        m.drawItem(v, dialogItem{
            Handle: pane,
            X:      m.origins[pane][0],
            Y:      m.origins[pane][1],
            W:      m.sizes[pane][0],
            H:      m.sizes[pane][1],
        })
    }

    for _, item := range m.dialogItems {
        if item.Style & wsVisible != 0 {
            if book := m.books[item.Handle]; book != nil {
                m.drawBook(v, item, book)
            } else {
                m.drawItem(v, item)
                m.addField(v, item)
            }
        }
    }

    if v.Dialog && m.focus != m.clientHWND {
        v.Focus = m.controlTarget(m.focus)

        for _, item := range m.dialogStops() {
            if item.Handle == v.Focus {
                if !isFieldClass(item.Class) && item.Class != wcMLE {
                    v.focusRect(item)
                }

                break
            }
        }
    }

    if track := m.windows.tracking; track != nil {
        parent, child := m.origin(m.clientHWND), m.origin(track.window)
        x := child[0] - parent[0]
        y := v.Height - m.sizes[track.window][1] - child[1] + parent[1]
        v.Outline = offsetMarks(nil, m.dragBorder, x, y)
    }

    //keep the top-left client coordinates fixed when attaching the lower frame strip
    if bottom := m.horizontalBar(); bottom.handle != nullHandle {
        v.ScrollControls = append(v.ScrollControls, bottom.bounds)
        v.ScrollDelay = max(v.ScrollDelay, bottom.bar.delay)
        v.Marks = append(v.Marks, bottom.childMarks(m.controlFace())...)

        v.fillControl(size[0], v.Height, v.ScrollWidth, bottom.bounds.H, m.controlFace())

        v.Height += bottom.bounds.H
    }

    return v
}

// statusMarks composites visible children of a program-built status bar.
// A child may supply its own resize grip or another owner-drawn indicator.
func (p *Presentation) statusMarks(status int) []Mark {
    base := p.marks[status]

    if status == 0 || !p.manualFrame {
        return base
    }

    var children []int

    for h, marks := range p.marks {
        if len(marks) != 0 && p.parents[h] == status && !p.destroying[h] &&
            p.values[pair{h, qwlStyle}] & wsVisible != 0 {
            children = append(children, h)
        }
    }

    if len(children) == 0 {
        return base
    }

    slices.Sort(children)

    out := slices.Clone(base)

    for _, h := range children {
        pos := p.origins[h]
        y := p.sizes[status][1] - pos[1] - p.sizes[h][1]
        out = offsetMarks(out, p.marks[h], pos[0], y)
    }

    return out
}

// controlTextColor preserves a guest's explicit RGB or indexed label color.
// Modeless palettes use blue annotations and black editable values. Ordinary
// dialog labels retain their system text color.
func (p *Presentation) controlTextColor(c dialogItem, run *TextRun) {
    const sysclrWindowStaticText = -26 // SYSCLR_WINDOWSTATICTEXT

    run.Color = clrBlack

    if p.Disabled[c.Handle] {
        run.Color = clrDarkGray

        return
    }

    if c.Class != wcStatic || c.Style & staticKindMask != ssText {
        return
    }

    if rgb, ok := p.presentationColor(c.Handle, ppForegroundColor, ppForegroundColorIndex); ok {
        run.resolved = rgb + 1
    } else if rgb, ok := p.windows.colors[sysclrWindowStaticText]; ok {
        run.resolved = rgb + 1
    } else if p.floating != nullHandle && p.isDescendant(c.Handle, p.floating) {
        run.Color = clrDarkBlue
    }
}

// drawItem paints PM standard control classes. Subclassed controls keep
// their own GPI surfaces, including fills made outside WM_PAINT.
func (p *Presentation) drawItem(v *ClientView, c dialogItem) {
    x, y, w, h := c.X, v.Height - c.Y - c.H, c.W, c.H

    if w <= 0 || h <= 0 || x >= v.Width || x + w <= 0 || y >= v.Height || y + h <= 0 {
        return
    }

    if p.paintsSurface(c) {
        v.Marks = offsetMarks(v.Marks, p.marks[c.Handle], x, y)

        for _, run := range p.Labels {
            if run.Window != c.Handle {
                continue
            }

            run.X += x
            run.Y = y + h - run.Y - run.Font.Metrics().Height()
            v.Runs = append(v.Runs, run)
        }

        return
    }

    const (
        dark  = 0x555555
        light = 0xffffff
    )

    face := p.controlFace()
    fill, edge := v.fillControl, v.controlEdge

    raw := p.titles[c.Handle]

    if c.Class == wcSpinButton && raw == "" {
        raw = p.titles[p.children[pair{c.Handle, spinEntryID}]]
    }

    caption := strings.ReplaceAll(raw, "~", "")

    if c.Class == wcButton {
        //PC text mode encodes the horizontal double arrow at the group separator
        caption = strings.ReplaceAll(caption, "\x1d", "↔")
    }

    if c.Class == wcEntryField || c.Class == wcComboBox {
        caption = raw
    }

    font := p.face(c.Handle)
    metrics := font.Metrics()
    tw, th := metrics.Width(caption), metrics.Height()
    left, top := x, y + (h - th) / 2

    switch c.Class {
        case wcMLE: // WC_MLE
            v.drawEntry(p.entries[c.Handle], c, font, x, y)

            return

        case wcListBox: // WC_LISTBOX
            fill(x, y, w, h, light)
            edge(x, y, w, h, dark, light)

            return

        case wcValueSet: // WC_VALUESET
            control := p.controls[c.Handle]

            if control == nil {
                return
            }

            for i, color := range control.cells {
                row, col := i / control.columns, i % control.columns
                l, r := x + col * w / control.columns, x + (col + 1) * w / control.columns
                t, b := y + row * h / control.rows, y + (row + 1) * h / control.rows

                if r - l < 5 || b - t < 5 {
                    continue
                }

                fill(l + 2, t + 2, r - l - 4, b - t - 4, pmColor(color))
                edge(l + 1, t + 1, r - l - 2, b - t - 2, dark, light)

                if control.selection == (row + 1) | (col + 1) << 16 {
                    edge(l, t, r - l, b - t, 0, 0)
                    edge(l + 2, t + 2, r - l - 4, b - t - 4, light, light)
                }
            }

            return

        case wcScrollbar:
            if child := p.dialogBar(c); child.handle != nullHandle {
                v.ScrollControls = append(v.ScrollControls, child.bounds)
                v.ScrollDelay = max(v.ScrollDelay, child.bar.delay)
                v.Marks = append(v.Marks, child.childMarks(face)...)
            } else {
                v.Marks = offsetMarks(v.Marks, p.marks[c.Handle], x, y)
            }

            return

        case wcContainer: // WC_CONTAINER
            p.drawContainer(v, c, x, y)

            return

        case wcSlider: // WC_SLIDER
            p.drawSlider(v, c, x, y)

            return

        case wcStatic: // WC_STATIC
            kind := c.Style & staticKindMask

            if kind == ssFgndRect || kind == ssHalftoneRect {
                ink := 0

                if kind == ssHalftoneRect {
                    ink = 0x808080
                }

                fill(x, y, w, h, ink)

                return
            }

            if kind >= ssFgndFrame && kind <= ssBkgndFrame {
                ink := [...]int{pmColor(clrBlack), pmColor(clrDarkGray), face}[kind - ssFgndFrame]

                if kind == ssFgndFrame {
                    if rgb, ok := p.presentationColor(c.Handle, ppForegroundColor, ppForegroundColorIndex); ok {
                        ink = rgb
                    } else if p.floating != nullHandle && p.isDescendant(c.Handle, p.floating) {
                        ink = pmColor(clrDarkGray)
                    }
                }

                edge(x, y, w, h, ink, ink)

                return
            }

            if kind == ssIcon {
                v.drawStaticIcon(c, x, y)

                return
            }

            if kind == ssText {
                //empty static controls can be solid handles on a tracking frame
                if rgb, ok := p.presentationColor(c.Handle, ppBackgroundColor, ppBackgroundColorIndex); ok {
                    fill(x, y, w, h, rgb)
                }

                if p.modal != nil && p.modal.font != nil && c.ID == didSample {
                    p.drawFontSample(v, c, raw, font, x, y)

                    return
                }

                if c.Style & dtWordBreak != 0 {
                    start := len(v.Runs)

                    v.wrapStatic(c, caption, font, x, y)

                    for i := start; i < len(v.Runs); i++ {
                        p.controlTextColor(c, &v.Runs[i])
                    }

                    return
                }

                font = fitStaticFont(font, caption, w, h)
                metrics = font.Metrics()
                tw, th = metrics.Width(caption), metrics.Height()
                top = y

                if c.Style & dtVCenter != 0 {
                    top += (h - th) / 2
                } else if c.Style & dtBottom != 0 {
                    top += h - th
                }

                if c.Style & dtCenter != 0 {
                    left += (w - tw) / 2
                } else if c.Style & dtRight != 0 {
                    left += w - tw
                }
            }

            if kind == ssGroupBox {
                edge(x + 1, y + th / 2 + 1, w - 2, h - th / 2 - 1, light, light)
                edge(x, y + th / 2, w - 2, h - th / 2 - 1, dark, dark)

                top, left = y, x + 10

                if caption != "" {
                    fill(left - 3, y, tw + 6, th, face)
                }
            }

        case wcButton: // WC_BUTTON
            if c.Style & buttonKindMask == bsUserButton && len(p.marks[c.Handle]) != 0 {
                v.Marks = offsetMarks(v.Marks, p.marks[c.Handle], x, y)

                return
            }

            if c.pushButton() {
                pressed := p.pressed == c.Handle && c.Handle != nullHandle
                left = x + (w - tw) / 2

                p.drawPushButton(v, c, y, pressed)

                if pressed {
                    left++
                    top++
                }
            } else {
                kind := c.Style & buttonKindMask
                radio := kind == bsRadioButton || kind == bsAutoRadioButton
                gap := 18

                //a choice button can occupy the caption of a separate SS_GROUPBOX
                background := face

                if rgb, ok := p.presentationColor(c.Handle, ppBackgroundColor, ppBackgroundColorIndex); ok {
                    background = rgb
                }

                fill(x, y, w, h, background)

                //PMApp can size a checkbox to the measured label plus a narrow indicator
                if available := w - tw; available >= 12 && !radio {
                    gap = min(gap, available)
                }

                if tw > w - gap && radio {
                    //keep the guest's row height when the host font has wider advances
                    gap = 14

                    for width := font.Width() - 1; width >= max(6, font.Width() * 3 / 4); width-- {
                        candidate := font
                        candidate.BoxWidth = width
                        fitted := candidate.Metrics()

                        if fitted.Width(caption) <= w - gap {
                            font, metrics = candidate, fitted

                            break
                        }
                    }
                }

                side := min(14, gap - 2)

                if background != face {
                    //the selector keeps its system face inside a colored caption
                    fill(x, y + (h - side) / 2, side, side, face)
                }

                v.choiceButton(
                    x,
                    y + (h - side) / 2,
                    side,
                    kind,
                    p.checks[c.Handle],
                    p.Disabled[c.Handle],
                )

                left += gap
            }

        case wcEntryField: // WC_ENTRYFIELD
            fill(x, y, w, h, light)

            //nested readouts can share the surrounding field's single bevel
            if c.Style & entryMargin != 0 {
                const inset = 1 // Logical pel between the two recessed edges.

                edge(x, y, w, h, p.systemColor(sysClrButtonDark), light)
                edge(x + inset, y + inset, w - 2 * inset, h - 2 * inset, pmColor(clrBlack), face)
            } else if p.systemClasses[p.parents[c.Handle]] != wcEntryField {
                edge(x, y, w, h, dark, light)
            }

            left += 2

        case wcComboBox, wcSpinButton: // WC_COMBOBOX and WC_SPINBUTTON
            if c.Class == wcSpinButton {
                h = p.spinHeight(c)
                y += c.H - h
            } else {
                h = min(h, comboFieldHeight)
            }

            top = y + (h - th) / 2

            fill(x, y, w, h, light)
            edge(x, y, w, h, dark, light)

            arrowX, arrowY := x + w - spinArrowWidth - spinRim, y + spinRim
            arrowHeight := h - 2 * spinRim

            fill(arrowX, arrowY, spinArrowWidth, arrowHeight, face)
            edge(arrowX, arrowY, spinArrowWidth, arrowHeight, light, dark)

            if c.Class == wcSpinButton {
                step := spinIdle

                if p.pressed == c.Handle {
                    step = p.spinStep
                }

                v.spinArrows(arrowX, arrowY, spinArrowWidth, arrowHeight, step)
            } else {
                v.scrollArrow(
                    arrowX + spinArrowWidth / 2,
                    arrowY + arrowHeight / 2,
                    true,
                    p.Disabled[c.Handle],
                    false,
                )
            }

            const inputInset = 4 // Text padding inside the left edge, in PM pels.

            left += inputInset
    }

    if c.Class == wcEntryField || c.Class == wcComboBox || c.Class == wcSpinButton ||
        c.Class == wcButton && !c.pushButton() {
        limit := x + w - left

        switch c.Class {
            case wcComboBox, wcSpinButton:
                limit -= spinArrowWidth + 2 * spinRim

            case wcEntryField:
                limit -= 2
        }

        if metrics.Width(caption) > limit {
            end, width := 0, 0

            for i, r := range caption {
                width += metrics.Width(string(r))

                if width > limit {
                    break
                }

                end = i + len(string(r))
            }

            caption = caption[:end]
        }
    }

    if caption == "" {
        return
    }

    if c.Class == wcEntryField {
        space := w - metrics.Width(caption)

        switch c.Style & entryAlignment {
            case entryCenter:
                left = x + space / 2

            case entryRight:
                left = x + space - (left - x)
        }
    }

    if c.Class == wcSpinButton {
        //align the clipped value within the entry, excluding the arrow button
        space := w - spinArrowWidth - metrics.Width(caption)

        switch c.Style & spinAlignmentMask {
            case spbsJustCenter:
                left = x + space / 2

            case spbsJustRight:
                left = x + space - (left - x)
        }
    }

    run := TextRun{Window: c.Handle, X: left, Y: top, Text: caption, Font: font}

    p.controlTextColor(c, &run)

    v.Runs = append(v.Runs, run)

    if before, after, ok := strings.Cut(raw, "~"); c.Class != wcEntryField &&
        len(caption) > len(before) &&
        c.Class != wcComboBox &&
        ok &&
        after != "" {
        key := string([]rune(after)[0])

        fill(
            left + metrics.Width(before),
            top + th - metrics.Descent + max(1, metrics.Underline() - metrics.UnderlineSize()),
            metrics.Width(key),
            metrics.UnderlineSize(),
            run.RGB(),
        )
    }
}

// Standard PM push-button shades from PMWIN.H, distinct from logical GPI colors.
const (
    sysClrButtonDefault = -38 // SYSCLR_BUTTONDEFAULT
    sysClrButtonDark    = -39 // SYSCLR_BUTTONDARK
    sysClrButtonLight   = -41 // SYSCLR_BUTTONLIGHT
)

// drawPushButton paints the PM rim inside the control's hit rectangle.
// Only BS_DEFAULT occupies the outer pel. A press reverses the inner bevel
// while preserving the assigned face and the default command indicator.
func (p *Presentation) drawPushButton(v *ClientView, c dialogItem, y int, pressed bool) {
    const (
        rim   = 1 // Logical pel reserved for the default indicator.
        bevel = 2 // Highlight and shadow thickness in logical pels.
    )

    x, w, h := c.X, c.W, c.H
    face := p.controlFace()

    if rgb, ok := p.windows.colors[sysClrButtonMiddle]; ok {
        face = rgb
    }

    middle := p.buttonParameterColor(c.Handle, ppButtonBackgroundColor, face)

    if c.Style & bsNoBorder != 0 || min(w, h) <= 2 * rim {
        v.fillControl(x, y, w, h, middle)

        return
    }

    light := p.buttonParameterColor(c.Handle, ppButtonBorderLightColor, p.systemColor(sysClrButtonLight))
    dark := p.buttonParameterColor(c.Handle, ppButtonBorderDarkColor, p.systemColor(sysClrButtonDark))
    outer := dark

    if c.Style & bsDefault != 0 {
        v.controlEdge(x, y, w, h, p.systemColor(sysClrButtonDefault), light)

        outer = middle
    }

    v.fillControl(x + rim, y + rim, w - 2 * rim, h - 2 * rim, middle)
    v.controlEdge(x + rim, y + rim, w - 2 * rim, h - 2 * rim, outer, light)

    if pressed {
        light, dark = dark, light
    }

    for i := rim + 1; i <= rim + bevel && 2 * i < min(w, h); i++ {
        v.controlEdge(x + i, y + i, w - 2 * i, h - 2 * i, light, dark)
    }
}

// drawStaticIcon centers an SS_ICON resource and emits opaque horizontal runs.
// Each control clips to its own rectangle and preserves the background mask.
func (v *ClientView) drawStaticIcon(item dialogItem, x, y int) {
    if item.icon == nil {
        return
    }

    bounds := item.icon.Bounds()
    left := x + (item.W - bounds.Dx()) / 2
    top := y + (item.H - bounds.Dy()) / 2
    clip := image.Rect(x, y, x + item.W, y + item.H).Intersect(image.Rect(0, 0, v.Width, v.Height))
    offset := image.Pt(left, top).Sub(bounds.Min)
    visible := bounds.Intersect(clip.Sub(offset))

    for row := visible.Min.Y; row < visible.Max.Y; row++ {
        for start := visible.Min.X; start < visible.Max.X; {
            pixel := item.icon.RGBAAt(start, row)
            end := start + 1

            for end < visible.Max.X && item.icon.RGBAAt(end, row) == pixel {
                end++
            }

            if pixel.A != 0 {
                rgb := int(pixel.R) << 16 | int(pixel.G) << 8 | int(pixel.B)

                v.fillControl(offset.X + start, offset.Y + row, end - start, 1, rgb)
            }

            start = end
        }
    }
}

// choiceButton draws the sunken PM check or radio indicator independently
// from the guest's label. Three-state buttons can show a mixed value.
func (v *ClientView) choiceButton(x, y, side, kind, state int, disabled bool) {
    ink := 0

    if disabled {
        ink = 0x808080
    }

    if kind == bsRadioButton || kind == bsAutoRadioButton {
        v.radio(x, y, side, ink, state != 0)

        return
    }

    v.controlEdge(x, y, side, side, 0x808080, 0xffffff)
    v.controlEdge(x + 1, y + 1, side - 2, side - 2, 0x555555, 0xffffff)

    switch state {
        case 1:
            l, t, r, b := x + 2, y + 2, x + side - 2, y + side - 2

            v.polygon(
                ink,
                image.Pt(l, t),
                image.Pt(l + 1, t),
                image.Pt(r, b - 1),
                image.Pt(r, b),
                image.Pt(r - 1, b),
                image.Pt(l, t + 1),
            )
            v.polygon(
                ink,
                image.Pt(l, b),
                image.Pt(l, b - 1),
                image.Pt(r - 1, t),
                image.Pt(r, t),
                image.Pt(r, t + 1),
                image.Pt(l + 1, b),
            )

        case 2:
            v.fillControl(x + 3, y + 3, side - 6, side - 6, 0x808080)
    }
}

// spinArrows separates the PM increment and decrement areas diagonally.
func (v *ClientView) spinArrows(x, y, w, h, step int) {
    const (
        minHeight   = 8 // Avoid clipping the two small triangular glyphs.
        arrowBase   = 6 // Distance from the nearest horizontal edge, in pixels.
        arrowTip    = 2
        center      = 5 // Inset from the nearest vertical edge.
        radius      = 3 // Half the width of each triangle.
        ink         = 0x000000
        pressedFace = 0xaaaaaa
    )

    if h < minHeight {
        return
    }

    left, top, right, bottom := x + 1, y + 1, x + w - 2, y + h - 1

    v.polygon(
        0x808080,
        image.Pt(left, bottom),
        image.Pt(right, top),
        image.Pt(right + 1, top),
        image.Pt(left + 1, bottom),
    )
    v.polygon(
        0xffffff,
        image.Pt(left + 1, bottom),
        image.Pt(right + 1, top),
        image.Pt(right + 2, top),
        image.Pt(left + 2, bottom),
    )

    up, down := image.Pt(x + center, y), image.Pt(x + w - center, y + h)

    switch step {
        case spinUp:
            v.polygon(pressedFace, image.Pt(left, top), image.Pt(right, top), image.Pt(left, bottom))
            v.fillControl(x, y, w, spinRim, scrollShadow)
            v.fillControl(x, y, spinRim, h, scrollShadow)

            up = up.Add(image.Pt(spinRim, spinRim))

        case spinDown:
            v.polygon(pressedFace, image.Pt(right, top), image.Pt(right, bottom), image.Pt(left, bottom))
            v.fillControl(x, bottom, w, spinRim, scrollHighlight)
            v.fillControl(x + w - spinRim, y, spinRim, h, scrollHighlight)

            down = down.Add(image.Pt(spinRim, spinRim))
    }

    v.polygon(
        ink,
        image.Pt(up.X - radius, up.Y + arrowBase),
        image.Pt(up.X, up.Y + arrowTip),
        image.Pt(up.X + radius, up.Y + arrowBase),
    )
    v.polygon(
        ink,
        image.Pt(down.X - radius, down.Y - arrowBase),
        image.Pt(down.X, down.Y - arrowTip),
        image.Pt(down.X + radius, down.Y - arrowBase),
    )
}
