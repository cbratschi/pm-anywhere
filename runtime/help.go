package pm

import (
    "strings"

    "pmanywhere/internal/ipf"
)

// helpInstance stores a process-local Help Manager window. The application
// can set the title and library after WinCreateHelpInstance returns.
type helpInstance struct {
    owner   int
    table   int // HELPTABLE address or a resource ID with a high word of 0xffff.
    title   string
    library string
    busy    bool // Prevent a callback from recursively opening the same window.
}

// Help Manager display requests and notifications exchanged with the guest.
const (
    wmHelp       = 0x22
    hmDisplay    = 0x222
    hmGeneral    = 0x223
    hmSetTitle   = 0x227
    hmIndex      = 0x22a
    hmContents   = 0x22b
    hmKeys       = 0x22c
    hmSetLibrary = 0x22d
    hmQueryKeys  = 0x230
)

// Help Manager return codes identify a missing file, an unreadable format
// and a valid book with no matching topic.
const (
    helpOpenError    = 0x2003
    helpInvalidBook  = 0x2006
    helpMissingPanel = 0x2010
)

// createHelp reads the packed HELPINIT record and returns a private handle.
// A missing or truncated initialization record cannot create a help instance.
func (m *Machine) createHelp(at int) int {
    const (
        resultOffset  = dwordBytes      // HELPINIT.ulReturnCode.
        tableOffset   = 3 * dwordBytes  // HELPINIT.phtHelpTable.
        titleOffset   = 8 * dwordBytes  // HELPINIT.pszHelpWindowTitle.
        libraryOffset = 10 * dwordBytes // HELPINIT.pszHelpLibraryName.
        initBytes     = libraryOffset + dwordBytes
        maxInstances  = 64 // Bound retained guest windows and library names per process.
    )

    if at == nullPointer || m.word(at) < initBytes || len(m.services.help) >= maxInstances {
        return nullHandle
    }

    if m.services.help == nil {
        m.services.help = make(map[int]*helpInstance)
    }

    handle := m.next()
    //the help manager exposes a subclassable window without a visible frame
    m.parents[handle] = hwndObject
    m.services.help[handle] = &helpInstance{
        table:   m.word(at + tableOffset),
        title:   m.text(m.word(at + titleOffset)),
        library: m.text(m.word(at + libraryOffset)),
    }

    m.words(at + resultOffset, rcOK)

    return handle
}

// associateHelp attaches a help instance to a guest window. A zero help
// handle removes the association without destroying the library.
func (m *Machine) associateHelp(handle, owner int) int {
    instance := m.services.help[handle]

    if owner == nullHandle || handle != nullHandle && instance == nil {
        return pmFalse
    }

    key := pair{owner, helpAssociation}

    if old := m.services.help[m.values[key]]; old != nil && old.owner == owner {
        old.owner = nullHandle
    }

    if instance == nil {
        delete(m.values, key)
    } else {
        instance.owner = owner
        m.values[key] = handle
    }

    return pmTrue
}

// destroyHelp removes references from all presentations of this process.
// A suspended owner must not return the handle after the dialog closes.
func (m *Machine) destroyHelp(handle int) int {
    if m.services.help[handle] == nil {
        return pmFalse
    }

    delete(m.services.help, handle)

    for p := m.messageSource(); p != nil; p = p.previous {
        if p.parents[handle] == hwndObject {
            p.releaseFields(handle)
            p.finishUpdate(handle)
            delete(p.parents, handle)
            delete(p.procs, handle)
            delete(p.values, pair{handle, qwlStyle})
        }

        for key, value := range p.values {
            if key[1] == helpAssociation && value == handle {
                delete(p.values, key)
            }
        }
    }

    return pmTrue
}

// helpMessage handles the supported HM messages in the original guest queue.
// File lookup and decoding are deferred until the program requests a topic.
func (m *Machine) helpMessage(h *helpInstance, msg, a, b int) int {
    switch msg {
        case hmSetTitle:
            h.title = m.text(a)

            return 0

        case hmSetLibrary:
            h.library = m.text(a)

            return 0

        case hmDisplay, hmGeneral, hmKeys, hmIndex, hmContents:
            if h.busy || m.yieldUI == nil || m.ModalDepth() >= 8 {
                return helpMissingPanel
            }

        default:
            return 0
    }

    h.busy = true

    defer func() {
        h.busy = false
    }()

    data := m.helpLibrary(h.library)

    if data == nil {
        return helpOpenError
    }

    book, err := ipf.Open(data)

    if err != nil {
        return helpInvalidBook
    }

    topic, ok := m.helpTopic(h, book, msg, a, b)

    if !ok {
        return helpMissingPanel
    }

    return m.showHelp(h.title, book, topic)
}

// frameHelp translates the standard SC_HELP commands for the associated
// help manager. Without an association the client receives the original
// command. The client also supplies its own HM_QUERY_KEYS_HELP panel ID.
func (m *Machine) frameHelp(frame, msg, a, b int) int {
    if msg == wmSysCommand {
        var request int

        switch a & wordMask {
            case scHelpKeys:
                request = hmKeys

            case scHelpIndex:
                request = hmIndex

            case scHelpExtended:
                request = hmGeneral

            default:
                return unhandledMessage
        }

        if manager := m.queryHelp(frame); manager != nullHandle {
            return m.send(manager, request, unusedParam, unusedParam)
        }
    }

    if child := m.children[pair{frame, fidClient}]; child != nullHandle && child != frame {
        return m.send(child, msg, a, b)
    }

    return unhandledMessage
}

