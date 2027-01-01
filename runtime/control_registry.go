package pm

// valueSetDataSize covers the VSCDATA header and the packed row and
// column counts. Both control data pointers and resource offsets use bytes.
const (
    valueSetGridOffset = dwordBytes
    valueSetDataSize   = valueSetGridOffset + dwordBytes
)

// controlProcedures holds a stable, callable PM procedure per control
// class. A superclass client obtains this address through WinQueryClassInfo
// before creating any windows of its own.
var controlProcedures map[int]*flatExport

// init keeps delegated procedures distinct even when their normal messages
// use the same default handler. The WM_CREATE handler needs the class.
func init() {
    controlProcedures = map[int]*flatExport{
        wcButton:     controlProcedure(wcButton, "BUTTON", "Button", (*Machine).winDefWindowProc),
        wcComboBox:   controlProcedure(wcComboBox, "COMBOBOX", "ComboBox", (*Machine).winDefWindowProc),
        wcStatic:     staticWindowProc,
        wcEntryField: entryWindowProc,
        wcListBox:    listWindowProc,
        wcScrollbar:  controlProcedure(wcScrollbar, "SCROLLBAR", "Scrollbar", (*Machine).winDefWindowProc),
        wcMLE:        controlProcedure(wcMLE, "MLE", "MLE", (*Machine).winDefWindowProc),
        wcSpinButton: controlProcedure(wcSpinButton, "SPINBUTTON", "SpinButton", (*Machine).winDefWindowProc),
        wcContainer:  controlProcedure(wcContainer, "CONTAINER", "Container", (*Machine).winDefWindowProc),
        wcSlider:     controlProcedure(wcSlider, "SLIDER", "Slider", (*Machine).winDefWindowProc),
        wcValueSet:   controlProcedure(wcValueSet, "VALUESET", "ValueSet", (*Machine).winDefWindowProc),
        wcNotebook:   controlProcedure(wcNotebook, "NOTEBOOK", "Notebook", (*Machine).winDefWindowProc),
    }
}

// controlProcedure creates the callable base procedure of a standard class.
// A private class delegates WM_CREATE explicitly. Register its stock state
// once while preserving the private class, window words and override.
func controlProcedure(class int, symbol, name string, dispatch importHandler) *flatExport {
    return &flatExport{
        key:  "PMWIN.WC_" + symbol,
        name: name + "WndProc",
        call: func(m *Machine, p params) int {
            hwnd := p[0]

            if p[1] == create && m.controls[hwnd] == nil &&
                m.fields[hwnd].class != "" && m.liveWindow(hwnd) {
                m.initializeControl(hwnd, class, m.owners[hwnd], p[2])
            }

            return dispatch(m, p)
        },
    }
}

// standardControlClass reports which predefined PM classes share control
// state. Frames, menus and guest classes have their own window procedures.
func standardControlClass(class int) bool {
    return controlProcedures[class] != nil
}

// initializeControl installs the initial state and control data for a
// WinCreateWindow request or an explicitly delegated WM_CREATE.
func (m *Machine) initializeControl(handle, classID, owner, data int) {
    item := dialogItem{
        ID:     m.windowID(handle),
        Handle: handle,
        Class:  classID,
        Style:  m.values[pair{handle, qwlStyle}],
        X:      m.origins[handle][0],
        Y:      m.origins[handle][1],
        W:      m.sizes[handle][0],
        H:      m.sizes[handle][1],
    }

    c := m.registerControl(item, owner)

    //a scrollbar subclass can paint its entire track before accepting any input
    if classID == wcScrollbar && !m.hiddenWindow(handle) &&
        m.parents[handle] != hwndObject && !m.clientRect(handle).Empty() {
        m.post(event{handle, paint})
    }

    if classID == wcListBox {
        m.measureListItem(c, litNone)
    }

    if classID == wcButton {
        m.loadButtonBitmap(handle, m.Image)
    }

    if classID == wcEntryField && data != nullPointer &&
        int(le.Uint16(m.read(data, wordBytes))) >= entryDataBytes {
        c.initEntry(m.read(data, entryDataBytes))
    }

    if classID == wcSlider && data != nullPointer && m.word(data) >= sliderDataSize {
        m.readSliderData(handle, data)
    }

    if classID == wcValueSet && data != nullPointer && m.word(data) & wordMask >= valueSetDataSize {
        c.initCells(m.word(data + valueSetGridOffset))
    }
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
