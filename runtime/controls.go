package pm

import (
    "fmt"
    "slices"
    "strings"
    "unicode/utf8"

    "golang.org/x/text/encoding/charmap"
)

// standardControl retains state for dynamically created PM controls. Positions
// come from the live window tree because PMApp moves controls after creation.
type standardControl struct {
    dialogItem
    owner         int  // PM window that receives notifications.
    selection     int  // Zero-based item index, or -1 for no selection.
    rangeMP       int  // Packed entry-field selection returned by EM_QUERYSEL.
    limit         int  // CP850 byte limit, or zero for the default.
    comboReadOnly bool // The combo's entry has its own style, separate from CBS flags.
    items         []string
    handles       []int // Application-defined data for each list item.
    rows, columns int   // Value set dimensions from VSCDATA.
    cells         []int // Guest color indices in row-major order.
}

// FieldView describes an entry, list or combo box in top-left client coordinates.
// A non-nil Choices slice identifies a combo or list box, even if empty.
type FieldView struct {
    ControlBox
    Handle   int
    Limit    int // Maximum CP850 byte count, excluding the terminator.
    Selected int // Zero-based choice index, or -1 for no selection.
    Choices  []string
    List     bool // Show all visible rows instead of a combo box.
    Editable bool // CBS_SIMPLE or CBS_DROPDOWN has an entry alongside the list.
    ReadOnly bool // Allow selection and copying while rejecting typed changes.
}

// OS/2 assigns these child IDs to the list and edit portions of a combo box.
const (
    comboListID = 0x29a
    comboEditID = 0x29b
)

// controlChild resolves WinWindowFromID and creates the two standard combo
// subwindows on demand. The parent retains the text and selection state so
// changing focus cannot duplicate or detach the contents of the control.
func (p *Presentation) controlChild(parent, id int) int {
    key := pair{parent, id}
    handle := p.children[key]

    if handle != 0 || id != comboListID && id != comboEditID {
        return handle
    }

    c := p.controls[parent]

    if c == nil || c.Class != wcComboBox {
        return 0
    }

    handle = p.next()
    p.children[key] = handle
    p.parents[handle] = parent
    p.owners[handle] = parent

    size := p.sizes[parent]
    height := min(22, size[1])

    if id == comboListID {
        p.systemClasses[handle] = wcListBox
        p.sizes[handle] = pair{size[0], size[1] - height}
    } else {
        p.systemClasses[handle] = wcEntryField
        p.sizes[handle] = pair{max(0, size[0] - 17), height}
        p.origins[handle] = pair{0, size[1] - height}
    }

    return handle
}

// controlTarget returns the window that owns entry text and list state.
// OS/2 callers can address the same data through a combo box or its children.
func (p *Presentation) controlTarget(h int) int {
    parent := p.parents[h]

    if c := p.controls[parent]; h != 0 && c != nil && c.Class == wcComboBox &&
        (p.children[pair{parent, comboEditID}] == h ||
            p.children[pair{parent, comboListID}] == h) {
        return parent
    }

    return h
}

// inFilePane rejects detached controls left over from a previous document.
func (p *Presentation) inFilePane(h int) bool {
    body := p.children[pair{p.clientHWND, filePaneID}]

    for depth := 0; h > 1 && depth < 32 && !p.destroying[h]; depth++ {
        if h == body {
            return true
        }

        h = p.parents[h]
    }

    return false
}

// entryReadOnly is the ES_READONLY style of a single-line entry field.
const entryReadOnly = 0x20

// readOnly reports whether the entry rejects edits from the host.
func (c *standardControl) readOnly() bool {
    return c.Class == wcEntryField && c.Style & entryReadOnly != 0 ||
        c.Class == wcComboBox && c.comboReadOnly
}

