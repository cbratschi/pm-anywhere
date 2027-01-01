package pm

import (
    "strings"

    "pmanywhere/internal/hostfile"
    "pmanywhere/internal/ipf"
)

// helpInstance stores a process-local Help Manager window. The application
// can set the title and library after WinCreateHelpInstance returns.
type helpInstance struct {
    owner   int
    table   helpTable
    title   string
    library string
    busy    bool // Prevent a callback from recursively opening the same window.
}

// Help Manager display requests and notifications exchanged with the guest.
const (
    wmHelp        = 0x22
    hmDisplay     = 0x222
    hmGeneral     = 0x223
    hmLoadTable   = 0x225 // HM_LOAD_HELP_TABLE
    hmCreateTable = 0x226 // HM_CREATE_HELP_TABLE
    hmSetTitle    = 0x227
    hmIndex       = 0x22a
    hmContents    = 0x22b
    hmKeys        = 0x22c
    hmSetLibrary  = 0x22d
    hmQueryKeys   = 0x230
)

// Help Manager return codes identify a missing file, an unreadable format
// and a valid book with no matching topic.
const (
    helpMissingTable = 0x1009 // HMERR_HELPTABLE_UNDEFINE
    helpOpenError    = 0x2003
    helpInvalidBook  = 0x2006
    helpMissingPanel = 0x2010
)

// createHelp reads the packed HELPINIT record and returns a private handle.
// A missing or truncated initialization record cannot create a help instance.
func (m *Machine) createHelp(at int) int {
    const (
        resultOffset  = dwordBytes               // HELPINIT.ulReturnCode.
        tableOffset   = 3 * dwordBytes           // HELPINIT.phtHelpTable.
        moduleOffset  = tableOffset + dwordBytes // HELPINIT.hmodHelpTableModule.
        titleOffset   = 8 * dwordBytes           // HELPINIT.pszHelpWindowTitle.
        libraryOffset = 10 * dwordBytes          // HELPINIT.pszHelpLibraryName.
        initBytes     = libraryOffset + dwordBytes
        maxInstances  = 64 // Bound retained guest windows and library names per process.
    )

    if !m.guestBuffer(at, initBytes, readAccess) ||
        !m.guestBuffer(at + resultOffset, dwordBytes, writeAccess) ||
        m.word(at) < initBytes || len(m.services.help) >= maxInstances {
        return nullHandle
    }

    //HELPINIT can precede the installation of a usable help table
    ref := m.word(at + tableOffset)
    table := helpTable{address: ref}

    if ref >> wordBits == helpResourceTag {
        table, _ = m.resourceHelpTable(m.word(at + moduleOffset), ref & wordMask)
    }

    if m.services.help == nil {
        m.services.help = make(map[int]*helpInstance)
    }

    handle := m.next()
    //the help manager exposes a subclassable window without a visible frame
    m.parents[handle] = hwndObject
    m.services.help[handle] = &helpInstance{
        table:   table,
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

    for p := range m.messageFrames {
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
        case hmLoadTable:
            //PMHELP.H packs the resource ID below the 0xffff identity flag
            if a >> wordBits != helpResourceTag {
                return helpMissingTable
            }

            return h.replaceTable(m.resourceHelpTable(b, a & wordMask))

        case hmCreateTable:
            return h.replaceTable(m.memoryHelpTable(a))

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

    var views hostfile.Scope

    defer views.Close()

    data := m.helpLibrary(h.library, &views)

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
func (m *Machine) helpLibrary(name string, views *hostfile.Scope) []byte {
    name = strings.Trim(strings.TrimSpace(name), "\"")

    if name == "" || m.Drive == nil {
        return nil
    }

    key := m.Drive.VolumeFile(name)

    if key == "" && !strings.ContainsAny(name, ":/\\") {
        for _, root := range []string{"C:\\", "C:\\OS2\\HELP\\"} {
            if key = m.Drive.VolumeFile(root + name); key != "" {
                break
            }
        }
    }

    if key == "" {
        return nil
    }

    data, err := m.Drive.fileView(key, views)

    if err != nil {
        return nil
    }

    return data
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

// defaultHelp forwards an unhandled WM_HELP through the parent chain.
// A row of push buttons can be nested several levels inside a dialog.
// Give each guest procedure a chance to select its own help panel before
// consulting the Help Manager at the client or top-level window.
func (m *Machine) defaultHelp(window, a, b int) int {
    for range maxWindowDepth {
        parent := m.parents[window]

        if window == m.clientHWND || window == m.frameHWND ||
            parent == nullHandle || parent == hwndDesktop {
            return m.contextHelp(window, a & wordMask, b & wordMask)
        }

        if parent == window || m.destroying[parent] || m.depth >= maxCallbackDepth {
            return unhandledMessage
        }

        if m.procs[parent] != nullPointer {
            return m.send(parent, wmHelp, a, b)
        }

        window = parent
    }

    return unhandledMessage
}

// contextHelp handles WM_HELP after the guest declines it. A Help button
// asks about the focused item regardless of the button's own QWS_ID.
func (m *Machine) contextHelp(window, item, source int) int {
    const (
        focusItem = 0 // An unqualified WM_HELP requests the focused item.
        noPanel   = 0 // HELPTABLE has no panel for this window.
    )

    h := m.services.help[m.queryHelp(window)]

    if h == nil {
        return unhandledMessage
    }

    if item == focusItem || source == cmdSrcPushButton {
        item = m.winQueryWindowUShort(params{m.focus, qwsID})
    }

    id := m.generalPanel(h, window, item)

    if id == noPanel && window == m.clientHWND && m.ResourceID != nullHandle {
        id = m.tablePanel(h.table, m.ResourceID, item)
    }

    if id == noPanel {
        return m.helpMessage(h, hmGeneral, unusedParam, unusedParam)
    }

    return m.helpMessage(h, hmDisplay, int(id), unusedParam)
}

// generalPanel resolves a PM window ID against the application's help table.
func (m *Machine) generalPanel(h *helpInstance, window, item int) uint16 {
    if window == 0 {
        return 0
    }

    id := m.winQueryWindowUShort(params{window, qwsID})

    return m.tablePanel(h.table, id, item)
}
