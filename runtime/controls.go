package pm

import (
    "fmt"
    "image"
    "slices"
    "strings"
    "unicode/utf8"

    "golang.org/x/text/encoding/charmap"
)

// standardControl retains PM class state for template, system and dynamic
// controls. The live window tree tracks positions after creation.
type standardControl struct {
    dialogItem
    bitmapSource  *Image         // Module that supplied the button template or dynamic window.
    frame         *childFrame    // Standard frame hosted inside a guest client.
    highlighted   bool           // BM_SETHILITE can change the appearance without pointer capture.
    owner         int            // PM window that receives notifications.
    selection     int            // Zero-based item index, or -1 for no selection.
    list          *listSelection // Multiple-selection state, allocated on first use.
    port          listViewport   // Visible list origin and item dimensions.
    rangeMP       int            // Packed entry-field selection returned by EM_QUERYSEL.
    selectSerial  uint32         // EM_SETSEL can reassert the same bounds over a live host draft.
    firstChar     int            // First visible CP850 character of an entry or editable combo.
    limit         int            // CP850 byte limit, or zero for the default.
    comboReadOnly bool           // The combo's entry has its own style, separate from CBS flags.
    items         []string
    handles       []int // Application-defined data for each list item.
    rows, columns int   // Value set dimensions from VSCDATA.
    cells         []int // Guest color indices in row-major order.
}

// FieldView describes an entry, list or combo box in top-left client coordinates.
// A non-nil Choices slice identifies a combo or list box, even if empty.
type FieldView struct {
    ControlBox
    Clips          []image.Rectangle // Visible client areas in top-left PM pels. Nil exposes the entire field.
    Handle         int
    Limit          int   // Maximum single-byte character count, excluding the terminator.
    Selected       int   // Zero-based choice index, or -1 for no selection.
    SelectedRows   []int // Sorted row indices. Non-nil only for LS_MULTIPLESEL.
    CursorRow      int   // LIT_CURSOR for a multiple-selection list box.
    Choices        []string
    List           bool          // Show all visible rows instead of a combo box.
    RowHeight      int           // Logical pels per text row in a list or expanded combo.
    ListAreas      *ListAreas    // Permanent list interior and bar, including a CBS_SIMPLE child.
    ListTop        int           // First visible list item, independent of the selection.
    ListDisabled   bool          // Paint the list even when WS_DISABLED prevents input.
    Editable       bool          // CBS_SIMPLE or CBS_DROPDOWN has an entry alongside the list.
    ReadOnly       bool          // Allow selection and copying while rejecting typed changes.
    Multiline      bool          // WC_MLE uses line feeds on the host and CRLF in the guest.
    Anchor, Cursor int           // Host character offsets. A WC_MLE line ending counts as one LF.
    SelectSerial   uint32        // Guest selection request, independent of host edits.
    Wrap           bool          // WC_MLE uses word wrapping when MLS_WORDWRAP is set.
    Viewport       *TextViewport // WC_MLE editor bounds and origin when PM owns a scrollbar.
    InPlace        bool          // The parent hosts a temporary editor for a guest-drawn item.
}

// lsOwnerDraw and lsNoAdjustPos preserve the supplied list box height.
// The owner can supply nonuniform rows. LS_NOADJUSTPOS allows a partial row.
const (
    lsOwnerDraw   = 0x0002 // LS_OWNERDRAW
    lsNoAdjustPos = 0x0004 // LS_NOADJUSTPOS
)