// entryProtection returns the previous read-only state for both PM messages.
// EM_SETREADONLY updates the entry without affecting the combo's list.
func (c *standardControl) entryProtection(msg, value int) int {
    previous := c.readOnly()

    if msg == emSetReadOnly {
        locked := uint16(value) != 0

        if c.Class == wcComboBox {
            c.comboReadOnly = locked
        } else if locked {
            c.Style |= entryReadOnly
        } else {
            c.Style &^= entryReadOnly
        }
    }

    if previous {
        return 1
    }

    return 0
}

// controlMessage processes standard control messages for entry fields,
// buttons, value sets and lists. The second result indicates a handled message.
func (m *Machine) controlMessage(c *standardControl, msg, a, b int) (int, bool) {
    h := c.Handle

    if c.Class == wcButton {
        switch msg {
            case bmSetCheck:
                m.checks[h] = a & 3

                return 1, true // BM_SETCHECK

            case bmQueryCheck:
                return m.checks[h], true // BM_QUERYCHECK
        }
    }

    if c.Class == wcEntryField || c.Class == wcComboBox {
        switch msg {
            case emQuerySel: // EM_QUERYSEL
                return c.rangeMP, true

            case emSetSel: // EM_SETSEL
                c.rangeMP = a

                return 1, true

            case emQueryReadOnly, emSetReadOnly: // EM_QUERYREADONLY, EM_SETREADONLY
                return c.entryProtection(msg, a), true

            case emClear: // EM_CLEAR
                text := []rune(m.titles[h])
                first := min(c.rangeMP & wordMask, len(text))
                last := min(c.rangeMP >> wordBits & wordMask, len(text))

                if last > first {
                    m.titles[h] = string(text[:first]) + string(text[last:])
                    c.rangeMP = first | first << wordBits
                }

                return 1, true

            case emSetTextLimit: // EM_SETTEXTLIMIT
                c.limit = min(a & wordMask, 1024)

                return 1, true
        }
    }

    if c.Class == wcValueSet {
        return c.valueMessage(msg, a, b)
    }

    if c.Class != wcComboBox && c.Class != wcListBox {
        return 0, false
    }

    i := int(int16(a))

    switch msg {
        case lmQueryItemCount:
            return len(c.items), true // LM_QUERYITEMCOUNT

        case lmInsertItem: // LM_INSERTITEM
            if len(c.items) >= 1024 {
                return -1, true
            }

            if i < 0 {
                i = len(c.items)
            }

            if i > len(c.items) {
                return -1, true
            }

            c.items = slices.Insert(c.items, i, m.text(b))
            c.handles = slices.Insert(c.handles, i, 0)

            if c.selection >= i {
                c.selection++
            }

            return i, true

        case lmDeleteItem: // LM_DELETEITEM
            if i < 0 || i >= len(c.items) {
                return -1, true
            }

            c.items = slices.Delete(c.items, i, i + 1)
            c.handles = slices.Delete(c.handles, i, i + 1)

            if c.selection == i {
                c.selection = -1
                m.titles[h] = ""
            } else if c.selection > i {
                c.selection--
            }

            return len(c.items), true

        case lmSelectItem: // LM_SELECTITEM
            old := c.selection

            if b & wordMask == 0 {
                if i < 0 || i == c.selection {
                    c.selection = -1
                    m.titles[h] = ""
                }
            } else if i >= 0 && i < len(c.items) {
                c.selection = i
                m.titles[h] = c.items[i]
            } else {
                return 0, true
            }

            if c.Class == wcListBox && old != c.selection {
                m.post(event{c.owner, wmControl, c.ID & wordMask | lnSelect << wordBits, h})
            }

            return 1, true

        case lmQuerySelection: // LM_QUERYSELECTION
            if i >= c.selection {
                return -1, true
            }

            return c.selection, true

        case lmSetItemText, lmSetItemHandle, lmQueryItemHandle: // LM_SETITEMTEXT and per-item handles
            if i < 0 || i >= len(c.items) {
                return 0, true
            }

            switch msg {
                case lmSetItemText:
                    c.items[i] = m.text(b)

                    if i == c.selection {
                        m.titles[h] = c.items[i]
                    }

                case lmSetItemHandle:
                    c.handles[i] = b

                case lmQueryItemHandle:
                    return c.handles[i], true
            }

            return 1, true

        case lmQueryItemTextLength, lmQueryItemText: // LM_QUERYITEMTEXTLENGTH / LM_QUERYITEMTEXT
            if i < 0 || i >= len(c.items) {
                return -1, true
            }

            if msg == lmQueryItemTextLength {
                return utf8.RuneCountInString(c.items[i]), true
            }

            return m.putText(b, c.items[i], a >> wordBits & wordMask), true

        case lmDeleteAll: // LM_DELETEALL
            c.items = nil
            c.handles = nil
            c.selection = -1
            m.titles[h] = ""

            return 1, true
    }

    return 0, false
}

