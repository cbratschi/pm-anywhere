package pm

// clipboardItem stores an OS/2 data handle or a guest memory pointer,
// together with the format's CFI flags. A zero value requests delayed rendering.
type clipboardItem struct {
    data  int
    flags int
}

// privateClipboard stores one machine's logical clipboard across PM frames.
// Opening it cannot read or replace the host user's clipboard.
type privateClipboard struct {
    opened    bool
    thread    int
    owner     int
    order     []int
    formats   map[int]clipboardItem
    rendering bool
}

// emptyClipboard notifies the previous owner and releases guest-owned
// buffers transferred with CFI_POINTER unless CFI_OWNERFREE was set.
func (m *Machine) emptyClipboard() {
    old := m.clipboard
    m.clipboard.owner = 0
    m.clipboard.formats = nil
    m.clipboard.order = nil

    if old.owner != 0 && !m.destroying[old.owner] {
        m.send(old.owner, wmDestroyClipboard, 0, 0)
    }

    for _, entry := range old.formats {
        if entry.flags & 0x401 == 0x400 && entry.data != 0 && m.alloc[entry.data] != 0 {
            m.memoryAPI("DosFreeMem", entry.data, 0, 0)
        }
    }
}

// clipboardAPI implements ownership, format enumeration and delayed render
// requests. Data is exchanged only by guest threads in this machine.
func (m *Machine) clipboardAPI(api string, p params) int {
    board := &m.clipboard

    switch api {
        case "WinQueryClipbrdOwner":
            return board.owner

        case "WinOpenClipbrd":
            if board.opened {
                return 0
            }

            board.opened = true
            board.thread = m.workerID

            return 1

        case "WinQueryClipbrdFmtInfo":
            entry, ok := board.formats[p[1]]

            if !ok {
                return 0
            }

            if p[2] != 0 {
                m.words(p[2], entry.flags)
            }

            return 1

        case "WinEnumClipbrdFmts":
            previous := 0

            for _, format := range board.order {
                if previous == p[1] {
                    return format
                }

                previous = format
            }

            return 0
    }

    //a worker can register the owner between emptying the clipboard and
    //reopening it to supply the image. Keep data access on the opening thread
    if board.opened && board.thread != m.workerID ||
        !board.opened && api != "WinSetClipbrdOwner" {
        return 0
    }

    switch api {
        case "WinCloseClipbrd":
            board.opened = false

        case "WinEmptyClipbrd":
            m.emptyClipboard()

        case "WinSetClipbrdOwner":
            if p[1] != 0 && m.pmAPI("WinIsWindow", params{0, p[1]}) == 0 {
                return m.pmFailure(pmerrInvalidHWND)
            }

            board.owner = p[1]

        case "WinSetClipbrdData":
            if p[2] == 0 || p[3] &^ 0x603 != 0 || p[3] & 0x600 == 0x600 ||
                p[1] == 0 && board.owner == 0 {
                return 0
            }

            if board.formats == nil {
                board.formats = make(map[int]clipboardItem)
            }

            if _, exists := board.formats[p[2]]; !exists {
                if len(board.order) >= 128 {
                    return 0
                }

                board.order = append(board.order, p[2])
            }

            board.formats[p[2]] = clipboardItem{data: p[1], flags: p[3]}

        case "WinQueryClipbrdData":
            entry, exists := board.formats[p[1]]

            if exists && entry.data == 0 && board.owner != 0 && !board.rendering {
                board.rendering = true

                m.send(board.owner, wmRenderFmt, p[1], 0)

                board.rendering = false
            }

            return board.formats[p[1]].data
    }

    return 1
}

// cfiOwnerFree and related CFI_* flags describe format data ownership.
// Keep this clipboard private to guest threads in the current machine.
const (
    cfiOwnerFree    = 0x0001
    cfiOwnerDisplay = 0x0002
    cfiHandle       = 0x0200
    cfiPointer      = 0x0400
    cfiStorage      = cfiHandle | cfiPointer
    cfiAllowed      = cfiOwnerFree | cfiOwnerDisplay | cfiStorage
    noClipFormat    = 0   // No further formats, or the start of enumeration.
    maxClipFormats  = 128 // Bound the number of payloads retained per session.
)
