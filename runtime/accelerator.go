package pm

import "unicode/utf8"

// accelHeaderBytes and accelEntryBytes describe PMWIN.H's two-byte packed
// ACCELTABLE. The count and code page precede the fs, key and cmd triples.
const (
    accelHeaderBytes = 2 * wordBytes
    accelEntryBytes  = 3 * wordBytes
    accelPageOffset  = wordBytes
    accelKeyOffset   = wordBytes
    accelCmdOffset   = accelKeyOffset + wordBytes
)

// winTranslateAccel rewrites only the dispatch fields of a matching WM_CHAR.
// The caller owns the QMSG and decides whether to dispatch it. Translation
// neither posts a message nor changes the last queue time or pointer position.
func (m *Machine) winTranslateAccel(p params) int {
    hwnd, handle, address := p[1], p[2], p[3]
    view := m.messageFrame(hwnd)

    if !view.liveWindow(hwnd) {
        return m.pmFailure(pmerrInvalidHWND)
    }

    if handle == nullHandle {
        handle = view.accels[hwnd]

        if handle == nullHandle {
            handle = view.accels[nullHandle]
        }

        if handle == nullHandle {
            return pmFalse
        }
    }

    table := view.tables[handle]

    if table == nil {
        return m.pmFailure(pmerrInvalidHAccel)
    }

    if !m.guestBuffer(address, qmsgBytes, readAccess | writeAccess) {
        return pmFalse
    }

    key := m.messageFields(address)
    msg, found := view.translateAccelerator(hwnd, table, key, m.queueEncoding())

    if !found {
        return pmFalse
    }

    m.words(address, msg[:]...)

    return pmTrue
}

// acceleratorCharacter converts the character from the message queue's code
// page into the table's code page. A missing conversion makes only AF_CHAR
// entries ineligible. The scan and virtual key fields remain valid.
func acceleratorCharacter(code, source, target int) (int, bool) {
    const currentPage = 0 // An ACCELTABLE with no explicit code page.

    if source == target || target == currentPage || code < utf8.RuneSelf {
        return code, true
    }

    from, to := singleBytePages[source], singleBytePages[target]

    if code > byteMask || from == nil || to == nil {
        return noCharacter, false
    }

    converted, ok := to.EncodeRune(from.DecodeByte(byte(code)))

    return int(converted), ok
}

// translateAccelerator matches the packed WM_CHAR fields against one
// accelerator table. Only AF_LONEKEY matches a release. AF_LONEKEY and
// KC_LONEKEY occupy different bits, unlike the first six AF and KC flags.
func (p *Presentation) translateAccelerator(hwnd int, table []byte, key event, page int) (event, bool) {
    const (
        defaultCharacter = 0 // AF_CHAR is the default accelerator style.
        defaultCommand   = 0 // Neither AF_HELP nor AF_SYSCOMMAND was set.
        keyStyle         = afChar | afVirtualKey | afScanCode
        commandStyle     = afSysCommand | afHelp
        definedStyles    = keyStyle | keyModifiers | afLoneKey | commandStyle
    )

    if key[1] != wmChar || len(table) < accelHeaderBytes {
        return event{}, false
    }

    flags := key[2] & wordMask
    released := flags & kcKeyUp != 0

    if released && flags & kcLoneKey == 0 {
        return event{}, false
    }

    character := key[3] & wordMask

    if flags & kcChar != 0 {
        var ok bool

        character, ok = acceleratorCharacter(character, page, int(le.Uint16(table[accelPageOffset:])))

        if !ok {
            flags &^= kcChar
        }
    }

    for row := table[accelHeaderBytes:]; len(row) >= accelEntryBytes; row = row[accelEntryBytes:] {
        style := int(le.Uint16(row))

        if style &^ definedStyles != 0 || style & keyModifiers != flags & keyModifiers ||
            (style & afLoneKey != 0) != released {
            continue
        }

        expected := int(le.Uint16(row[accelKeyOffset:]))

        switch style & keyStyle {
            case afVirtualKey:
                if flags & kcVirtualKey == 0 || key[3] >> wordBits & wordMask != expected {
                    continue
                }

            case afScanCode:
                if flags & kcScanCode == 0 || key[2] >> scanShift & byteMask != expected {
                    continue
                }

            case afChar, defaultCharacter:
                if flags & kcChar == 0 || character != expected {
                    continue
                }

            default:
                continue
        }

        id := int(le.Uint16(row[accelCmdOffset:]))
        menu := fidMenu

        var msg int

        switch style & commandStyle {
            case defaultCommand:
                msg = command

            case afSysCommand:
                msg = wmSysCommand
                menu = fidSysMenu

            case afHelp:
                msg = wmHelp

            default:
                continue
        }

        if p.disabledAccelerator(hwnd, menu, id) {
            return event{hwnd, wmNull}, true
        }

        return event{hwnd, msg, id, cmdSrcAccelerator}, true
    }

    return event{}, false
}

// disabledAccelerator inspects only the destination's menu tree. A popup
// may reuse the same command number without disabling the frame shortcut.
func (p *Presentation) disabledAccelerator(hwnd, menu, id int) bool {
    handle := p.children[pair{hwnd, menu}]

    if handle == nullHandle {
        return false
    }

    items := p.loadedMenus[handle]

    if handle == p.menuHWND {
        items = *p.actionBar()
    }

    sub, pos := findMenuItem(&items, id, true)

    return sub != nil && (*sub)[pos].style & misSeparator == 0 && (*sub)[pos].attributes & miaDisabled != 0
}

// acceleratorFrame resolves the active top-level frame. WinProcessDlg can
// suspend another frame in the same presentation. PM Reference III on
// WM_TRANSLATEACCEL stops the parent walk when it reaches a frame.
func (p *Presentation) acceleratorFrame() int {
    if p.modal != nil && p.modal.frame != nullHandle {
        return p.modal.frame
    }

    return p.frameHWND
}

// keyAccelerator looks up a host key in dialog, frame and queue order. An
// explicit WinTranslateAccel call instead uses the caller's selected table.
func (p *Presentation) keyAccelerator(key event, page int) (event, bool) {
    frame := p.acceleratorFrame()
    targets := []int{p.clientHWND, frame, nullHandle}

    if p.clientHWND == frame {
        targets = targets[1:]
    }

    for _, hwnd := range targets {
        table := p.tables[p.accels[hwnd]]
        target := hwnd

        if target == nullHandle {
            target = frame
        }

        if msg, ok := p.translateAccelerator(target, table, key, page); ok {
            return msg, true
        }
    }

    return event{}, false
}

// postAccelerator consumes a disabled shortcut and routes system commands
// to the frame. Other host commands follow normal client ownership.
func (m *Machine) postAccelerator(msg event, target int) {
    if msg[1] == wmNull {
        return
    }

    if msg[1] == wmSysCommand && target == m.clientHWND {
        target = m.acceleratorFrame()
    }

    msg[0] = target

    m.post(msg)
}
