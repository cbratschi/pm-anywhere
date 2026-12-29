package pm

// valueSetDataSize covers the VSCDATA header and the packed row and
// column counts. Both control data pointers and resource offsets use bytes.
const (
    valueSetGridOffset = dwordBytes
    valueSetDataSize   = valueSetGridOffset + dwordBytes
)

// standardControlClass reports which predefined PM classes share control
// state. Frames, menus and guest classes have their own window procedures.
func standardControlClass(class int) bool {
    switch class {
        case wcButton, wcStatic, wcComboBox, wcEntryField, wcListBox, wcMLE,
            wcScrollbar, wcSpinButton, wcContainer, wcSlider, wcValueSet, wcNotebook:
            return true
    }

    return false
}

// registerControl installs class, owner and style before the first guest
// callback. It returns the state for a stock control or an embedded frame
// and nil for other windows. A template, a system dialog and WinCreateWindow
// all use the window handle as the identity because sibling IDs can repeat.
func (p *Presentation) registerControl(item dialogItem, owner int) *standardControl {
    h := item.Handle

    if owner == nullHandle {
        owner = p.parents[h]
    }

    p.owners[h] = owner
    p.systemClasses[h] = item.Class
    p.values[pair{h, qwlStyle}] = item.Style
    p.Disabled[h] = item.Style & wsDisabled != 0

    if item.Class != wcFrame && !standardControlClass(item.Class) {
        return nil
    }

    c := &standardControl{dialogItem: item, owner: owner, selection: litNone}
    p.controls[h] = c

    switch item.Class {
        case wcComboBox:
            if item.simpleCombo() {
                p.controlChild(h, comboEditID)
                p.controlChild(h, comboListID)
            }

        case wcScrollbar:
            p.scrollbars[h] = scrollbar{}

        case wcSpinButton:
            if p.spins == nil {
                p.spins = make(map[int]*spinControl)
            }

            p.spins[h] = &spinControl{}

            //the spin button paints its entry field as part of its own face
            entry := dialogItem{ID: spinEntryID, Handle: p.next(), Class: wcEntryField}
            p.children[pair{h, spinEntryID}] = entry.Handle
            p.parents[entry.Handle] = h

            p.registerControl(entry, h)

        case wcNotebook:
            if p.books == nil {
                p.books = make(map[int]*notebook)
            }

            if p.pages == nil {
                p.pages = make(map[int][]dialogItem)
            }

            p.books[h] = &notebook{handle: h, id: item.ID}
    }

    return c
}

// stockControlMessage dispatches only messages understood by the addressed
// class. A combo's children share the parent's state, but the entry field
// accepts entry messages and the list accepts list messages.
func (m *Machine) stockControlMessage(h, msg, a, b int) (int, bool) {
    target := m.controlTarget(h)
    c := m.controls[target]

    if c == nil {
        return unhandledMessage, false
    }

    if msg == wmPresParamChanged && c.ownerList() {
        m.measureListItem(c, litNone)

        return unhandledMessage, true
    }

    if book := m.books[h]; book != nil {
        if msg == size {
            m.resizeNotebook(book)

            return unhandledMessage, true
        }

        if msg == wmChar && m.bookCharacter(book, a, b) {
            return pmTrue, true
        }
    }

    if msg == wmChar && m.systemClasses[h] == wcEntryField {
        return m.entryCharacter(h, a, b), true
    }

    if msg == wmSetFocus {
        m.notifyControlFocus(h, b & wordMask != pmFalse)

        return unhandledMessage, true
    }

    if h != target {
        switch m.systemClasses[h] {
            case wcEntryField:
                if msg < emQuerySel || msg > emSetInsertMode {
                    return unhandledMessage, false
                }

            case wcListBox:
                if (msg < lmQueryItemCount || msg > lmInsertMultItems) && msg != lmSetItemWidth {
                    return unhandledMessage, false
                }

            default:
                return unhandledMessage, false
        }
    }

    return m.controlMessage(c, msg, a, b)
}
