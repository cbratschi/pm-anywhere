package pm

// listViewport is the WC_LISTBOX state shared by LM_* messages and both
// host adapters. Positions are zero-based rows or logical PM pels.
// A zero extent selects the default based on the font and window size.
type listViewport struct {
    top    int
    height int
    width  int
    left   int
    page   *ownerPage // Visible LS_OWNERDRAW rows retained between PM paints.
}

// lsHorzScroll requests a horizontal scrollbar on a stand-alone list.
// The same bit has an unrelated meaning in a combo box.
const lsHorzScroll = 0x0008 // LS_HORZSCROLL in PMWIN.H.

// horizontalList reports whether the list accepts LM_SETITEMWIDTH.
func (c *standardControl) horizontalList() bool {
    return c.Class == wcListBox && c.Style & lsHorzScroll != 0
}

// listHandle identifies the window holding the list rows. The two combo
// children share the parent's item array and selection.
func (p *Presentation) listHandle(c *standardControl) int {
    if c.Class == wcComboBox {
        if child := p.children[pair{c.Handle, comboListID}]; child != nullHandle {
            return child
        }
    }

    return c.Handle
}

// listCellHeight returns an explicit LM_SETITEMHEIGHT override or the
// height of a complete row in the control's current font.
func (p *Presentation) listCellHeight(handle int, c *standardControl) int {
    if c != nil && c.port.height > 0 {
        return c.port.height
    }

    return max(1, p.face(handle).Metrics().Height())
}

// The Warp 4 Display and Open dialogs show a one-pel outer bevel around
// the entire control, a second recessed edge around the rows, and a
// fourteen-pel horizontal strip inside the outer frame.
const (
    listEdge             = 1
    listRim              = 2 * listEdge
    listHorizontalHeight = 14
)

// ListAreas separates host text input and the vertical PM bar. The stock
// painter owns the surrounding bevels and the horizontal scrollbar. All
// boxes use top-left client coordinates in logical PM pels.
type ListAreas struct {
    Rows       ControlBox
    Bar        ControlBox
    Horizontal bool // LS_HORZSCROLL uses the guest's horizontal viewport.
}

// listAreas returns the interior and vertical scrollbar bounds for a PM
// list. The supplied box ends above any horizontal scrollbar.
func listAreas(box ControlBox) ListAreas {
    return ListAreas{
        Rows: ControlBox{
            X: box.X + listRim,
            Y: box.Y + listRim,
            W: max(0, box.W - 2 * listRim - ChoiceBarWidth),
            H: listInterior(box.H, false),
        },
        Bar: ControlBox{
            X: box.X + box.W - listEdge - ChoiceBarWidth,
            Y: box.Y + listEdge,
            W: ChoiceBarWidth,
            H: max(0, box.H - 2 * listEdge),
        },
    }
}

// listInterior returns the height inside the list bevels and above a
// horizontal scrollbar. LS_NOADJUSTPOS may leave a partial last row.
func listInterior(height int, horizontal bool) int {
    if horizontal {
        height -= listHorizontalHeight
    }

    return max(0, height - 2 * listRim)
}

// listPage counts complete rows. A tiny or temporarily hidden list still
// moves by one row when it receives a page navigation key.
func (p *Presentation) listPage(c *standardControl) int {
    handle := p.listHandle(c)
    height := listInterior(p.sizes[handle][1], c.horizontalList())

    return max(1, height / p.listCellHeight(handle, c))
}

// topIndex reads the current row without altering the selected item or
// the independently movable cursor of a multiple-selection list.
func (c *standardControl) topIndex() int {
    if len(c.items) == 0 {
        return litNone
    }

    return min(c.port.top, len(c.items) - 1)
}

// setListTop implements LM_SETTOPINDEX. PM3 topic 2351 defines a signed
// item index. The message requests the row even before a host is attached.
func (c *standardControl) setListTop(row int) int {
    if row < 0 || row >= len(c.items) {
        return pmFalse
    }

    c.port.top = row

    return pmTrue
}

// setListExtent handles LM_SETITEMHEIGHT and LM_SETITEMWIDTH. Both take
// a ULONG in pels. PM3 topics 2324 and 2342 explicitly exclude another
// WM_MEASUREITEM callback. Keep the shared surface allocation bounds.
func (c *standardControl) setListExtent(message, pels int) int {
    if pels <= 0 || pels > maxSurfaceAxis {
        return pmFalse
    }

    switch message {
        case lmSetItemHeight:
            c.port.height = pels

        case lmSetItemWidth:
            if !c.horizontalList() {
                return pmFalse
            }

            c.port.width = pels

        default:
            return pmFalse
    }

    return pmTrue
}

// showListRow scrolls only when navigation would put the cursor outside
// the visible rows. Page keys preserve the row's place within its page.
func (p *Presentation) showListRow(c *standardControl, row, key int) {
    if row < 0 || row >= len(c.items) {
        return
    }

    page := p.listPage(c)
    first := c.port.top

    switch key {
        case vkPageDown:
            first += page

        case vkPageUp:
            first -= page
    }

    first = max(row - page + 1, min(first, row))
    c.port.top = max(0, min(first, len(c.items) - page))
}
