package pm

// qwpProc and qwsID are reserved negative offsets in flat OS/2 guest arguments.
// Keep these unsigned like qwlStyle and separate from internal presentation keys.
const (
    qwpProc = 0xfffffffd // QWP_PFNWP, read-only procedure address.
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

// windowID reads a dialog item's own ID even when several labels share it.
// Other windows use the same parent index as WinWindowFromID.
func (p *Presentation) windowID(hwnd int) int {
    if control := p.controls[hwnd]; control != nil && p.standardDialogFrame() {
        return control.ID & wordMask
    }

    parent := p.windowParent(hwnd)

    for key, child := range p.children {
        if key[0] == parent && child == hwnd {
            return key[1] & wordMask
        }
    }

    return 0
}

// setWindowID reindexes a child and updates the ID used for control notifications.
func (p *Presentation) setWindowID(hwnd, id int) {
    parent := p.windowParent(hwnd)
    old := pair{parent, p.windowID(hwnd)}

    if p.children[old] == hwnd {
        delete(p.children, old)
    }

    p.children[pair{parent, id}] = hwnd

    if control := p.controls[hwnd]; control != nil {
        control.ID = id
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