// formItems resolves the current client rectangle of each visible PM child.
// Control creation order is also the paint order for these non-overlapping forms.
func (m *Machine) formItems() []dialogItem {
    var items []dialogItem

    if len(m.controls) == 0 {
        return nil
    }

    base := m.origin(m.clientHWND)

    for h, c := range m.controls {
        if c.Style & wsVisible == 0 || !m.inFilePane(h) {
            continue
        }

        item := c.dialogItem
        pos, s := m.origin(h), m.sizes[h]
        item.X, item.Y = pos[0] - base[0] + m.origins[m.clientHWND][0], pos[1] - base[1]
        item.W, item.H = s[0], s[1]

        if item.W < 1 || item.H < 1 || item.W > maxSurfaceAxis || item.H > maxSurfaceAxis {
            continue
        }

        if item.Class == wcComboBox {
            line := min(item.H, m.face(h).Metrics().Height() + 2)
            item.Y += item.H - line
            item.H = line
        }

        items = append(items, item)
    }

    slices.SortFunc(items, func(a, b dialogItem) int { return a.Handle - b.Handle })

    return items
}

// drawControls uses the same PM chrome as dialog resource controls. The
// host only supplies text input and list selection on top of these pixels.
func (m *Machine) drawControls(view *BrowserView, width, height int) {
    v := ClientView{Width: width, Height: height, Marks: view.Marks, Runs: view.Runs}

    for _, item := range m.formItems() {
        m.drawItem(&v, item)
        m.addField(&v, item)
    }

    view.Marks, view.Runs = v.Marks, v.Runs
    view.Fields = v.Fields
}

// addField exports the visible entry area and its current protection state.
// The expanded combo list has its own hit target.
func (p *Presentation) addField(v *ClientView, item dialogItem) {
    h := item.Handle
    c := p.controls[h]

    if c == nil {
        return
    }

    if p.Disabled[h] || !isFieldClass(item.Class) {
        return
    }

    f := FieldView{
        ControlBox: ControlBox{
            X:    item.X,
            Y:    v.Height - item.Y - item.H,
            W:    item.W,
            H:    item.H,
            Text: p.titles[h],
        },
        Handle:   h,
        Selected: c.selection,
        Limit:    c.limit,
        ReadOnly: c.readOnly(),
    }

    if f.Limit < 1 {
        f.Limit = 1024
    }

    if item.Class == wcComboBox || item.Class == wcListBox {
        f.List = item.Class == wcListBox
        f.Choices = append([]string{}, c.items...)
    }

    if item.Class == wcComboBox {
        f.H = min(f.H, 22)
        f.Editable = item.Style & (cbsSimple | cbsDropdown) != 0
    }

    v.Fields = append(v.Fields, f)
}

// visibleField rejects input for controls on hidden pages or closed windows.
func (p *Presentation) visibleField(c *standardControl) bool {
    if p.modal != nil && p.modal.frame != 0 {
        h := c.Handle

        for i := 0; i < 64 && h != 0; i++ {
            if h == p.modal.frame {
                return true
            }

            parent := p.parents[h]

            if book := p.books[parent]; book != nil && book.active > 0 &&
                book.pages[book.active - 1].window != h {
                return false
            }

            h = parent
        }

        return false
    }

    if p.inFilePane(c.Handle) || c.owner == p.clientHWND {
        return true
    }

    book := p.books[p.parents[c.owner]]

    return book != nil && book.active > 0 && book.pages[book.active - 1].window == c.owner
}

