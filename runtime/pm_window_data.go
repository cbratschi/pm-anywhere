package pm

// qwpProc and qwsID are reserved negative offsets in flat OS/2 guest arguments.
// Keep these unsigned like qwlStyle and separate from internal presentation keys.
const (
    qwpProc = 0xfffffffd // QWP_PFNWP, the guest window procedure address.
    qwsID   = 0xffffffff // QWS_ID, the 16-bit child identifier.
)

// maxClassBytes bounds a guest instance to one 64 KiB segment. The per-frame
// budget includes space reserved for future writes so many small controls
// cannot exceed the same memory bound. These are sandbox limits.
const (
    maxClassBytes = tileBytes
    maxFieldBytes = 4 << 20
)

// systemFieldBytes covers built-in controls from QWL_USER through the last
// documented frame pointer QWL_PSTATBLK, inclusive of the pointer itself.
const systemFieldBytes = 0x50 + dwordBytes

// windowClass holds the process-wide CLASSINFO supplied by WinRegisterClass.
type windowClass struct {
    proc      int // Guest window procedure address.
    style     int // CS_* flags.
    dataBytes int // cbWindowData, excluding reserved system words.
}

// windowFields stores the byte-addressed data of one window. The unwritten
// suffix up to limit reads as zero, even across an unaligned access.
type windowFields struct {
    class string // Empty for a predefined control.
    limit int    // Registration-time byte limit.
    data  []byte
}

// bindClass associates the registered procedure and instance data with
// the HWND. The class forces its CS_* drawing bits onto the window style.
func (p *Presentation) bindClass(hwnd int, name string) {
    class, ok := p.classes[name]

    if !ok {
        return
    }

    p.releaseFields(hwnd)

    p.procs[hwnd] = class.proc
    p.fields[hwnd] = windowFields{class: name, limit: class.dataBytes}

    if style := class.style & classWindowFlags; style != 0 {
        p.values[pair{hwnd, qwlStyle}] |= style
    }
}

// releaseFields returns the instance budget only after the last WM_DESTROY callback.
func (p *Presentation) releaseFields(hwnd int) {
    p.fieldBytes -= len(p.fields[hwnd].data)

    delete(p.fields, hwnd)
}

// storedWindowID distinguishes a guest-supplied zero ID from a window
// without a recorded identifier. QWS_ID belongs to the individual HWND,
// even when two children share a parent and ID (PM2.INF, topic 2485).
func (p *Presentation) storedWindowID(hwnd int) (int, bool) {
    if control := p.controls[hwnd]; control != nil {
        return control.ID, true
    }

    id, ok := p.values[pair{hwnd, qwsID}]

    return id, ok
}

// childIdentity also recognizes implicit frame and combo box children
// whose only identity is the system-assigned parent index.
func (p *Presentation) childIdentity(hwnd int) (int, bool) {
    if id, found := p.storedWindowID(hwnd); found {
        return id, true
    }

    parent := p.windowParent(hwnd)

    for key, child := range p.children {
        if key[0] == parent && child == hwnd {
            return key[1], true
        }
    }

    return 0, false
}

// windowID returns the USHORT read by WinQueryWindowUShort.
func (p *Presentation) windowID(hwnd int) int {
    id, _ := p.childIdentity(hwnd)

    return id & wordMask
}

// releaseChildID restores the frontmost surviving sibling on destruction,
// reparenting or a change of QWS_ID. Removing a different window with the
// same ID leaves the current WinWindowFromID lookup intact.
func (p *Presentation) releaseChildID(key pair, hwnd int) {
    if p.children[key] != hwnd {
        return
    }

    delete(p.children, key)

    if !p.liveWindow(key[0]) {
        return
    }

    for _, sibling := range p.childChain(key[0]) {
        if sibling == hwnd {
            continue
        }

        if id, found := p.storedWindowID(sibling); found && id == key[1] {
            p.children[key] = sibling

            return
        }
    }
}

// moveChildID transfers the existing QWS_ID index before changing a parent.
// PM can reparent a menu through either WinSetParent or MM_INSERTITEM.
func (p *Presentation) moveChildID(hwnd, parent int) {
    if id, found := p.childIdentity(hwnd); found {
        p.releaseChildID(pair{p.windowParent(hwnd), id}, hwnd)

        p.children[pair{parent, id}] = hwnd
    }
}

// setWindowID reindexes a child and updates the ID used for control notifications.
func (p *Presentation) setWindowID(hwnd, id int) {
    parent := p.windowParent(hwnd)
    old := pair{parent, p.windowID(hwnd)}

    p.releaseChildID(old, hwnd)

    p.values[pair{hwnd, qwsID}] = id
    p.children[pair{parent, id}] = hwnd

    if p.systemClasses[hwnd] == wcMenu && (old[1] == fidMenu || id == fidMenu) {
        p.refreshActionBar(parent)
    }

    if control := p.controls[hwnd]; control != nil {
        control.ID = id
    }

    for i := range p.Buttons {
        if p.Buttons[i].Handle == hwnd {
            p.Buttons[i].Command = id

            break
        }
    }

    if book := p.books[hwnd]; book != nil {
        book.id = id
    }

    for i := range p.dialogItems {
        if p.dialogItems[i].Handle == hwnd {
            p.dialogItems[i].ID = id

            break
        }
    }
}