// listBoxHeight rounds a text list down to whole font cells inside the
// two PM borders. Keep the lower-left origin and preserve a hidden or tiny
// control until the application gives it room for a complete item.
func (p *Presentation) listBoxHeight(h, style, requested int) int {
    if style & (lsNoAdjustPos | lsOwnerDraw) != 0 {
        return requested
    }

    row := p.listCellHeight(h, p.controls[h])
    inner := listInterior(requested, style & lsHorzScroll != 0)

    if row <= 0 || inner < row {
        return requested
    }

    return requested - inner % row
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

    if c.simpleCombo() {
        //the entry and list stay visible independently of WS_DISABLED
        p.values[pair{handle, qwlStyle}] = wsVisible
    }

    if id == comboListID {
        p.systemClasses[handle] = wcListBox
    } else {
        p.systemClasses[handle] = wcEntryField
    }

    p.layoutCombo(parent)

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

// visibleClientChild follows the live parent chain up to the active client.
// Detached windows and controls below hidden or destroyed parents cannot
// receive input. The active notebook owns the controls on its current page.
func (p *Presentation) visibleClientChild(h int) bool {
    return p.visibleBelow(h, p.clientHWND)
}

// visibleBelow follows visible ancestry up to a specified parent surface.
// The root can be the client or another control in the same PM frame.
func (p *Presentation) visibleBelow(h, root int) bool {
    for range maxWindowDepth {
        if h == nullHandle || p.destroying[h] {
            return false
        }

        if h == root {
            return true
        }

        if p.hiddenWindow(h) {
            return false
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

// Single-line entry-field styles in PMWIN.H. Left alignment has no bits set.
const (
    entryCenter     = 0x01 // ES_CENTER
    entryRight      = 0x02 // ES_RIGHT
    entryAlignment  = entryCenter | entryRight
    entryAutoScroll = 0x04 // ES_AUTOSCROLL
    entryMargin     = 0x08 // ES_MARGIN
    entryReadOnly   = 0x20 // ES_READONLY
)

// entryStart is the initial EM_QUERYFIRSTCHAR offset, also valid for empty text.
const entryStart = 0

// setFirstChar positions an entry at the requested zero-based SHORT offset.
// Editable combos have a scrolling entry. CBS_* bits on the combo itself
// must not be interpreted as ES_* bits on its child.
func (m *Machine) setFirstChar(c *standardControl, offset int) int {
    notification := enScroll

    if c.Class == wcComboBox {
        if c.Style & (cbsSimple | cbsDropdown) == 0 {
            return pmFalse
        }

        notification = cbnEFScroll
    } else if c.Style & (entryAutoScroll | entryAlignment) != entryAutoScroll {
        return pmFalse
    }

    if offset < entryStart || offset != entryStart && offset >= utf8.RuneCountInString(m.titles[c.Handle]) {
        return pmFalse
    }

    if offset != c.firstChar {
        c.firstChar = offset

        if c.owner != nullHandle {
            m.send(c.owner, wmControl, c.ID & wordMask | notification << wordBits, c.Handle)
        }
    }

    return pmTrue
}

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
            case bmClick:
                m.clickDialogButton(c.dialogItem)

                return unhandledMessage, true // BM_CLICK reserves its return value.

            case bmQueryCheckIndex:
                return m.checkedRadioIndex(c.dialogItem), true

            case bmQueryHilite:
                return guestBool(c.Style & buttonKindMask == bsPushButton && m.buttonHighlighted(h)), true

            case bmSetCheck, bmSetDefault, bmSetHilite:
                return m.setButtonState(c, msg, a & wordMask), true

            case bmQueryCheck:
                if c.pushButton() {
                    return unchecked, true
                }

                return m.checks[h], true
        }
    }

    if c.simpleCombo() {
        switch msg {
            case cbmIsListShowing:
                list := m.children[pair{h, comboListID}]

                return guestBool(m.fieldControl(list) == c && m.visibleClientChild(list)), true

            case cbmShowList:
                //PM Reference, CBM_SHOWLIST has no effect on CBS_SIMPLE
                return pmFalse, true
        }
    }

    if c.Class == wcEntryField {
        switch msg {
            case wmSetWindowParams:
                return m.setEntryParams(c, a), true

            case emPaste:
                return m.pasteEntry(c), true
        }
    }

    if c.Class == wcEntryField || c.Class == wcComboBox {
        switch msg {
            case emQuerySel: // EM_QUERYSEL
                return c.rangeMP, true

            case emSetSel: // EM_SETSEL
                c.setEntrySelection(m.titles[h], a)

                return pmTrue, true

            case emQueryReadOnly, emSetReadOnly: // EM_QUERYREADONLY, EM_SETREADONLY
                return c.entryProtection(msg, a), true

            case emQueryFirstChar:
                return c.firstChar, true

            case emSetFirstChar:
                return m.setFirstChar(c, int(int16(a))), true

            case emSetInsertMode:
                return m.setInsertMode(uint16(a) != pmFalse), true

            case emClear: // EM_CLEAR
                text := []rune(m.titles[h])
                first := min(c.rangeMP & wordMask, len(text))
                last := min(c.rangeMP >> wordBits & wordMask, len(text))

                if last > first {
                    m.titles[h] = string(text[:first]) + string(text[last:])
                    c.rangeMP = first | first << wordBits
                    c.firstChar = min(c.firstChar, first)

                    if c.Class == wcEntryField {
                        m.notifyEntry(c, enChange)
                    }
                }

                return 1, true

            case emSetTextLimit: // EM_SETTEXTLIMIT
                c.limit = a & wordMask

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

        case lmSetTopIndex:
            return c.setListTop(i), true

        case lmQueryTopIndex:
            return c.topIndex(), true

        case lmSetItemHeight, lmSetItemWidth:
            return c.setListExtent(msg, a), true

        case lmInsertItem: // LM_INSERTITEM
            return m.insertListItem(c, i, b), true

        case lmInsertMultItems:
            return m.insertListBatch(c, a, b), true

        case lmDeleteItem: // LM_DELETEITEM
            if i < 0 || i >= len(c.items) {
                return -1, true
            }

            c.items = slices.Delete(c.items, i, i + 1)
            c.handles = slices.Delete(c.handles, i, i + 1)

            selected := c.selection

            c.moveListRows(i, true)
            m.measureListItem(c, i)

            if m.controls[c.Handle] == c && selected == i {
                m.listTitle(c)
            }

            return len(c.items), true

        case lmSelectItem: // LM_SELECTITEM
            return m.selectListItem(c, i, b & wordMask != pmFalse), true

        case lmQuerySelection: // LM_QUERYSELECTION
            return c.selectedAfter(i), true

        case lmSetItemText, lmSetItemHandle, lmQueryItemHandle: // LM_SETITEMTEXT and per-item handles
            if i < 0 || i >= len(c.items) {
                return 0, true
            }

            switch msg {
                case lmSetItemText:
                    text, ok := m.pmStringAt(b, m.queueEncoding())

                    if !ok {
                        return pmFalse, true
                    }

                    c.items[i] = text
                    c.port.page = nil

                    if i == c.selection {
                        m.listTitle(c)
                    }

                case lmSetItemHandle:
                    c.handles[i] = b
                    c.port.page = nil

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

            return m.putQueueText(b, c.items[i], int(int16(a >> wordBits))), true

        case lmSearchString:
            //PM requires LSS_CASESENSITIVE and leaves its omission unspecified
            if a & lssCaseSensitive != 0 {
                return m.searchList(c, a, b), true
            }

        case lmDeleteAll: // LM_DELETEALL
            c.items = nil
            c.handles = nil
            c.selection = litNone
            c.list = nil
            c.port.top, c.port.left = 0, 0
            c.port.page = nil

            m.listTitle(c)

            return 1, true
    }

    return 0, false
}

// clientItems supplies one control list to painting, capture and dispatch.
// A resource template retains its attributes and notebook page order. A
// program-built client uses its live hierarchy regardless of frame border.
func (m *Presentation) clientItems() []dialogItem {
    if len(m.dialogItems) == 0 {
        return m.formItems()
    }

    if !m.templateWindow {
        return m.dialogItems
    }

    //a template can create additional controls after WM_INITDLG, including
    //scrollbars inside a registered child. Keep resource order for tab stops.
    existing := make(map[int]bool, len(m.dialogItems))

    for _, item := range m.dialogItems {
        existing[item.Handle] = true
    }

    items := slices.Clip(m.dialogItems)

    for _, item := range m.formItems() {
        if !existing[item.Handle] {
            items = append(items, item)
        }
    }

    return items
}

// formItems resolves the current client rectangle of each visible PM child.
// Each embedded frame and its controls move together in the sibling order.
// Notebook pages contribute their children only through bookLayout, which
// selects the current page and translates its coordinates.
func (m *Presentation) formItems() []dialogItem {
    if m.manualFrame && m.modal == nil && m.children[pair{m.frameHWND, fidClient}] == nullHandle {
        return m.surfaceItems(m.frameHWND, 0)
    }

    return m.surfaceItems(m.clientHWND, m.clientInset())
}

// surfaceItems resolves control positions relative to root. The left inset
// includes sibling windows in the client's host surface. Both drawing and
// input use these rectangles, including the collapsed height of a combo.
func (m *Presentation) surfaceItems(root, left int) []dialogItem {
    var items []dialogItem
    var frames bool

    if len(m.controls) == 0 {
        return nil
    }

    var pageItems map[int]bool

    if len(m.pages) != 0 {
        pageItems = make(map[int]bool)

        for page, children := range m.pages {
            pageItems[page] = true

            for _, child := range children {
                pageItems[child.Handle] = true
            }
        }
    }

    base := m.origin(root)

    for h, c := range m.controls {
        if c.Style & wsVisible == 0 || pageItems[h] || !m.visibleBelow(h, root) ||
            m.controlTarget(h) != h {
            continue
        }

        item := c.dialogItem
        pos, s := m.origin(h), m.sizes[h]
        item.X, item.Y = pos[0] - base[0] + left, pos[1] - base[1]
        item.W, item.H = s[0], s[1]

        if item.W < 1 || item.H < 1 || item.W > maxSurfaceAxis || item.H > maxSurfaceAxis {
            continue
        }

        if item.Class == wcComboBox && !item.simpleCombo() {
            line := m.comboHeight(h, item.H)
            item.Y += item.H - line
            item.H = line
        }

        frames = frames || c.frame != nil
        items = append(items, item)
    }

    if frames {
        slices.SortFunc(items, m.compareFrameItems)
    } else {
        slices.SortFunc(items, func(a, b dialogItem) int { return a.Handle - b.Handle })
    }

    return items
}

// addField exports the visible entry area and its current protection state.
// A CBS_SIMPLE list is a separate field below the full-width editor. A
// zero-sized editor stays dormant until the owner positions it for a rename.
func (p *Presentation) addField(v *ClientView, item dialogItem) {
    h := item.Handle
    c := p.controls[h]

    if c == nil || item.W <= 0 || item.H <= 0 {
        return
    }

    if !isFieldClass(item.Class) && item.Class != wcMLE ||
        p.windowDisabled(h) && item.Class != wcListBox && !item.simpleCombo() {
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
        Limit:    c.entryLimit(),
        ReadOnly: c.readOnly(),
    }

    if item.Class == wcEntryField || item.Class == wcComboBox {
        f.Anchor, f.Cursor = c.entrySelection(f.Text)
        f.SelectSerial = c.selectSerial
    }

    if item.Class == wcMLE {
        f.Multiline = true
        f.Wrap = item.Style & mlsWordWrap != 0
        f.InPlace = p.inlineEditor(h)
        f.Limit = defaultMLELimit
        f.ReadOnly = item.Style & mlsReadOnly != 0

        if entry := p.entries[h]; entry != nil {
            f.ReadOnly, f.Limit = entry.readonly, entry.limit
            f.Text = strings.ReplaceAll(decode([]byte(entry.text)), "\r\n", "\n")
            f.Anchor, f.Cursor = entry.hostOffset(entry.start), entry.hostOffset(entry.end)

            if !f.InPlace && item.Style & mlsScrollbars != 0 && entry.rows != nil {
                page := entry.rows.page
                f.Viewport = &page
            }
        }

        //retain the guest's visible offset and formatted layout in a read-only MLE
        if f.ReadOnly {
            return
        }
    }

    if item.simpleCombo() {
        f.H = p.comboHeight(h, item.H)
        f.Editable = true

        if p.editableComboChild(h) {
            v.Fields = append(v.Fields, f)
        }

        list := p.children[pair{h, comboListID}]

        if item.H <= f.H || p.fieldControl(list) != c {
            return
        }

        f = FieldView{
            ControlBox: ControlBox{
                X: item.X + p.origins[list][0],
                Y: f.Y + f.H,
                W: p.sizes[list][0],
                H: item.H - f.H,
            },
            Handle:   list,
            Selected: c.selection,
        }
    }

    if item.Class == wcComboBox || item.Class == wcListBox {
        f.List = item.Class == wcListBox || item.simpleCombo()
        f.Choices = append([]string{}, c.items...)
        f.RowHeight = p.listCellHeight(f.Handle, c)
        f.ListTop = max(0, c.topIndex())

        if f.List {
            f.ListDisabled = p.windowDisabled(f.Handle)
            f.H -= c.listBarHeight(f.H)
            areas := listAreas(f.ControlBox)
            areas.Horizontal = c.horizontalList()

            if areas.Rows.W == 0 || areas.Rows.H == 0 {
                return
            }

            f.ListAreas = &areas
        }

        if c.multipleList() {
            state := c.listState()
            f.SelectedRows = append([]int{}, state.rows...)
            f.CursorRow = state.cursor
        }
    }

    if item.Class == wcComboBox && !f.List {
        f.H = p.comboHeight(h, f.H)
        f.Editable = item.Style & (cbsSimple | cbsDropdown) != 0
    }

    v.Fields = append(v.Fields, f)
}

// visibleField accepts active client or frame controls and rejects input
// for controls on hidden pages or behind a modal dialog.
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

    if p.visibleClientChild(c.Handle) {
        return true
    }

    if p.modal == nil {
        if _, bar := p.toolbarPosition(c.Handle); bar != nullHandle {
            return true
        }
    }

    book := p.books[p.parents[c.owner]]

    return book != nil && book.active > 0 && book.pages[book.active - 1].window == c.owner
}

// inlineEditor recognizes a subclassed MLE over a custom pane. The pane's
// owner receives notifications while the pane remains the editor's parent.
func (p *Presentation) inlineEditor(h int) bool {
    if p.modal == nil || p.modal.frame == nullHandle || p.focus != h ||
        p.procs[h] == nullPointer || p.owners[h] == nullHandle || p.owners[h] == p.parents[h] {
        return false
    }

    editor, visible := p.activeDialogItem(h)
    parent, found := p.activeDialogItem(p.parents[h])

    return visible && editor.Class == wcMLE && editor.Style & (wsVisible | mlsReadOnly) == wsVisible &&
        found && p.paintsSurface(parent) && !p.windowDisabled(h)
}

// FinishEdit delivers Enter or Escape to the active in-place editor. A delayed
// notification for a dismissed field must never close the surrounding dialog.
// It returns errors from committing the text or running the guest.
func (m *Machine) FinishEdit(handle int, value string, commit bool) error {
    if !m.inlineEditor(handle) {
        return nil
    }

    if !commit {
        return m.Key(noCharacter, vkEsc, noModifiers)
    }

    if err := m.SetField(handle, value, litNone); err != nil {
        return err
    }

    if !m.inlineEditor(handle) {
        return nil
    }

    return m.Key(noCharacter, vkEnter, noModifiers)
}

// FocusField transfers focus to a live host-backed editor without changing
// the text or selection. It reports whether the guest ran and returns any
// guest error. A queued event for a former dialog or notebook page is inert.
func (m *Machine) FocusField(handle int) (bool, error) {
    c := m.fieldControl(handle)

    if c == nil || !isFieldClass(c.Class) && c.Class != wcMLE ||
        m.windows.inputDisabled || m.windowDisabled(handle) || c.Style & wsVisible == 0 ||
        !m.visibleField(c) || m.fieldFocus() == handle ||
        c.simpleCombo() && c.Handle == handle && !m.editableComboChild(handle) {
        return false, nil
    }

    if frame := m.containingFrame(handle); frame != nullHandle && m.containingFrame(m.focus) != frame {
        m.activateChildFrame(frame)
    }

    m.inputFocus = handle

    if c.Class == wcComboBox && c.Handle == handle && c.Style & (cbsSimple | cbsDropdown) != 0 {
        m.inputFocus = m.controlChild(handle, comboEditID)
    }

    return true, m.Run()
}

// SetField commits text or a list selection and notifies the original owner
// with EN_CHANGE, MLN_CHANGE, CBN_EFCHANGE, LN_SELECT or CBN_LBSELECT.
// Multiline entries store CP850 text with CRLF line endings. An inactive
// editor or pending change to a protected entry cannot overwrite guest text.
func (m *Machine) SetField(handle int, value string, index int) error {
    return m.setField(handle, value, index, nil)
}

// SetEditor commits the current draft and selection without requesting
// focus. An old editor can finish after the next control has taken focus.
// Host offsets count characters. WC_ENTRYFIELD reports ordered CP850 byte
// offsets in EM_QUERYSEL. WC_MLE keeps the direction and counts guest CRLF.
// Invalid drafts leave the previous text and selection intact.
func (m *Machine) SetEditor(handle int, value string, anchor, cursor int) error {
    if m.systemClasses[handle] == wcMLE {
        return m.setMultiline(handle, value, anchor, cursor, false)
    }

    return m.setField(handle, value, litNone, &EditorDraft{Anchor: anchor, Cursor: cursor})
}

// setField accepts the current selection when the host still owns the
// insertion point. A selection-only update never posts EN_CHANGE.
func (m *Machine) setField(handle int, value string, index int, draft *EditorDraft) error {
    c := m.fieldControl(handle)

    if c == nil || !m.visibleField(c) || m.windowDisabled(handle) || c.Style & wsVisible == 0 ||
        c.Handle != handle && index < 0 ||
        c.simpleCombo() && index < 0 && !m.editableComboChild(c.Handle) {
        return nil
    }

    handle = c.Handle

    if c.Class == wcMLE {
        return m.SetMultiline(handle, value, mleTextEnd, mleTextEnd)
    }

    notification := enChange

    switch {
        case c.Class == wcEntryField ||
            c.Class == wcComboBox && c.Style & (cbsSimple | cbsDropdown) != 0 && index == -1:
            previous := m.titles[handle]

            if c.readOnly() && previous != value || draft == nil && previous == value {
                return nil
            }

            edit, err := m.validateEntryEdit(value, draft, c.rangeMP)

            if err != nil {
                return err
            }

            if c.entryExceeds(previous, value, entryUserEdit) {
                if c.Class == wcEntryField && m.hasEntryOwner(c) {
                    return m.runEntryEdit(c, nil, edit, draft == nil)
                }

                return ErrEntryOverflow
            }

            c.rangeMP = edit.selection

            if previous == value {
                return nil
            }

            m.titles[handle] = value
            c.firstChar = min(c.firstChar, max(entryStart, utf8.RuneCountInString(value) - 1))

            if c.Class == wcComboBox {
                c.selection = -1
                notification = cbnEFChange
            }

        case c.Class == wcComboBox || c.Class == wcListBox:
            if c.multipleList() {
                return m.SelectListRow(handle, index, noVirtualKey, noModifiers)
            }

            if index < 0 || index >= len(c.items) || index == c.selection {
                return nil
            }

            notification = cbnLBSelect

            m.controlMessage(c, lmSelectItem, index, 1)

        default:
            return nil
    }

    if draft == nil {
        m.inputFocus = handle

        if c.Class == wcComboBox {
            id := comboListID

            if index < 0 {
                id = comboEditID
            }

            m.inputFocus = m.controlChild(handle, id)
        }
    }

    if c.Class != wcListBox {
        m.postControl(event{c.owner, wmControl, c.ID & wordMask | notification << wordBits, handle})
    }

    if c.Class == wcComboBox && index >= 0 &&
        c.Style & (cbsDropdown | cbsDropdownList) != 0 && c.Style & cbsCompatible == 0 {
        //CBS_COMPATIBLE suppresses CBN_ENTER on a single list selection
        m.postControl(event{c.owner, wmControl, c.ID & wordMask | cbnEnter << wordBits, handle})
    }

    return m.Run()
}

// mleTextEnd requests the default insertion point after a whole-field edit.
const mleTextEnd = -1

// hostOffset converts a guest CP850 insertion point to the character offset
// used by both editors. Each CRLF occupies one host character.
func (e *multiline) hostOffset(pos int) int {
    return pos - strings.Count(e.text[:pos], "\r\n")
}

// SetMultiline commits a WC_MLE value and its directional selection. The
// host supplies offsets in characters with one LF per line break. PM stores
// CP850 byte positions with two bytes per CRLF. Invalid text or offsets
// leave the previous document intact. Guest notification errors propagate.
func (m *Machine) SetMultiline(handle int, value string, anchor, cursor int) error {
    return m.setMultiline(handle, value, anchor, cursor, true)
}

// setMultiline stores the full guest document. A direct editing command
// activates the control. Synchronizing a live widget leaves focus to PM.
func (m *Machine) setMultiline(handle int, value string, anchor, cursor int, activate bool) error {
    c := m.controls[handle]

    if c == nil || c.Class != wcMLE || !m.visibleField(c) || m.windowDisabled(handle) || c.Style & wsVisible == 0 {
        return nil
    }

    entry := m.multilineEntry(handle)

    if entry.readonly {
        return nil
    }

    text, err := charmap.CodePage850.NewEncoder().String(strings.ReplaceAll(value, "\r\n", "\n"))

    if err != nil || len(text) + strings.Count(text, "\n") > entry.limit || strings.IndexByte(text, '\x00') >= 0 {
        return fmt.Errorf("invalid OS/2 multiline text")
    }

    encoded := strings.ReplaceAll(text, "\n", "\r\n")

    if anchor == mleTextEnd && cursor == mleTextEnd {
        if encoded == entry.text {
            return nil
        }

        anchor, cursor = len(text), len(text)
    }

    if min(anchor, cursor) < 0 || max(anchor, cursor) > len(text) {
        return fmt.Errorf("invalid OS/2 multiline selection")
    }

    anchor += strings.Count(text[:anchor], "\n")
    cursor += strings.Count(text[:cursor], "\n")
    selection := entry.start != anchor || entry.end != cursor
    changed := encoded != entry.text

    if !changed && !selection && (!activate || m.focus == handle) {
        return nil
    }

    if activate {
        if frame := m.containingFrame(handle); frame != nullHandle && m.containingFrame(m.focus) != frame {
            m.activateChildFrame(frame)
        }

        m.inputFocus = handle
    }

    if changed {
        m.replaceMultiline(handle, entry, 0, len(entry.text), encoded)
    }

    entry.start, entry.end = anchor, cursor

    if selection {
        entry.reveal = true
    }

    if selection && m.procs[handle] != nullPointer {
        m.post(event{handle, wmBeginSelect})
        m.post(event{handle, wmEndSelect})
    }

    return m.Run()
}

// pushNotification identifies a push button by its own QWS_ID and owner.
// In MPARAM2 the low word specifies CMDSRC_PUSHBUTTON and the high word
// indicates a pointer action. Keyboard and BM_CLICK activations clear it.
func (p *Presentation) pushNotification(item dialogItem, pointer bool) event {
    owner := p.controlOwner(item.Handle)

    msg, source := command, cmdSrcPushButton

    if item.Style & bsHelp != 0 {
        msg = wmHelp
    } else if item.Style & bsSysCommand != 0 {
        msg = wmSysCommand
    }

    if pointer {
        source |= pmTrue << wordBits
    }

    return event{owner, msg, item.ID & wordMask, source}
}

// clickDialogButton delivers BM_CLICK synchronously, including during
// WM_INITDLG when the dialog is not yet visible or accepting pointer input.
func (m *Machine) clickDialogButton(item dialogItem) {
    if m.windowDisabled(item.Handle) {
        return
    }

    var notification event

    if item.pushButton() {
        notification = m.pushNotification(item, false)
    } else {
        notification = m.choiceNotification(item)
    }

    if notification[0] != nullHandle {
        m.send(notification[0], notification[1], notification[2], notification[3])
    }
}

// setButtonCheck applies BM_SETCHECK and returns the previous check state.
// A radio button owns WS_TABSTOP while checked. The caller selects which
// siblings to clear only when activating an automatic radio button.
func (p *Presentation) setButtonCheck(item dialogItem, state int) int {
    h := item.Handle
    previous := p.checks[h]

    switch item.Style & buttonKindMask {
        case bsRadioButton, bsAutoRadioButton:
            if state > checked {
                return previous
            }

            var tab int

            if state == checked {
                tab = wsTabStop
            }

            if item.Style & wsTabStop != tab {
                p.setWindowStyle(h, tab, wsTabStop)
            }

        case bsCheckbox, bsAutoCheckbox:
            if state > checked {
                return previous
            }

        case bs3State, bsAuto3State, bsUserButton:
            if state > mixed {
                return previous
            }

        default:
            return unchecked
    }

    p.checks[h] = state

    return previous
}

// choiceNotification applies automatic button styles before constructing
// WM_CONTROL. BM_CLICK sends it synchronously. Host input queues it for the
// owning PM thread to process with the regular input execution budget.
func (p *Presentation) choiceNotification(item dialogItem) event {
    h := item.Handle
    owner := p.controlOwner(h)

    switch item.Style & buttonKindMask {
        case bsAutoCheckbox:
            p.checks[h] ^= checked

        case bsAuto3State:
            p.checks[h] = (p.checks[h] + 1) % (mixed + 1)

        case bsAutoRadioButton:
            for _, sibling := range p.radioGroup(h) {
                p.setButtonCheck(p.controls[sibling].dialogItem, guestBool(sibling == h))
            }
    }

    return event{owner, wmControl, item.ID & wordMask | bnClicked << wordBits, h}
}

// isFieldClass reports whether PM exposes the control as an editable field
// or a list of selectable values in the host adapter.
func isFieldClass(classID int) bool {
    return classID == wcEntryField || classID == wcComboBox || classID == wcListBox
}
