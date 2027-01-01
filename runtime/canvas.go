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
    gripTop            int             // Strip origin with the thumb at the start of its track.
    Dialog             bool
    Focus              int  // Focused child HWND, or zero when the client owns the focus.
    TabStops           bool // The active control list accepts Tab navigation.
    TextInput          bool // The guest created a caret in this client.
    Marks, StatusMarks []Mark
    Outline            []Mark        // Destination inversions and the temporary WinTrackRect border.
    controls           bool          // Standard PM chrome must use the common device painter.
    paths              []controlPath // Vector outlines interleaved with the solid fills.
    Runs, StatusText   []TextRun
    Icons              []IconRun // Retained GPI pointer copies above the client background.
    iconSource         *Image    // Guest resource directory for copies without embedded artwork.
    face               int       // Background of undrawn pels, with the Warp default for a zero value.
    StatusHeight       int
    Picture            *Drawing   // Image painted by a child of a program-built dialog.
    Tip                *PopupView // Front nonactivating desktop layer and its visible siblings.
    Popup              *PopupView // Focused desktop layer and visible owner windows.
    CaretStyle         int        // OS/2 CURSOR_* flags, including frame and flash.
    Caret              *Mark
    scrollChildren     []scrollChild // Corresponding PM state in paint order.
    ScrollControls     []ControlBox  // Visible child and lower frame scrollbar hit areas.
    separateButtons    bool          // The host places the original push-button faces above this surface.
    Buttons            []ControlBox  // Enabled buttons and their BS_NOPOINTERFOCUS policy.
    Fields             []FieldView   // Active entry fields and choices on the visible dialog page.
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
// pointer input. Compound frames and plain bitmap views have their own hosts.
func (m *Machine) usesCanvas() bool {
    if m.InBrowser() {
        return false
    }

    if m.DesktopClient() {
        return !m.hiddenWindow(m.clientHWND) && m.desktopSize() != (pair{})
    }

    if m.hasCaret || len(m.clientItems()) > 0 || m.documentPane() != nullHandle || m.hasClientPanes() ||
        len(m.inversions.windows[m.clientHWND]) != 0 {
        return true
    }

    if m.Drawing != nil {
        return m.manualFrame && (m.statusHandle() != nullHandle ||
            m.bandTarget != nullHandle && m.isDescendant(m.bandTarget, m.clientHWND))
    }

    //a solid background and a painted status window are a complete client
    //even one clipped primitive can be the entire output of a repaint
    if len(m.marks[m.clientHWND]) != 0 ||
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

    return m.clientSnapshot(false, nil)
}

