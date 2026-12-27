package pm

import (
    "image"
    "strconv"
)

// dialogItem is one child from a PM DLGTEMPLATE. X and Y use PM's
// lower-left origin. Widths and heights are converted from dialog units.
// A static icon retains its RT_POINTER image separately from text captions.
type dialogItem struct {
    ID, Handle, Class, Style int
    X, Y, W, H               int
    icon                     *image.RGBA // Decoded RT_POINTER for an SS_ICON template item.
}

// FixedDialog reports whether a dialog template owns the client geometry.
// This also applies to modeless dialogs used as application main windows.
func (p *Presentation) FixedDialog() bool {
    return len(p.dialogItems) != 0
}

// setDialogSize updates the client and any frame owned by its template.
// A program-built dialog shares the document's frame table while WinProcessDlg runs.
func (p *Presentation) setDialogSize(size pair) {
    p.sizes[p.clientHWND] = size

    if p.modal == nil || p.modal.frame == 0 {
        p.sizes[p.frameHWND] = size
    }
}

// loadDialog creates a top-level dialog or a child page. All controls are
// addressable through WinWindowFromID before WM_INITDLG runs.
func (m *Machine) loadDialog(p params) int {
    b := m.Image.Resource(rtDialog, p[4])

    if len(b) < 14 {
        return 0
    }

    check(int(le.Uint16(b)) >= 14 && int(le.Uint16(b)) <= len(b), "invalid dialog length")

    b = b[:int(le.Uint16(b))]
    r := reader{b, int(le.Uint16(b[6:]))}

    var root int

    if m.books[p[0]] != nil || (p[0] == m.clientHWND && len(m.books) > 0) {
        root = m.next()
        m.parents[root] = p[0]
    } else {
        if m.procs[m.clientHWND] != 0 || m.workerID != 0 {
            m.pushFrame()
        }

        root = m.clientHWND
        m.parents = map[int]int{m.frameHWND: p[0], root: m.frameHWND}
        m.spins = make(map[int]*spinControl)
        m.books = make(map[int]*notebook)
        m.pages = make(map[int][]dialogItem)
        m.ResourceID = p[4]
        m.accels[m.frameHWND] = m.resourceAccelerator(p[4], true)
    }

    m.procs[root] = p[2]
    count := 1

    var items []dialogItem

    for i := 0; i < count; i++ {
        r.u16()

        children := r.u16()
        n, class := r.u16(), r.u16()
        length, off := r.u16(), r.u16()
        style := r.u32()
        x, y := int(int16(r.u16())) * 2, int(int16(r.u16())) * 2
        w, h := r.u16() * 2, r.u16() * 2
        id := r.u16()

        r.u16()

        data := r.u16()

        check(n == 0, "custom dialog class unsupported")

        var icon *image.RGBA

        text := ""

        if length > 0 {
            value := b[off : off + length]

            if class == wcStatic && style & staticKindMask == ssIcon {
                //SS_ICON stores a binary resource ordinal in the text slot
                if len(value) >= 3 && value[0] == 0xff {
                    resource := int(le.Uint16(value[1:]))
                    icon, _ = m.Image.Icon(resource).(*image.RGBA)
                }
            } else {
                text = decode(value)
            }
        }

        if i == 0 {
            check(
                w > 0 &&
                    w <= maxSurfaceAxis &&
                    h > 0 &&
                    h <= maxSurfaceAxis &&
                    children <= maxDialogChildren,
                "invalid dialog dimensions",
            )

            count += children
            m.titles[root] = text
            m.sizes[root] = pair{w, h}

            if root == m.clientHWND {
                m.titles[m.frameHWND] = text
                m.sizes[m.frameHWND] = pair{w, h}
            }

            continue
        }

        check(children == 0, "nested dialog template unsupported")

        handle := m.next()
        m.parents[handle] = root
        m.children[pair{root, id}] = handle
        m.titles[handle] = text
        m.sizes[handle] = pair{w, h}
        m.origins[handle] = pair{x, y}
        m.Disabled[handle] = style & wsDisabled != 0

        if class == wcSpinButton {
            m.spins[handle] = &spinControl{}

            if text == "" {
                m.titles[handle] = strconv.Itoa(m.spins[handle].index)
            }
        }

        if class == wcScrollbar {
            m.scrollbars[handle] = scrollbar{}
        }

        item := dialogItem{
            ID:     id,
            Handle: handle,
            Class:  class,
            Style:  style,
            X:      x,
            Y:      y,
            W:      w,
            H:      h,
            icon:   icon,
        }

        items = append(items, item)

        switch class {
            case wcNotebook:
                m.books[handle] = &notebook{handle: handle, id: id}

            case wcComboBox, wcEntryField, wcListBox, wcValueSet:
                c := &standardControl{dialogItem: item, owner: root, selection: -1}
                m.controls[handle] = c

                if class == wcValueSet && data > 0 && data + 8 <= len(b) {
                    c.initCells(int(le.Uint32(b[data + 4:])))
                }
        }
    }

    if root == m.clientHWND {
        m.dialogItems = items
    } else {
        m.pages[root] = items
    }

    m.send(root, wmInitDlg, 0, p[5])

    if root == m.clientHWND {
        for i, item := range m.dialogItems {
            if book := m.books[item.Handle]; book != nil {
                m.sizeBook(&m.dialogItems[i], book)
            }
        }
    }

    return root
}

// spinHeight fits the text and two inset borders into the template height.
// PM anchors the visible spin field at the bottom of its allocated rectangle.
func (p *Presentation) spinHeight(item dialogItem) int {
    font := p.face(item.Handle)

    return min(item.H, max(font.Size() + 4, font.Metrics().Height()))
}

// spinControl holds an array or signed numeric WC_SPINBUTTON. The guest owns the
// display strings and receives an index when querying with zero capacity.
type spinControl struct {
    array, count, index int
    low, high           int
    limit               int // Maximum typed characters in the spin button entry.
}

// spinMessage resolves the current text or index against the guest array.
func (m *Machine) spinMessage(hwnd int, s *spinControl, msg, a, b int) int {
    switch msg {
        case spbmQueryLimits: // SPBM_QUERYLIMITS
            if a != 0 {
                m.words(a, s.high)
            }

            if b != 0 {
                m.words(b, s.low)
            }

        case spbmSetTextLimit: // SPBM_SETTEXTLIMIT
            s.limit = min(a & wordMask, 1024)

            if entry := m.controls[m.children[pair{hwnd, 1}]]; entry != nil {
                entry.limit = s.limit
            }

        case spbmQueryValue: // SPBM_QUERYVALUE
            if a == 0 {
                return 0
            }

            if b & wordMask == 0 {
                m.words(a, s.index)
            } else {
                m.putText(a, m.titles[hwnd], b & wordMask)
            }

        case spbmSetArray: // SPBM_SETARRAY
            if a == 0 || b == 0 || b > 4096 {
                return 0
            }

            *s = spinControl{array: a, count: b}
            m.titles[hwnd] = m.text(m.word(a))

        case spbmSetLimits: // SPBM_SETLIMITS
            s.low, s.high = int(int32(b)), int(int32(a))

        case spbmSetCurrentValue: // SPBM_SETCURRENTVALUE
            if s.array == 0 {
                value := int(int32(a))

                if value < s.low || value > s.high {
                    return 0
                }

                s.index = value
                m.titles[hwnd] = strconv.Itoa(value)

                return 1
            }

            if a < 0 || a >= s.count {
                return 0
            }

            s.index = a
            m.titles[hwnd] = m.text(m.word(s.array + 4 * a))

        default:
            return 0
    }

    return 1
}
