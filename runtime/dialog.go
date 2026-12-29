package pm

import (
    "image"
    "strconv"
)

// pixelsPerDialogUnit uses the virtual PM desktop's 8 by 16 system cell.
// PM divides its width by four and its height by eight. Both axes therefore
// have the same scale, independent of host DPI and the current control font.
const pixelsPerDialogUnit = 2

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

// dialogParameters decodes DLGTITEM.offPresParams relative to the template.
// PRESPARAMS.cb excludes its own ULONG. Each packed PARAM has a ULONG ID,
// a ULONG byte count and an unaligned payload. Ignore malformed lists as
// a unit so a truncated child cannot partially replace inherited settings.
func (p *Presentation) dialogParameters(hwnd int, template []byte, offset int) {
    const (
        absent = wordMask       // OS/2 resource compilers use 0xffff for an absent list.
        header = 2 * dwordBytes // PARAM.id and PARAM.cb.
    )

    if offset == absent || offset <= 0 || offset > len(template) - dwordBytes {
        return
    }

    length := int(le.Uint32(template[offset:]))
    start := offset + dwordBytes

    if length < header || length > len(template) - start {
        return
    }

    //apply validated entries in resource order, including at the presentation limit
    type parameter struct {
        id    int
        value []byte
    }

    data := template[start : start + length]

    var entries []parameter

    for len(data) > 0 {
        if len(data) < header {
            return
        }

        id := int(le.Uint32(data))
        size := int(le.Uint32(data[dwordBytes:]))
        data = data[header:]

        if size <= 0 || size > maxParameterBytes || size > len(data) {
            return
        }

        entries = append(entries, parameter{id: id, value: data[:size:size]})
        data = data[size:]
    }

    for _, entry := range entries {
        key := pair{hwnd, entry.id}

        if p.acceptsParameter(key, len(entry.value)) {
            p.storeParameter(key, entry.value)
        }
    }
}

// dialogBranch tracks the direct children still to read from a DLGTEMPLATE.
// Their window coordinates stay parent-relative while drawing uses the root.
type dialogBranch struct {
    parent, remaining int
    x, y              int // Parent origin in dialog client pixels.
}

// dialogCaption decodes a DLGTITEM in the resource's own code page.
// Unspecified or unavailable encodings use the process code page.
func dialogCaption(value []byte, page int) string {
    if mapping := singleBytePages[page]; mapping != nil {
        text, _ := mapping.NewDecoder().Bytes(value)

        return string(text)
    }

    return decode(value)
}