// SetField commits an entry or list selection and notifies the original owner
// with EN_CHANGE, CBN_EFCHANGE, LN_SELECT or CBN_LBSELECT. An inactive editor
// or a pending change to a protected entry cannot overwrite guest text.
func (m *Machine) SetField(handle int, value string, index int) error {
    c := m.controls[handle]

    if c == nil || !m.visibleField(c) || m.Disabled[handle] || c.Style & wsVisible == 0 {
        return nil
    }

    notification := enChange

    switch {
        case c.Class == wcEntryField ||
            c.Class == wcComboBox && c.Style & (cbsSimple | cbsDropdown) != 0 && index == -1:
            if c.readOnly() {
                return nil
            }

            raw, err := charmap.CodePage850.NewEncoder().String(value)

            if err != nil ||
                len(raw) > 1024 ||
                c.limit > 0 && len(raw) > c.limit ||
                strings.ContainsAny(value, "\x00\r\n") {
                return fmt.Errorf("invalid OS/2 entry field text")
            }

            if value == m.titles[handle] {
                return nil
            }

            m.titles[handle] = value

            if c.Class == wcComboBox {
                c.selection = -1
                notification = cbnEFChange
            }

        case c.Class == wcComboBox || c.Class == wcListBox:
            if index < 0 || index >= len(c.items) || index == c.selection {
                return nil
            }

            notification = cbnLBSelect

            m.controlMessage(c, lmSelectItem, index, 1)

        default:
            return nil
    }

    m.focus = handle

    if c.Class == wcComboBox {
        id := comboListID

        if index < 0 {
            id = comboEditID
        }

        m.focus = m.controlChild(handle, id)
    }

    if c.Class != wcListBox {
        m.post(event{c.owner, wmControl, c.ID & wordMask | notification << wordBits, handle})
    }

    if c.Class == wcComboBox && index >= 0 &&
        c.Style & (cbsDropdown | cbsDropdownList) != 0 && c.Style & cbsCompatible == 0 {
        //CBS_COMPATIBLE suppresses CBN_ENTER on a single list selection
        m.post(event{c.owner, wmControl, c.ID & wordMask | cbnEnter << wordBits, handle})
    }

    return m.Run()
}

// clickControl translates a hit on a standard button or value set into the corresponding
// PM notification. Other hits continue to the guest's client procedure.
func (m *Machine) clickControl(x, y int) (bool, error) {
    y = m.sizes[m.clientHWND][1] - 1 - y

    for _, item := range m.formItems() {
        if item.Class != wcButton && item.Class != wcValueSet ||
            x < item.X ||
            x >= item.X + item.W ||
            y < item.Y ||
            y >= item.Y + item.H {
            continue
        }

        h := item.Handle

        if m.Disabled[h] {
            return true, nil
        }

        c := m.controls[h]

        if c.Class == wcValueSet {
            return true, m.selectCell(c, item, x - item.X, item.Y + item.H - 1 - y)
        }

        if c.Style & buttonKindMask == bsPushButton {
            m.post(event{c.owner, command, c.ID, cmdSrcPushButton})
        } else {
            if c.Style & buttonKindMask == bsAutoCheckbox {
                m.checks[h] ^= 1
            }

            m.post(event{c.owner, wmControl, c.ID & wordMask | bnClicked << wordBits, h})
        }

        return true, m.Run()
    }

    return false, nil
}

// isFieldClass reports whether PM exposes the control as an editable field
// or a list of selectable values in the host adapter.
func isFieldClass(classID int) bool {
    return classID == wcEntryField || classID == wcComboBox || classID == wcListBox
}
