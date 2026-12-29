package pm

// Warp drop-down combos reserve two recessed edges, a text margin above
// and below the font cell and a separate arrow. The 17-pel strip includes
// the divider and right rim in both the Warp 4 Font and Open dialogs.
const (
    comboEdge       = 1 // Width of each bevel line in logical pels.
    comboRim        = 2 * comboEdge
    comboMargin     = 1  // Clear pel above and below the text cell.
    comboButton     = 14 // Raised arrow button, excluding divider and rim.
    comboArrowStrip = comboEdge + comboButton + comboRim
)

// cbmShowList and cbmIsListShowing are PMWIN.H combination box messages.
const (
    cbmShowList      = 0x0170 // CBM_SHOWLIST
    cbmIsListShowing = 0x0172 // CBM_ISLISTSHOWING
)

// simpleCombo identifies a permanent list by the WC_COMBOBOX style bits.
// CBS_COMPATIBLE and the entry and list options are independent flags.
func (item dialogItem) simpleCombo() bool {
    const kind = cbsSimple | cbsDropdown | cbsDropdownList

    return item.Class == wcComboBox && item.Style & kind == cbsSimple
}

// comboEntryWidth reserves the drop-down button only for a collapsible list.
func (item dialogItem) comboEntryWidth(width int) int {
    if item.simpleCombo() {
        return width
    }

    return max(0, width - comboArrowStrip)
}

// layoutCombo places the implicit children using PM's lower-left origin.
// A dialog can query CBID_LIST and CBID_EDIT before the first SWP_SIZE.
func (p *Presentation) layoutCombo(parent int) {
    c := p.controls[parent]

    if c == nil || c.Class != wcComboBox {
        return
    }

    size := p.sizes[parent]
    height := p.comboHeight(parent, size[1])
    rows := size[1] - height

    if list := p.children[pair{parent, comboListID}]; list != nullHandle {
        width := size[0]

        if c.simpleCombo() {
            //PM Reference, Volume II, 17-1 offsets the list by one dialog unit
            p.origins[list] = pair{pixelsPerDialogUnit, 0}
            width = max(0, width - pixelsPerDialogUnit)
        }

        p.sizes[list] = pair{width, rows}
    }

    if edit := p.children[pair{parent, comboEditID}]; edit != nullHandle {
        p.sizes[edit] = pair{c.comboEntryWidth(size[0]), height}
        p.origins[edit] = pair{0, rows}
    }
}

// editableComboChild reports whether the CBS_SIMPLE entry accepts input.
// The permanent list can remain enabled when the entry is hidden or disabled.
func (p *Presentation) editableComboChild(parent int) bool {
    edit := p.children[pair{parent, comboEditID}]

    return !p.windowDisabled(parent) && (edit == nullHandle ||
        !p.hiddenWindow(edit) && !p.windowDisabled(edit) && !p.destroying[edit])
}

// fieldControl resolves a host field to the control that owns its data.
// Only the visible list of CBS_SIMPLE can address the combo as a child.
// A hidden list or a delayed event after destruction cannot edit the entry.
func (p *Presentation) fieldControl(handle int) *standardControl {
    if c := p.controls[handle]; c != nil {
        return c
    }

    parent := p.parents[handle]
    c := p.controls[parent]

    if c == nil || !c.simpleCombo() || handle == nullHandle ||
        p.children[pair{parent, comboListID}] != handle ||
        p.sizes[handle][0] <= 0 || p.sizes[handle][1] <= 0 ||
        p.hiddenWindow(handle) || p.destroying[handle] {
        return nil
    }

    return c
}

// fieldFocus reports the host field that owns keyboard input. A permanent
// list and its entry share one tab stop but have separate focus rectangles.
func (p *Presentation) fieldFocus() int {
    if p.fieldControl(p.focus) != nil {
        return p.focus
    }

    return p.controlTarget(p.focus)
}

// comboHeight limits the top field to one font row and its border.
// The remaining height belongs to the permanent or drop-down list.
func (p *Presentation) comboHeight(handle, requested int) int {
    row := p.face(handle).Metrics().Height()

    return min(requested, row + 2 * (comboRim + comboMargin))
}

// recessedEdge draws a one-pel PM edge, including the two lower corners
// that retain the color of their respective vertical sides.
func (v *ClientView) recessedEdge(x, y, width, height, dark, light int) {
    const edge = 1 // One logical pel per side.

    if min(width, height) < 2 * edge {
        return
    }

    v.fillControl(x, y, edge, height, dark)
    v.fillControl(x, y, width - edge, edge, dark)
    v.fillControl(x + width - edge, y, edge, height, light)
    v.fillControl(x + edge, y + height - edge, width - edge, edge, light)
}

// comboFrame draws the recessed border of a WC_COMBOBOX. Both lower
// corners retain the color of their vertical edge. A drop-down adds a
// raised button with the face exposed where the two diagonal bevels meet.
func (p *Presentation) comboFrame(v *ClientView, item dialogItem, top, height int) {
    x, width := item.X, item.W
    face := p.controlFace()
    light := p.systemColor(sysClrButtonLight)
    dark := p.systemColor(sysClrButtonDark)
    paper := p.editorColors(item.Handle).paper

    v.controls = true

    v.fillControl(x, top, width, height, face)

    for i, colors := range [...][2]int{{dark, light}, {pmColor(clrBlack), face}} {
        w, h := width - 2 * i, height - 2 * i

        if min(w, h) < 2 * comboEdge {
            return
        }

        v.recessedEdge(x + i, top + i, w, h, colors[0], colors[1])
    }

    y, h := top + comboRim, height - 2 * comboRim

    if item.simpleCombo() {
        if min(h, width - 2 * comboRim) > 0 {
            v.fillControl(x + comboRim, y, width - 2 * comboRim, h, paper)
        }

        return
    }

    right := x + width - comboArrowStrip

    if h <= 0 || right < x + comboRim {
        return
    }

    //CBS_DROPDOWNLIST uses a static selection field inside the recess
    textTop, textRight := y, right

    if item.Style & cbsDropdownList != 0 {
        textTop += comboMargin
        textRight -= comboRim
    }

    v.fillControl(x + comboRim, textTop, textRight - x - comboRim, y + h - textTop, paper)
    v.fillControl(right, y, comboEdge, h, dark)

    button := right + comboEdge

    for i := range comboRim {
        w := comboButton - 2 * i - comboEdge
        side := h - 2 * i - comboEdge

        if side <= 0 {
            break
        }

        left, row := button + i, y + i

        v.fillControl(left, row, w, comboEdge, light)
        v.fillControl(left, row, comboEdge, side, light)
        v.fillControl(left + w, row + comboEdge, comboEdge, side, dark)
        v.fillControl(left + comboEdge, row + side, w, comboEdge, dark)
    }

    arrow := systemArrow(button + comboButton / 2, y + h / 2, true, p.windowDisabled(item.Handle), false)

    if arrow.Y >= y && arrow.Y + arrow.H <= y + h {
        v.Marks = append(v.Marks, arrow)
    }
}