// fieldStorage checks a byte span before allocating or accessing guest data.
// System words use their own accessors and never index this byte array.
func (p *Presentation) fieldStorage(hwnd, offset, width int) (windowFields, bool) {
    fields, ok := p.fields[hwnd]

    if !ok {
        fields.limit = systemFieldBytes
    }

    return fields, offset >= 0 && offset <= fields.limit - width
}

// read returns an unsigned little-endian word, zero-extending unwritten bytes.
func (f windowFields) read(offset, width int) int {
    if offset >= len(f.data) {
        return 0
    }

    var value [dwordBytes]byte

    copy(value[:width], f.data[offset:])

    return int(le.Uint32(value[:]))
}

// hasFields allows reads and writes during the guest's own WM_DESTROY callback.
func (p *Presentation) hasFields(hwnd int) bool {
    return p.ownsWindow(hwnd) && (!p.destroying[hwnd] || p.procs[hwnd] != nullPointer)
}

// readWindowField returns a guest USHORT or ULONG and records a PM error for
// an invalid handle, system index, width or instance range.
func (m *Machine) readWindowField(hwnd, index, width int) int {
    view := m.messageFrame(hwnd)

    if !view.hasFields(hwnd) {
        return m.pmFailure(pmerrInvalidHWND)
    }

    offset := int(uint32(index))

    switch {
        case offset == qwlStyle && width == dwordBytes:
            return view.values[pair{hwnd, qwlStyle}]

        case offset == qwsID && width == wordBytes:
            return view.windowID(hwnd)
    }

    fields, ok := view.fieldStorage(hwnd, offset, width)

    if !ok {
        return m.pmFailure(pmerrParameterRange)
    }

    return fields.read(offset, width)
}

// growFields reserves space for an already validated write. Doubling the
// previous span amortizes sequential writes. Near either limit, use only
// the available space. A rejected request leaves the old bytes intact.
func (p *Presentation) growFields(hwnd int, fields *windowFields, end int) bool {
    current := len(fields.data)
    available := maxFieldBytes - p.fieldBytes

    if end - current > available {
        return false
    }

    capacity := min(fields.limit, current + available, max(end, 2 * current))
    data := make([]byte, capacity)

    copy(data, fields.data)

    fields.data = data
    p.fields[hwnd] = *fields
    p.fieldBytes += capacity - current

    return true
}

// setWindowStyle updates the masked QWL_STYLE bits in the window and its
// retained controls. Dialog templates may supply bits absent from values.
func (p *Presentation) setWindowStyle(hwnd, value, mask int) {
    key := pair{hwnd, qwlStyle}
    bits := value & mask

    if (p.values[key] ^ bits) & mask & (wsVisible | wsClipSiblings | wsClipChildren | wsParentClip) != 0 {
        p.clipRevision++
    }

    p.values[key] = p.values[key] &^ mask | bits

    if control := p.controls[hwnd]; control != nil {
        control.Style = control.Style &^ mask | bits
    }

    if mask & wsDisabled != 0 {
        p.updateDisabled(hwnd, bits & wsDisabled != 0)
    }

    if mask & (wsVisible | wsDisabled) != 0 ||
        p.systemClasses[hwnd] == wcStatic && mask & staticKindMask != 0 {
        p.positionToolbarGroup(hwnd)
    } else if mask & (buttonKindMask | bsBitmap | bsText | bsDefault | bsNoPointerFocus) != 0 {
        p.positionToolbarControl(hwnd)
    }

    if book := p.books[hwnd]; book != nil {
        book.reveal = true
    }

    if setItemStyle(p.dialogItems, hwnd, bits, mask) {
        return
    }

    for _, page := range p.pages {
        if setItemStyle(page, hwnd, bits, mask) {
            return
        }
    }
}

// setItemStyle updates retained style bits for the matching control. It
// reports whether the window belongs to this dialog or notebook page.
func setItemStyle(items []dialogItem, hwnd, bits, mask int) bool {
    for i := range items {
        if items[i].Handle == hwnd {
            items[i].Style = items[i].Style &^ mask | bits

            return true
        }
    }

    return false
}

