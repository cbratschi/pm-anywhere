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
    TextInput          bool // The guest created a caret in this client.
    Marks, StatusMarks []Mark
    paths              []controlPath // Vector outlines interleaved with the solid fills.
    Runs, StatusText   []TextRun
    StatusHeight       int
    Picture            *Drawing // Image painted by a child of a program-built dialog.
    CaretStyle         int      // OS/2 CURSOR_* flags, including frame and flash.
    Caret              *Mark
    Fields             []FieldView // Active entry fields and choices on the visible dialog page.
}

// usesCanvas includes owner-drawn PM clients without a caret or dialog.
// A bitmap blit and the file manager have their own rendering paths.
func (m *Machine) usesCanvas() bool {
    if m.InBrowser() {
        return false
    }

    if m.hasCaret || len(m.dialogItems) > 0 {
        return true
    }

    if m.Drawing != nil {
        return m.manualFrame && m.statusHandle() != 0
    }

    if len(m.marks[m.clientHWND]) > 1 || m.verticalControl() != 0 {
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

    if m.modal != nil {
        v.Picture = m.modal.childPicture(size)
    }

    v.TextInput = m.hasCaret
    status := m.statusHandle()
    v.StatusHeight = min(128, max(0, m.sizes[status][1]))
    v.StatusMarks = m.statusMarks(status)

    if m.Drawing == nil {
        v.Marks = append(v.Marks, m.marks[m.clientHWND]...)
    }

    if m.windows.tracking != nil {
        v.Marks = append(v.Marks, m.dragBorder...)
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

    if c := m.caret; c.visible &&
        c.window == m.clientHWND &&
        c.width > 0 &&
        c.width <= 256 &&
        c.height > 0 &&
        c.height <= 512 {
        v.CaretStyle = c.style
        v.Caret = &Mark{X: c.x, Y: v.Height - c.y - c.height, W: c.width, H: c.height}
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

// drawItem paints PM standard control classes. Subclassed controls keep
// their own GPI surfaces, including fills made outside WM_PAINT.
func (p *Presentation) drawItem(v *ClientView, c dialogItem) {
    x, y, w, h := c.X, v.Height - c.Y - c.H, c.W, c.H

    if w <= 0 || h <= 0 || x >= v.Width || x + w <= 0 || y >= v.Height || y + h <= 0 {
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
        raw = p.titles[p.children[pair{c.Handle, 1}]]
    }

    caption := strings.ReplaceAll(raw, "~", "")

    if c.Class == wcEntryField || c.Class == wcComboBox {
        caption = raw
    }

    font := p.face(c.Handle)
    metrics := font.Metrics()
    tw, th := metrics.Width(caption), metrics.Height()
    left, top := x, y + (h - th) / 2

    switch c.Class {
        case 0: // registered, owner-drawn child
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

        case wcScrollbar: // WC_SCROLLBAR with a guest paint procedure
            v.Marks = offsetMarks(v.Marks, p.marks[c.Handle], x, y)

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
                ink := [...]int{0, 0x808080, face}[kind - ssFgndFrame]

                edge(x, y, w, h, ink, ink)

                return
            }

            if kind == ssIcon {
                v.drawStaticIcon(c, x, y)

                return
            }

            if kind == ssText {
                if c.Style & dtWordBreak != 0 {
                    v.wrapStatic(c, caption, font, x, y)

                    return
                }

                font = fitStaticFont(font, caption, w, h)
                metrics = font.Metrics()
                tw, th = metrics.Width(caption), metrics.Height()
                top = y + (h - th) / 2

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
            if c.Style & buttonKindMask == bsPushButton {
                if c.Style & bsDefault != 0 {
                    edge(x - 1, y - 1, w + 2, h + 2, 0, 0)
                }

                edge(x, y, w, h, 0, 0)

                left = x + (w - tw) / 2

                if p.pressed == c.Handle && c.Handle != 0 {
                    edge(x + 1, y + 1, w - 2, h - 2, dark, light)
                    edge(x + 2, y + 2, w - 4, h - 4, 0x808080, light)

                    left++
                    top++
                } else {
                    edge(x + 1, y + 1, w - 2, h - 2, light, dark)
                    edge(x + 2, y + 2, w - 4, h - 4, light, 0x808080)
                }
            } else {
                kind := c.Style & buttonKindMask
                radio := kind == bsRadioButton || kind == bsAutoRadioButton
                gap := 18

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
            edge(x, y, w, h, dark, light)

            left += 2

        case wcComboBox, wcSpinButton: // WC_COMBOBOX and WC_SPINBUTTON
            if c.Class == wcSpinButton {
                h = p.spinHeight(c)
                y += c.H - h
            } else {
                h = min(h, 22)
            }

            top = y + (h - th) / 2

            fill(x, y, w, h, light)
            edge(x, y, w, h, dark, light)
            fill(x + w - 17, y + 1, 16, h - 2, face)
            edge(x + w - 17, y + 1, 16, h - 2, light, dark)

            if c.Class == wcSpinButton {
                v.spinArrows(x + w - 17, y + 1, 16, h - 2)
            } else {
                for i := range 4 {
                    fill(x + w - 13 + i, y + h / 2 - 2 + i, 7 - 2 * i, 1, 0)
                }
            }

            left += 4
    }

    if c.Class == wcEntryField || c.Class == wcComboBox || c.Class == wcSpinButton ||
        c.Class == wcButton && c.Style & buttonKindMask != bsPushButton {
        limit := x + w - left

        switch c.Class {
            case wcComboBox, wcSpinButton:
                limit -= 18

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

    color := -1

    if p.Disabled[c.Handle] {
        color = 8
    }

    v.Runs = append(v.Runs, TextRun{Window: c.Handle, X: left, Y: top, Text: caption, Color: color, Font: font})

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
            pmColor(color),
        )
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
func (v *ClientView) spinArrows(x, y, w, h int) {
    if h < 8 {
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
    v.polygon(0, image.Pt(x + 2, y + 6), image.Pt(x + 5, y + 2), image.Pt(x + 8, y + 6))
    v.polygon(0, image.Pt(x + w - 8, y + h - 6), image.Pt(x + w - 5, y + h - 2), image.Pt(x + w - 2, y + h - 6))
}