// helpLibrary resolves a single quoted or unquoted path on the virtual drive.
// The book references only bytes on the private drive or an imported snapshot.
func (m *Machine) helpLibrary(name string) []byte {
    name = strings.Trim(strings.TrimSpace(name), "\"")

    if name == "" || m.Drive == nil {
        return nil
    }

    key := m.Drive.resolve(name)

    if data, ok := m.Drive.files[key]; ok {
        return data
    }

    if strings.ContainsAny(name, ":/\\") {
        return nil
    }

    for _, root := range []string{"C:\\", "C:\\OS2\\HELP\\"} {
        if data, ok := m.Drive.files[m.Drive.resolve(root + name)]; ok {
            return data
        }
    }

    return nil
}

// helpTopic selects the original application's panel. The shortcut list
// comes from HM_QUERY_KEYS_HELP and general help from the owner's HELPTABLE.
func (m *Machine) helpTopic(h *helpInstance, book *ipf.Book, msg, a, b int) (int, bool) {
    switch msg {
        case hmContents:
            return helpContents, true

        case hmIndex:
            return helpIndex, true

        case hmKeys:
            id := m.send(h.owner, hmQueryKeys, 0, 0)

            return book.Panel(uint16(id))

        case hmGeneral:
            if id := m.generalPanel(h, h.owner, 0); id != 0 {
                return book.Panel(id)
            }

            return book.First(), true

        case hmDisplay:
            if a == 0 && b == 0 {
                return helpUsage, true
            }

            if b & wordMask == 1 {
                return book.NamedPanel(m.text(a))
            }

            if b & wordMask == 0 {
                return book.Panel(uint16(a))
            }
    }

    return 0, false
}

// queryHelp searches parents first, then the owner of a top-level frame.
// Resource dialogs may have a separate presentation from their owner.
func (m *Machine) queryHelp(window int) int {
    if window == 0 {
        return 0
    }

    p := m.Presentation

    for depth := 0; p != nil && depth < 64; depth++ {
        if handle := p.values[pair{window, helpAssociation}]; m.services.help[handle] != nil {
            return handle
        }

        if parent := p.parents[window]; parent > 1 {
            window = parent

            continue
        }

        if owner := p.owners[window]; owner > 1 && owner != window {
            window = owner

            continue
        }

        if p.modal == nil || p.previous == nil {
            break
        }

        p = p.previous
        window = p.frameHWND
    }

    return 0
}

// contextHelp handles WM_HELP only after the application's own window
// procedure has declined the request. A matching dialog or control takes
// precedence over the frame's general panel.
func (m *Machine) contextHelp(window, item int) int {
    h := m.services.help[m.queryHelp(window)]

    if h == nil {
        return 0
    }

    if item == 0 || item == 3 {
        item = m.winQueryWindowUShort(params{m.focus, qwsID})
    }

    id := m.generalPanel(h, window, item)

    if id == 0 && window == m.clientHWND && m.ResourceID != 0 {
        id = m.tablePanel(h.table, m.ResourceID, item)
    }

    if id == 0 {
        return m.helpMessage(h, hmGeneral, 0, 0)
    }

    return m.helpMessage(h, hmDisplay, int(id), 0)
}

// generalPanel resolves a PM window ID against the application's help table.
func (m *Machine) generalPanel(h *helpInstance, window, item int) uint16 {
    if window == 0 {
        return 0
    }

    id := m.winQueryWindowUShort(params{window, qwsID})

    return m.tablePanel(h.table, id, item)
}

// tablePanel reads packed HELPTABLE entries up to the zero window ID.
// Resource tables stay inside the LX. In-memory tables have a finite scan limit.
func (m *Machine) tablePanel(table, window, item int) uint16 {
    if table == 0 || window == 0 {
        return 0
    }

    var records []byte

    resource := uint32(table) >> 16 == 0xffff

    if resource {
        records = m.Image.Resource(rtHelpTable, table & wordMask)
    }

    for i := 0; i < 4096; i += 8 {
        var record []byte

        if resource {
            if i + 8 > len(records) {
                return 0
            }

            record = records[i : i + 8]
        } else {
            if le.Uint16(m.read(table + i, 2)) == 0 {
                return 0
            }

            record = m.read(table + i, 8)
        }

        id := int(le.Uint16(record))

        if id == 0 {
            break
        }

        if id != window {
            continue
        }

        sub := le.Uint32(record[2:])

        if sub >> 16 == 0xffff && item > 0 {
            entries := m.Image.Resource(rtHelpSubTable, int(sub & wordMask))

            if panel := subtablePanel(entries, item); panel != 0 {
                return panel
            }
        }

        return le.Uint16(record[6:])
    }

    return 0
}

// subtablePanel reads an RT_HELPSUBTABLE with a record width in words.
// Extra words in each entry are application-defined and do not name topics.
func subtablePanel(entries []byte, item int) uint16 {
    if len(entries) < 2 {
        return 0
    }

    step := int(le.Uint16(entries)) * 2

    if step < 4 {
        return 0
    }

    for pos := 2; pos + step <= len(entries); pos += step {
        id := le.Uint16(entries[pos:])

        if id == 0 {
            break
        }

        if int(id) == item {
            return le.Uint16(entries[pos + 2:])
        }
    }

    return 0
}