// clientSnapshot paints the common PM client and its controls. A frame
// projection includes the horizontal inset reserved by WM_FORMATFRAME,
// while an isolated dialog keeps its own origin and dimensions.
func (m *Machine) clientSnapshot(combined bool, layers []clientPane) *ClientView {
    size := m.sizes[m.clientHWND]
    left := 0

    if combined {
        left = m.clientInset()
    }

    v := &ClientView{
        Width:      left + size[0],
        Height:     size[1],
        Dialog:     m.FixedDialog(),
        face:       m.controlFace(),
        iconSource: m.Image,
        Tip:        m.tipView(combined),
        Popup:      m.popupView(),
    }

    if m.viewer != nil {
        v.Picture = m.viewer.picture
    } else if m.modal != nil {
        v.Picture = m.modal.childPicture(size)
    }

    v.TextInput = m.hasCaret
    status := m.statusHandle()
    v.StatusHeight = m.sizes[status][1]
    v.StatusMarks = m.statusMarks(status)

    if v.Dialog {
        if rgb, ok := m.presentationColor(m.clientHWND, ppBackgroundColor, ppBackgroundColorIndex); ok {
            v.fillControl(0, 0, v.Width, v.Height, rgb)
        }
    }

    panes := combined || m.hasClientPanes()

    if panes && !combined {
        layers = m.clientPanes(false)
    } else if !panes && m.Drawing == nil {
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
                if panes {
                    continue
                }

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
        v.Caret = &Mark{X: left + c.x, Y: v.Height - c.y - c.height, W: c.width, H: c.height}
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

    if !panes {
        m.addInversions(v, m.clientHWND, 0, 0)
    }

    m.drawClientItems(v, m.clientItems(), layers)

    if track := m.windows.tracking; track != nil {
        parent, child := m.origin(m.clientHWND), m.origin(track.window)
        x := left + child[0] - parent[0]
        y := v.Height - m.sizes[track.window][1] - child[1] + parent[1]
        v.Outline = offsetMarks(v.Outline, m.dragBorder, x, y)
    }

    //keep the top-left client coordinates fixed when attaching the lower frame strip
    if bottom := m.horizontalBar(); bottom.handle != nullHandle {
        v.addScroll(bottom, m.controlFace())

        v.fillControl(left + size[0], v.Height, v.ScrollWidth, bottom.bounds.H, m.controlFace())

        v.Height += bottom.bounds.H
    }

    return v
}

// drawClientItems computes keyboard focus in dialog order. Guest-painted
// panes and standard controls then share the same visible areas.
func (m *Machine) drawClientItems(v *ClientView, items []dialogItem, panes []clientPane) {
    if len(items) == 0 && len(panes) == 0 {
        return
    }

    stops := m.dialogStops(items)
    v.TabStops = len(stops) != 0

    var focus dialogItem

    if m.focus != m.clientHWND {
        v.Focus = m.fieldFocus()

        for _, item := range stops {
            if item.Handle == v.Focus && !isFieldClass(item.Class) && item.Class != wcMLE {
                focus = item

                break
            }
        }
    }

    m.drawControlGroup(v, items, panes, focus, maxWindowDepth)
}

// drawControlGroup paints one dialog or notebook page in live sibling order.
// The field list retains the declaration order used for keyboard traversal.
func (m *Machine) drawControlGroup(
    v *ClientView,
    items []dialogItem,
    panes []clientPane,
    focus dialogItem,
    depth int,
) {
    if depth <= 0 {
        return
    }

    start := len(v.Fields)
    order := m.paintOrder(items)
    clips := m.controlClips(v, order, panes)

    for i, item := range order {
        //separate button faces still occlude the stock controls behind them
        if v.separateButtons && item.pushButton() {
            continue
        }

        parts := clips[i]
        view := v

        if parts != nil {
            if len(parts) == 0 {
                continue
            }

            view = &ClientView{
                Width:      v.Width,
                Height:     v.Height,
                Dialog:     v.Dialog,
                face:       v.face,
                iconSource: v.iconSource,
            }
        }

        if item.Class == wcFrame {
            top := v.Height - item.Y

            v.coverFrame(image.Rect(item.X, top - item.H, item.X + item.W, top))
        }

        if book := m.books[item.Handle]; book != nil {
            page := m.drawBook(view, item, book)

            m.drawControlGroup(view, page, nil, focus, depth - 1)
        } else {
            if item.Class == wcMLE && item.Style & mlsScrollbars != 0 {
                m.multilineEntry(item.Handle)
            }

            m.drawItem(view, item)
            m.addField(view, item)
        }

        //the notebook draws its own cursor on the selected tab
        if item.Class != wcNotebook && focus.Handle != nullHandle && focus.Handle == item.Handle {
            view.focusRect(focus)
        }

        if parts != nil {
            v.clippedControl(view, parts)
        }
    }

    if len(items) > 1 && len(v.Fields) > start + 1 && &items[0] != &order[0] {
        positions := make(map[int]int, len(items))

        for i, item := range items {
            positions[item.Handle] = i
        }

        slices.SortStableFunc(v.Fields[start:], func(a, b FieldView) int {
            return positions[m.controlTarget(a.Handle)] - positions[m.controlTarget(b.Handle)]
        })
    }
}

// statusMarks composites visible children of a program-built status bar.
// A child may supply its own resize grip or another owner-drawn indicator.
func (p *Presentation) statusMarks(status int) []Mark {
    base := p.marks[status]

    if status == nullHandle {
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

    p.sortWindows(children)

    out := slices.Clone(base)

    for _, h := range children {
        pos := p.origins[h]
        y := p.sizes[status][1] - pos[1] - p.sizes[h][1]
        out = offsetMarks(out, p.marks[h], pos[0], y)
    }

    return out
}

// controlTextColor preserves a guest's explicit RGB or indexed label color.
// Static text and group titles use SYSCLR_WINDOWSTATICTEXT on every frame.
func (p *Presentation) controlTextColor(c dialogItem, run *TextRun) {
    const sysclrWindowStaticText = -26 // SYSCLR_WINDOWSTATICTEXT

    run.Color = clrBlack

    if p.windowDisabled(c.Handle) || c.simpleCombo() && !p.editableComboChild(c.Handle) {
        run.Color = clrDarkGray

        return
    }

    if c.Class == wcEntryField || c.Class == wcComboBox {
        run.resolved = p.editorColors(c.Handle).ink + 1

        return
    }

    kind := c.Style & staticKindMask

    if c.Class != wcStatic || kind != ssText && kind != ssGroupBox {
        return
    }

    if rgb, ok := p.presentationColor(c.Handle, ppForegroundColor, ppForegroundColorIndex); ok {
        run.resolved = rgb + 1
    } else {
        run.resolved = p.systemColor(sysclrWindowStaticText) + 1
    }
}

// drawItem paints PM standard control classes. Subclassed controls keep
// their own GPI surfaces, including fills made outside WM_PAINT.
func (p *Presentation) drawItem(v *ClientView, c dialogItem) {
    x, y, w, h := c.X, v.Height - c.Y - c.H, c.W, c.H

    if w <= 0 || h <= 0 || x >= v.Width || x + w <= 0 || y >= v.Height || y + h <= 0 {
        return
    }

    p.addInversions(v, c.Handle, x, y)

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

    if c.Class == wcScrollbar {
        if child := p.controlScroll(c, v.Height); child.handle != nullHandle {
            v.addScroll(child, p.controlFace())
        } else {
            v.Marks = offsetMarks(v.Marks, p.marks[c.Handle], x, y)
        }

        return
    }

    v.controls = true

    if p.childFrame(c.Handle) != nil {
        p.drawChildFrame(v, c, y)

        return
    }

    fill, edge := v.fillControl, v.controlEdge

    raw := p.titles[c.Handle]

    var bitmap *image.RGBA

    if c.pushButton() && c.Style & bsBitmap != 0 {
        var button Button

        button.setCaption(c.Style, raw)

        raw = button.Label
        bitmap = p.buttonBitmap(c.Handle, button.Resource)
    }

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

        if field := p.controls[c.Handle]; field != nil && field.firstChar > entryStart {
            chars := []rune(raw)
            caption = string(chars[min(len(chars), field.firstChar):])
        }
    }

    font := p.face(c.Handle)
    metrics := font.Metrics()
    tw, th := metrics.Width(caption), metrics.Height()
    left, top := x, y + (h - th) / 2

    switch c.Class {
        case wcMLE: // WC_MLE
            entry := p.entries[c.Handle]
            bars := p.multilineBars(c, v.Height)
            colors := p.editorColors(c.Handle)

            if bars.vertical.handle != nullHandle || bars.horizontal.handle != nullHandle {
                fill(x, y, w, h, face)

                page := entry.rows.page

                fill(x, y, page.Width, page.Height, colors.paper)
                edge(x, y, page.Width, page.Height, dark, light)
                entry.rows.drawRows(v, c, font, x, y, colors.ink)

                for _, strip := range []scrollTarget{bars.vertical, bars.horizontal} {
                    if strip.handle != nullHandle {
                        v.addScroll(strip, face)
                    }
                }
            } else {
                v.drawEntry(entry, c, font, x, y, colors)
            }

            return

        case wcListBox: // WC_LISTBOX
            strip := p.listBar(c, v.Height)

            fill(x, y, w, h, face)
            v.recessedEdge(x, y, w, h, p.systemColor(sysClrButtonDark), p.systemColor(sysClrButtonLight))

            if strip.handle != nullHandle {
                h -= strip.bounds.H

                // The horizontal and vertical bars share a lit seam above the corner.
                corner := strip.bounds.X + strip.bounds.W

                fill(corner, strip.bounds.Y, x + w - corner - listEdge, listEdge, p.systemColor(sysClrButtonLight))
                v.addScroll(strip, face)
            }

            box := listAreas(ControlBox{X: x, Y: y, W: w, H: h}).Rows

            if box.W > 0 && box.H > 0 {
                fill(box.X, box.Y, box.W, box.H, p.editorColors(c.Handle).paper)
                v.controlEdge(
                    box.X - listEdge, box.Y - listEdge,
                    box.W + 2 * listEdge, box.H + 2 * listEdge,
                    pmColor(clrBlack), face,
                )
            }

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

        case wcContainer: // WC_CONTAINER
            p.drawContainer(v, c, x, y)

            return

        case wcSlider: // WC_SLIDER
            p.drawSlider(v, c, x, y)

            return

        case wcStatic: // WC_STATIC
            kind := c.Style & staticKindMask

            if kind >= ssFgndRect && kind <= ssBkgndRect {
                ink := [...]int{pmColor(clrBlack), pmColor(clrDarkGray), face}[kind - ssFgndRect]

                fill(x, y, w, h, ink)

                return
            }

            if kind >= ssFgndFrame && kind <= ssBkgndFrame {
                ink := [...]int{pmColor(clrBlack), pmColor(clrDarkGray), face}[kind - ssFgndFrame]

                if kind == ssFgndFrame {
                    if rgb, ok := p.presentationColor(c.Handle, ppForegroundColor, ppForegroundColorIndex); ok {
                        ink = rgb
                    }
                }

                edge(x, y, w, h, ink, ink)

                return
            }

            if kind == ssIcon || kind == ssBitmap {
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
            preserve := c.Style & bsNoPointerFocus != 0

            if !p.windowDisabled(c.Handle) {
                v.Buttons = append(v.Buttons, ControlBox{
                    X:              x,
                    Y:              y,
                    W:              w,
                    H:              h,
                    NoPointerFocus: preserve,
                })
            }

            if c.Style & buttonKindMask == bsUserButton && len(p.marks[c.Handle]) != 0 {
                v.Marks = offsetMarks(v.Marks, p.marks[c.Handle], x, y)

                return
            }

            if c.pushButton() {
                pressed := p.buttonHighlighted(c.Handle)
                left = x + (w - tw) / 2

                p.drawPushButton(v, c, y, pressed)

                if bitmap != nil {
                    textHeight := th

                    if caption == "" {
                        textHeight = 0
                    }

                    top = p.drawButtonBitmap(v, c, bitmap, y, textHeight, pressed)
                }

                if pressed {
                    left++
                    top++
                }
            } else {
                kind := c.Style & buttonKindMask
                side := min(choiceSide, w, h)
                gap := side + choiceLabelGap

                //a choice button can occupy the caption of a separate SS_GROUPBOX
                background := face

                if rgb, ok := p.presentationColor(c.Handle, ppBackgroundColor, ppBackgroundColorIndex); ok {
                    background = rgb
                }

                fill(x, y, w, h, background)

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
                    p.windowDisabled(c.Handle),
                )

                left += gap
            }

        case wcEntryField: // WC_ENTRYFIELD
            paper := p.editorColors(c.Handle).paper

            fill(x, y, w, h, paper)

            //ES_MARGIN requests the entry's own bevel, independent of any parent
            if c.Style & entryMargin != 0 {
                const inset = 1 // Logical pel between the two recessed edges.

                edge(x, y, w, h, p.systemColor(sysClrButtonDark), light)
                edge(x + inset, y + inset, w - 2 * inset, h - 2 * inset, pmColor(clrBlack), face)

                //cap rounded hairlines at the same absolute edges as the live editor
                rim := entryRim(c.Style)

                fill(x + rim, y + rim, w - 2 * rim, h - 2 * rim, paper)
            }

            left += entryPadding(c.Style)

        case wcComboBox:
            h = p.comboHeight(c.Handle, h)

            handle := p.children[pair{c.Handle, comboListID}]

            if c.simpleCombo() && c.H > h && p.fieldControl(handle) != nil {
                list := dialogItem{
                    Handle: handle,
                    Class:  wcListBox,
                    X:      x + p.origins[handle][0],
                    Y:      c.Y,
                    W:      p.sizes[handle][0],
                    H:      c.H - h,
                }

                p.drawItem(v, list)
            }

            if edit := p.children[pair{c.Handle, comboEditID}]; c.simpleCombo() &&
                edit != nullHandle && p.hiddenWindow(edit) {
                return
            }

            top = y + (h - th) / 2
            left += entryTextInset

            p.comboFrame(v, c, y, h)

        case wcSpinButton:
            h = p.spinHeight(c)
            y += c.H - h
            top = y + (h - th) / 2

            fill(x, y, w, h, light)
            edge(x, y, w, h, dark, light)

            arrowX, arrowY := x + w - spinArrowWidth - spinRim, y + spinRim
            arrowHeight := h - 2 * spinRim

            fill(arrowX, arrowY, spinArrowWidth, arrowHeight, face)
            edge(arrowX, arrowY, spinArrowWidth, arrowHeight, light, dark)

            step := spinIdle

            if p.pressed == c.Handle {
                step = p.pressPart
            }

            v.spinArrows(arrowX, arrowY, spinArrowWidth, arrowHeight, step)

            left += spinTextInset
    }

    if c.Class == wcEntryField || c.Class == wcComboBox || c.Class == wcSpinButton ||
        c.Class == wcButton && !c.pushButton() {
        limit := x + w - left

        switch c.Class {
            case wcComboBox:
                limit = c.comboEntryWidth(w) - (left - x) - comboRim

            case wcSpinButton:
                limit -= spinArrowWidth + 2 * spinRim

            case wcEntryField:
                limit -= entryPadding(c.Style)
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

    if c.Class == wcEntryField || c.Class == wcComboBox {
        rim := comboRim

        if c.Class == wcEntryField {
            rim = entryRim(c.Style)
        }

        if h <= 2 * rim {
            return
        }

        if h - 2 * rim < th {
            //the live editor leaves both recessed edges exposed
            run.clip = image.Rect(0, y + rim - top, run.Width(), y + h - rim - top)
        }
    }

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

// pushButtonRim and pushButtonBevel reserve space around a WC_BUTTON
// caption or image in logical pels at every display density.
const (
    pushButtonRim   = 1 // Outer pel reserved for the default indicator.
    pushButtonBevel = 2 // Highlight and shadow thickness.
)

// buttonMiddle resolves the system face and the control's background
// override for both text and bitmap push buttons.
func (p *Presentation) buttonMiddle(handle int) int {
    face := p.controlFace()

    if rgb, ok := p.windows.colors[sysClrButtonMiddle]; ok {
        face = rgb
    }

    return p.buttonParameterColor(handle, ppButtonBackgroundColor, face)
}

// drawPushButton paints the PM rim inside the control's hit rectangle.
// Only BS_DEFAULT occupies the outer pel. A press reverses the inner bevel
// while preserving the assigned face and the default command indicator.
func (p *Presentation) drawPushButton(v *ClientView, c dialogItem, y int, pressed bool) {
    const rim = pushButtonRim

    x, w, h := c.X, c.W, c.H
    middle := p.buttonMiddle(c.Handle)

    if c.Style & bsNoBorder != 0 || min(w, h) <= 2 * rim {
        v.fillControl(x, y, w, h, middle)

        return
    }

    light := p.buttonParameterColor(c.Handle, ppButtonBorderLightColor, p.systemColor(sysClrButtonLight))
    dark := p.buttonParameterColor(c.Handle, ppButtonBorderDarkColor, p.systemColor(sysClrButtonDark))
    outer, trailing := dark, light
    defaultButton := c.Style & bsDefault != 0
    borderLight := light

    if defaultButton {
        //back the full rim when a rounded hairline leaves a fractional gap
        v.fillControl(x, y, w, h, middle)

        outer, trailing = middle, middle
    } else {
        v.fillControl(x + rim, y + rim, w - 2 * rim, h - 2 * rim, middle)
    }

    v.controlEdge(x + rim, y + rim, w - 2 * rim, h - 2 * rim, outer, trailing)

    if pressed {
        light, dark = dark, light
    }

    for i := rim + 1; i <= rim + pushButtonBevel && 2 * i < min(w, h); i++ {
        v.controlEdge(x + i, y + i, w - 2 * i, h - 2 * i, light, dark)
    }

    if defaultButton {
        //paint the default indicator last so rounded inner bevels cannot narrow it
        start := len(v.Marks)

        v.controlEdge(x, y, w, h, p.systemColor(sysClrButtonDefault), borderLight)

        for i := start; i < len(v.Marks); i++ {
            edge := &v.Marks[i]
            edge.anchorEnd = edge.X > x || edge.Y > y
        }
    }
}

// drawStaticIcon centers a static image resource and emits opaque horizontal runs.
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
