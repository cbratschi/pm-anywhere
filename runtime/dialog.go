package pm

import (
    "bytes"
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
    icon                     *image.RGBA // Decoded RT_POINTER or RT_BITMAP of a static template item.
}

// FixedDialog reports whether a template or the dialog frame determines
// client dimensions. A dialog border does not change the child hierarchy.
func (p *Presentation) FixedDialog() bool {
    return p.templateWindow || len(p.dialogItems) != 0 || p.standardDialogFrame()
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
// Child text substitutions reach the dialog procedure before sizing a field.
func (m *Machine) loadDialog(p params) int {
    source := m.dialogModule(p[3])

    if source == nil {
        return m.pmFailure(pmerrResourceNotFound)
    }

    return m.loadDialogTemplate(p, source, source.Resource(rtDialog, p[4]), nil)
}

// A DLGTEMPLATE identifies the encoding and the offset of its DLGTITEM array.
const (
    templateHeader = 7 * wordBytes // DLGTEMPLATE before adlgti.
    codePageOffset = 2 * wordBytes // After cbTemplate and type.
    itemsOffset    = codePageOffset + wordBytes
)

// validDialogProcedure allows the default procedure, an imported PM
// procedure or an executable entry point in guest memory.
func (m *Machine) validDialogProcedure(proc int) bool {
    const instructionByte = 1 // First opcode at the supplied entry point.

    if proc == nullPointer {
        return true
    }

    if proc >= traps && proc < traps + trapPageBytes {
        return m.importAt(proc) != nil
    }

    return m.guestBuffer(proc, instructionByte, executeAccess)
}

// dialogModule resolves a PM or DOS resource handle without changing the
// active executable. NULLHANDLE denotes the EXE. DLL handles belong to the
// linked guest images even when several modules reuse the same resource ID.
func (m *Machine) dialogModule(handle int) *Image {
    return m.Image.moduleImage(handle)
}

// moduleImage resolves a linked HMODULE in the executable's stable module
// list. The active image and the owner's PM presentation stay unchanged.
func (im *Image) moduleImage(handle int) *Image {
    if handle == nullHandle || handle == mainModule {
        return im
    }

    index := handle - firstDLLHandle

    if im == nil || index < 0 || index >= len(im.libraries) {
        return nil
    }

    lib := im.libraries[index]

    if lib.handle != handle {
        return nil
    }

    return lib.image
}

// validDialogTemplate checks the DLGTEMPLATE and its depth-first DLGTITEM
// records before handing caller-supplied bytes to the resource loader.
// The loader supports numeric PM class identifiers and nested children.
func validDialogTemplate(data []byte) bool {
    const (
        childCount   = wordBytes // DLGTITEM.cChildren follows fsItemStatus.
        classLength  = 2 * wordBytes
        textLength   = 4 * wordBytes
        textPosition = 5 * wordBytes
        width        = 10 * wordBytes
        height       = 11 * wordBytes
        itemBytes    = 15 * wordBytes // Includes the two-word flStyle.
        numericClass = 0              // cchClassName is zero for a numeric class.
        rootItems    = 1              // A template starts with a single dialog item.
    )

    if len(data) < templateHeader {
        return false
    }

    size := int(le.Uint16(data))
    offset := int(le.Uint16(data[itemsOffset:]))

    if size > len(data) || offset < templateHeader {
        return false
    }

    remaining := []int{rootItems}
    count := rootItems

    for i := 0; i < count; i++ {
        for len(remaining) > 0 && remaining[len(remaining) - 1] == 0 {
            remaining = remaining[:len(remaining) - 1]
        }

        if offset > size - itemBytes || len(remaining) == 0 || len(remaining) > maxWindowDepth {
            return false
        }

        item := data[offset : offset + itemBytes]
        children := int(le.Uint16(item[childCount:]))
        length := int(le.Uint16(item[textLength:]))
        start := int(le.Uint16(item[textPosition:]))

        if le.Uint16(item[classLength:]) != numericClass ||
            length > 0 && start > size - length || count + children > maxDialogChildren + rootItems {
            return false
        }

        if i == 0 {
            w := int(int16(le.Uint16(item[width:]))) * pixelsPerDialogUnit
            h := int(int16(le.Uint16(item[height:]))) * pixelsPerDialogUnit

            if w <= 0 || h <= 0 || w > maxSurfaceAxis || h > maxSurfaceAxis {
                return false
            }
        }

        remaining[len(remaining) - 1]--

        if children > 0 {
            remaining = append(remaining, children)
        }

        count += children
        offset += itemBytes
    }

    return true
}

// loadDialogTemplate creates a dialog from a resource or a guest template.
// For an automatic notebook page, publish the handle before WM_INITDLG so
// reentrant page queries and turns see the existing association.
func (m *Machine) loadDialogTemplate(p params, source *Image, b []byte, associated *bookPage) int {
    if !validDialogTemplate(b) {
        return nullHandle
    }

    if !m.messageFrame(p[0]).liveWindow(p[0]) ||
        p[1] != nullHandle && !m.messageFrame(p[1]).liveWindow(p[1]) {
        return m.pmFailure(pmerrInvalidHWND)
    }

    b = b[:int(le.Uint16(b))]
    page := int(le.Uint16(b[codePageOffset:]))
    r := reader{b, int(le.Uint16(b[itemsOffset:]))}
    embedded := p[0] == m.frameHWND && m.procs[m.clientHWND] == nullPointer &&
        m.parents[m.frameHWND] == hwndDesktop

    //a modeless template inside a client is part of that window's control tree
    notebookPage := m.books[p[0]] != nil || p[0] == m.clientHWND && len(m.books) > 0
    child := !notebookPage && p[0] != hwndDesktop && p[0] != hwndObject &&
        (p[0] == m.clientHWND || m.isDescendant(p[0], m.clientHWND))

    var root int

    if notebookPage || child {
        root = m.next()
        m.parents[root] = p[0]
    } else {
        //WinDlgBox already pushed the frame that owns the modal wait
        workerNeedsFrame := m.workerID != mainThreadID && m.modal == nil

        if m.destroying[m.frameHWND] || m.procs[m.clientHWND] != nullPointer || m.templateWindow || workerNeedsFrame {
            m.pushDesktopFrame()
        }

        root = m.clientHWND

        m.bindWindowQueue(m.frameHWND)

        if !embedded {
            m.parents = map[int]int{m.frameHWND: p[0]}
        }

        //the template describes the dialog itself, including its real parent
        m.templateWindow = true
        m.parents[root] = p[0]
        m.owners[root] = m.siblingOwner(root, p[0], p[1])
        m.spins = make(map[int]*spinControl)
        m.books = make(map[int]*notebook)
        m.pages = make(map[int][]dialogItem)
        m.ResourceID = p[4]
        m.resourceModule = p[3]
        m.missingDialogIcon = len(source.Resource(rtPointer, m.ResourceID)) == 0

        if m.accels[m.frameHWND] == nullHandle {
            m.accels[m.frameHWND] = m.moduleAccelerator(source, p[4], true)
        }
    }

    m.bindWindowQueue(root)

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
        w := int(int16(r.u16()))
        h := int(int16(r.u16()))
        id := r.u16()

        presParams := r.u16()
        data := r.u16()

        check(n == 0, "custom dialog class unsupported")

        var icon *image.RGBA

        text := ""

        if length > 0 {
            value := b[off : off + length]

            kind := style & staticKindMask

            if class == wcStatic && (kind == ssIcon || kind == ssBitmap) {
                const ordinalMarker = 0xff // Binary prefix before the USHORT resource ID.

                if len(value) >= 1 + wordBytes && value[0] == ordinalMarker {
                    resource := int(le.Uint16(value[1:]))

                    if kind == ssBitmap {
                        icon = m.controlBitmap(source, resource)
                    } else {
                        icon, _ = source.Icon(resource).(*image.RGBA)
                    }
                }
            } else {
                if i > 0 && bytes.IndexByte(value, substitutionMarker) >= 0 {
                    replacement, ok := m.substituteText(root, value, maxDialogSubstitution)

                    if !ok {
                        if m.messageFrame(root).liveWindow(root) {
                            m.destroyWindow(root)
                        }

                        return m.pmFailure(pmerrInvalidStringParm)
                    }

                    value = replacement
                }

                text = dialogCaption(value, page)
            }
        }

        //DLGTITEM.cx and cy are signed. Interpret -1 before mapping dialog units
        if class == wcEntryField && style & entryAutoSize != 0 {
            w, h = entryTextSize(text, w, h, pixelsPerDialogUnit)
        } else if class == wcStatic && icon != nil && style & staticKindMask == ssBitmap {
            //the dialog template specifies the origin of an unscaled resource
            w, h = icon.Rect.Dx(), icon.Rect.Dy()
        } else {
            w *= pixelsPerDialogUnit
            h *= pixelsPerDialogUnit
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
            m.values[pair{root, qwsID}] = id
            m.titles[root] = text
            m.origins[root] = pair{x, y}
            m.sizes[root] = pair{w, h}
            m.values[pair{root, qwlStyle}] = style
            m.systemClasses[root] = class

            m.dialogParameters(root, b, presParams)

            if child {
                m.children[pair{p[0], id}] = root
                m.owners[root] = m.siblingOwner(root, p[0], p[1])
            }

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

        if class == wcEntryField {
            x, y, w, h = entryWindowBounds(style, swpMove | swpSize, x, y, w, h)
        }

        parent := branch.parent
        handle := m.next()
        m.parents[handle] = parent
        m.children[pair{parent, id}] = handle
        m.titles[handle] = text
        m.sizes[handle] = pair{w, h}
        m.origins[handle] = pair{x, y}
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

        c := m.registerControl(item, parent)
        items = append(items, item)

        switch class {
            case wcListBox:
                m.measureListItem(c, litNone)

            case wcButton:
                m.loadButtonBitmap(handle, source)

            case wcEntryField:
                if data != nullPointer && data < len(b) {
                    c.initEntry(b[data:])
                }

            case wcSpinButton:
                if text == "" {
                    m.titles[handle] = strconv.Itoa(m.spins[handle].index)
                }

            case wcValueSet:
                if data != nullPointer && data + valueSetDataSize <= len(b) {
                    c.initCells(int(le.Uint32(b[data + valueSetGridOffset:])))
                }

            case wcSlider:
                if data != nullPointer && data + sliderDataSize <= len(b) &&
                    le.Uint32(b[data:]) >= sliderDataSize {
                    m.values[pair{handle, sliderScale1}] = int(le.Uint32(b[data + dwordBytes:]))
                    m.values[pair{handle, sliderScale2}] = int(le.Uint32(b[data + 2 * dwordBytes:]))
                }
        }
    }

    m.stackTemplate(items)

    if root == m.clientHWND {
        m.dialogItems = items
    } else if notebookPage {
        m.pages[root] = items

        if associated != nil {
            m.owners[root] = p[1]
            associated.window = root
            associated.dialog = nil
        }
    }

    proposed := templateFocus(b, items)
    previous := m.focus
    claimed := m.send(root, wmInitDlg, proposed, p[5])

    if claimed == pmFalse && proposed != nullHandle && root == m.clientHWND &&
        m.liveWindow(root) && !m.dismissedDialog(root) && m.focus == previous &&
        m.liveWindow(proposed) && !m.windowDisabled(proposed) {
        m.transferFocus(proposed, unusedParam)
    }

    if root == m.clientHWND {
        for i, item := range m.dialogItems {
            if book := m.books[item.Handle]; book != nil {
                m.selectInitialPage(book)

                if m.books[item.Handle] == book && i < len(m.dialogItems) && m.dialogItems[i].Handle == item.Handle {
                    before := m.sizes[item.Handle]
                    previous := m.pageArea(book)

                    m.sizeBook(&m.dialogItems[i], book)

                    if after := m.sizes[item.Handle]; before != after {
                        msg := book.sizeEvent(before, after)

                        m.send(msg[0], msg[1], msg[2], msg[3])
                    } else if previous != m.pageArea(book) {
                        //a wider bound tab can change the page without resizing the control
                        m.resizeNotebook(book)
                    }
                }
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
    owner := m.controlOwner(hwnd)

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