// writeWindowField applies a mask to one guest field. It preserves adjacent
// bytes and rejects invalid offsets before allocating any storage.
func (m *Machine) writeWindowField(hwnd, index, width, value, mask int) int {
    view := m.messageFrame(hwnd)

    if !view.hasFields(hwnd) {
        return m.pmFailure(pmerrInvalidHWND)
    }

    offset := int(uint32(index))

    switch {
        case offset == qwlStyle && width == dwordBytes:
            view.setWindowStyle(hwnd, value, mask)

            if mask & (buttonKindMask | bsBitmap | bsText) != 0 {
                view.loadButtonBitmap(hwnd, m.Image)
            }

            return pmTrue

        case offset == qwsID && width == wordBytes:
            view.setWindowID(hwnd, value & wordMask)

            return pmTrue
    }

    fields, ok := view.fieldStorage(hwnd, offset, width)

    if !ok {
        return m.pmFailure(pmerrParameterRange)
    }

    if end := offset + width; end > len(fields.data) {
        if !view.growFields(hwnd, &fields, end) {
            return m.pmFailure(pmerrHeapExhausted)
        }
    }

    if width == wordBytes {
        le.PutUint16(fields.data[offset:], uint16(value))
    } else {
        data := fields.data[offset:]
        bits := le.Uint32(data) &^ uint32(mask) | uint32(value & mask)

        le.PutUint32(data, bits)
    }

    return pmTrue
}

// winSetWindowBits updates only the selected bits of a 32-bit window field.
func (m *Machine) winSetWindowBits(p params) int {
    return m.writeWindowField(p[0], p[1], dwordBytes, p[2], p[3])
}

// winSetWindowULong replaces a complete 32-bit field.
func (m *Machine) winSetWindowULong(p params) int {
    return m.writeWindowField(p[0], p[1], dwordBytes, p[2], dwordMask)
}

// winSetWindowUShort writes only the low 16 bits of the supplied value.
func (m *Machine) winSetWindowUShort(p params) int {
    return m.writeWindowField(p[0], p[1], wordBytes, p[2], wordMask)
}

// systemClassProcedure returns the original callable PM procedure for a
// predefined class, even before the first window of that class exists.
// The other standard controls dispatch through WinDefWindowProc.
func systemClassProcedure(class int) *flatExport {
    switch class {
        case wcFrame:
            return frameWindowProc

        case wcListBox:
            return listWindowProc

        case wcEntryField:
            return entryWindowProc

        case wcStatic:
            return staticWindowProc
    }

    if standardControlClass(class) || class == wcMenu || class == wcTitleBar {
        return exports.resolve("PMWIN.WinDefWindowProc")
    }

    return nil
}

// windowProcedure resolves the installed subclass or the built-in
// procedure that the caller can save and invoke through QWP_PFNWP.
func (m *Machine) windowProcedure(view *Presentation, h int) int {
    if proc := view.procs[h]; proc != nullPointer {
        return proc
    }

    if original := systemClassProcedure(view.systemClasses[h]); original != nil {
        return m.procedureAddress(original)
    }

    return nullPointer
}

// replaceWindowProcedure restores native class dispatch when the caller
// removes a subclass by reinstalling its original PM procedure.
func (m *Machine) replaceWindowProcedure(view *Presentation, h, proc int) {
    if original := systemClassProcedure(view.systemClasses[h]); original != nil && proc == m.procedures[original] {
        proc = nullPointer
    }

    view.procs[h] = proc
}

// winSetWindowPtr stores four guest bytes or replaces the QWP_PFNWP
// procedure. It returns a success flag even if the previous value was null.
func (m *Machine) winSetWindowPtr(p params) int {
    if uint32(p[1]) == qwpProc {
        view := m.messageFrame(p[0])

        if !view.hasFields(p[0]) {
            return m.pmFailure(pmerrInvalidHWND)
        }

        m.replaceWindowProcedure(view, p[0], p[2])

        return pmTrue
    }

    if int32(p[1]) < 0 {
        return m.pmFailure(pmerrParameterRange)
    }

    return m.winSetWindowULong(p)
}

// winQueryWindowPtr returns the owning queue handle for QWL_HMQ or a flat
// guest address for pointer fields. An installed procedure identifies its
// window until WM_DESTROY finishes, including in callbacks.
func (m *Machine) winQueryWindowPtr(p params) int {
    if uint32(p[1]) == qwlHMQ {
        view := m.messageFrame(p[0])

        if !view.liveWindow(p[0]) {
            return m.pmFailure(pmerrInvalidHWND)
        }

        return view.windowQueue(p[0])
    }

    if uint32(p[1]) != qwpProc {
        return m.readWindowField(p[0], p[1], dwordBytes)
    }

    view := m.messageFrame(p[0])

    if !view.hasFields(p[0]) {
        return m.pmFailure(pmerrInvalidHWND)
    }

    return m.windowProcedure(view, p[0])
}

// winQueryWindowULong reads the same flat field as WinQueryWindowPtr.
// Both return the original 32-bit pattern regardless of the host width.
func (m *Machine) winQueryWindowULong(p params) int {
    return m.winQueryWindowPtr(p)
}

// winQueryWindowUShort returns an unsigned 16-bit window field or child ID.
func (m *Machine) winQueryWindowUShort(p params) int {
    return m.readWindowField(p[0], p[1], wordBytes)
}