// loadDialog creates a top-level dialog, a frame client or a child page.
// Nested template children retain their PM parent and control IDs. All
// controls and their presentation parameters exist before WM_INITDLG.
func (m *Machine) loadDialog(p params) int {
    const (
        templateHeader = 7 * wordBytes // DLGTEMPLATE before adlgti.
        codePageOffset = 2 * wordBytes // After cbTemplate and type.
        itemsOffset    = codePageOffset + wordBytes
    )

    b := m.Image.Resource(rtDialog, p[4])

    if len(b) < templateHeader {
        return 0
    }

    check(int(le.Uint16(b)) >= templateHeader && int(le.Uint16(b)) <= len(b), "invalid dialog length")

    b = b[:int(le.Uint16(b))]
    page := int(le.Uint16(b[codePageOffset:]))
    r := reader{b, int(le.Uint16(b[itemsOffset:]))}
    embedded := p[0] == m.frameHWND && m.procs[m.clientHWND] == nullPointer &&
        m.parents[m.frameHWND] == hwndDesktop

    var root int

    if m.books[p[0]] != nil || (p[0] == m.clientHWND && len(m.books) > 0) {
        root = m.next()
        m.parents[root] = p[0]
    } else {
        if m.procs[m.clientHWND] != 0 || m.workerID != 0 {
            m.pushFrame()
        }

        root = m.clientHWND

        if !embedded {
            m.parents = map[int]int{m.frameHWND: p[0]}
        }

        m.parents[root] = m.frameHWND
        m.owners[root] = p[1]
        m.spins = make(map[int]*spinControl)
        m.books = make(map[int]*notebook)
        m.pages = make(map[int][]dialogItem)
        m.ResourceID = p[4]
        m.missingDialogIcon = len(m.Image.Resource(rtPointer, m.ResourceID)) == 0

        if m.accels[m.frameHWND] == nullHandle {
            m.accels[m.frameHWND] = m.resourceAccelerator(p[4], true)
        }
    }

    m.procs[root] = p[2]
    count := 1

    var items []dialogItem
    var branches []dialogBranch

    for i := 0; i < count; i++ {
        r.u16()

        children := r.u16()
        n, class := r.u16(), r.u16()
        length, off := r.u16(), r.u16()
        style := r.u32()
        x := int(int16(r.u16())) * pixelsPerDialogUnit
        y := int(int16(r.u16())) * pixelsPerDialogUnit
        w := r.u16() * pixelsPerDialogUnit
        h := r.u16() * pixelsPerDialogUnit
        id := r.u16()

        presParams := r.u16()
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
                text = dialogCaption(value, page)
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
            branches = append(branches, dialogBranch{parent: root, remaining: children})
            m.titles[root] = text
            m.sizes[root] = pair{w, h}
            m.values[pair{root, qwlStyle}] = style
            m.systemClasses[root] = class

            m.dialogParameters(root, b, presParams)

            if root == m.clientHWND {
                if embedded {
                    m.children[pair{m.frameHWND, id}] = root
                } else {
                    m.titles[m.frameHWND] = text
                }

                m.sizes[m.frameHWND] = pair{w, h}
            }

            continue
        }

        for len(branches) > 0 && branches[len(branches) - 1].remaining == 0 {
            branches = branches[:len(branches) - 1]
        }

        check(len(branches) > 0 && len(branches) < maxWindowDepth &&
            count + children <= maxDialogChildren + 1, "invalid dialog hierarchy")

        branch := &branches[len(branches) - 1]

        branch.remaining--

        parent := branch.parent
        handle := m.next()
        m.parents[handle] = parent
        m.owners[handle] = parent
        m.systemClasses[handle] = class
        m.values[pair{handle, qwlStyle}] = style
        m.children[pair{parent, id}] = handle
        m.titles[handle] = text
        m.sizes[handle] = pair{w, h}
        m.origins[handle] = pair{x, y}
        m.Disabled[handle] = style & wsDisabled != 0
        x += branch.x
        y += branch.y

        if children > 0 {
            count += children
            branches = append(branches, dialogBranch{handle, children, x, y})
        }

        m.dialogParameters(handle, b, presParams)

        if class == wcListBox {
            h = m.listBoxHeight(handle, style, h)
            m.sizes[handle] = pair{w, h}
        }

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
                c := &standardControl{dialogItem: item, owner: parent, selection: litNone}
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

// spinEntryID identifies the spin button's built-in WC_ENTRYFIELD.
const spinEntryID = 1

// notifySpin posts a WM_CONTROL notification to the immediate PM owner.
// The child ID and SPBN code occupy the low and high words of mp1.
func (m *Machine) notifySpin(hwnd, code int) {
    owner := m.owners[hwnd]

    if owner == nullHandle {
        owner = m.parents[hwnd]
    }

    if owner != nullHandle {
        m.post(event{owner, wmControl, m.windowID(hwnd) | code << wordBits, hwnd})
    }
}

// spinHeight fits the text and two inset borders into the template height.
// PM anchors the visible spin field at the bottom of its allocated rectangle.
func (p *Presentation) spinHeight(item dialogItem) int {
    const inset = 2 * spinRim // Recessed border and one clear pel on each side.

    return min(item.H, p.face(item.Handle).Metrics().Height() + 2 * inset)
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

            if entry := m.controls[m.children[pair{hwnd, spinEntryID}]]; entry != nil {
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
