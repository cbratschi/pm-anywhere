package pm

// pmProcessID and pmThreadID are the principal identifiers reported
// for window and queue ownership inside the isolated PM session.
const (
    pmProcessID = 1
    pmThreadID  = 1
)

// winAlarm records a valid session alarm for the host notification loop.
func (m *Machine) winAlarm(p params) int {
    const alarmCount = 13 // WA_CWINALARMS

    if p[0] != hwndDesktop || p[1] < 0 || p[1] >= alarmCount {
        return pmFalse
    }

    //zero marks an empty alarm slot
    m.alarm = p[1] + 1

    return pmTrue
}

// pcCodePage is the original IBM PC encoding used by US PM applications.
const pcCodePage = 437

// queueEncoding returns the PM keyboard and control code page. DOS files
// use the process encoding. The VIO display has its own fixed OEM page.
func (m *Machine) queueEncoding() int {
    return m.callerInput().encoding()
}

// encoding supplies the session default until this queue selects CP437.
func (input *queueInput) encoding() int {
    if input.queuePage == pcCodePage {
        return pcCodePage
    }

    return guestCodePage
}

// winQueryCp returns the code page of the session's PM message queue.
// A null handle denotes the calling thread's queue.
func (m *Machine) winQueryCp(p params) int {
    input := m.queueForInput(p[0])

    if input == nil {
        return m.pmFailure(pmerrInvalidHMQ)
    }

    return input.encoding()
}

// winQueryCpList reports the total count of PM queue encodings. The caller's
// capacity counts ULONG entries. A size query writes nothing.
func (m *Machine) winQueryCpList(p params) int {
    pages := [...]int{guestCodePage, pcCodePage}
    count := min(len(pages), p[1])

    if count > 0 {
        if p[2] == nullPointer {
            return m.pmFailure(pmerrParameterRange)
        }

        m.words(p[2], pages[:count]...)
    }

    return len(pages)
}

// winSetCp selects the encoding for subsequent PM input and control text.
// Invalid handles and unavailable pages leave the previous choice intact.
func (m *Machine) winSetCp(p params) int {
    input := m.queueForInput(p[0])

    if input == nil {
        return m.pmFailure(pmerrInvalidHMQ)
    }

    if p[1] != guestCodePage && p[1] != pcCodePage {
        return m.pmFailure(pmerrResourceNotFound)
    }

    input.queuePage = p[1]

    return pmTrue
}

// winQueryObjectWindow returns the PM object-window handle.
func (m *Machine) winQueryObjectWindow(_ params) int {
    return hwndObject
}

// winQueryDesktopWindow returns the guest desktop handle.
func (m *Machine) winQueryDesktopWindow(_ params) int {
    return hwndDesktop
}

// winGetErrorInfo consumes the active PM error and returns its guest detail block.
func (m *Machine) winGetErrorInfo(_ params) int {
    return m.takePMError(true)
}

// winGetLastError consumes the active PM error identifier without allocating a detail
// block.
func (m *Machine) winGetLastError(_ params) int {
    return m.takePMError(false)
}

// winFreeErrorInfo releases only error records allocated by this session.
func (m *Machine) winFreeErrorInfo(p params) int {
    return guestBool(m.pmErrors.blocks[p[0]] && m.freePages(p[0]) == rcOK)
}

// winCompareStrings compares guest strings using the requested locale options.
func (m *Machine) winCompareStrings(p params) int {
    return m.compareStrings(p)
}

// winLoadMessage loads a message resource into a bounded guest buffer.
func (m *Machine) winLoadMessage(p params) int {
    return m.loadTextResource(p, rtMessage)
}

// winLoadString copies a string resource in the current guest code page.
func (m *Machine) winLoadString(p params) int {
    return m.loadTextResource(p, rtString)
}

// winQuerySysValue reports live display levels and available object timers.
// Other values come from this guest's settings or the virtual PM defaults.
func (m *Machine) winQuerySysValue(p params) int {
    index := int(int32(p[1]))

    if p[0] > hwndDesktop {
        return pmFalse
    }

    if value, ok := m.services.systemValues[index]; ok {
        return value
    }

    if m.Presentation != nil {
        switch index {
            case svPointerLevel:
                return m.pointerLevel

            case svCursorLevel:
                return m.caret.hideLevel

            case svCTimers:
                return maxQueuedMessages - len(m.windowTimers)
        }
    }

    return systemValue(index)
}

// winSetSysValue changes a supported system setting for this machine only.
func (m *Machine) winSetSysValue(p params) int {
    return m.services.setSystemValue(p)
}

// winSetSysColors updates the private PM color table.
func (m *Machine) winSetSysColors(p params) int {
    return m.setSystemColors(p)
}

// winQuerySysColor resolves a signed system color index.
func (m *Machine) winQuerySysColor(p params) int {
    return m.systemColor(int(int32(p[1])))
}

// winGetSysBitmap returns a process-owned copy of a supported system
// bitmap. Each copy stays valid until the caller releases it with GpiDeleteBitmap.
func (m *Machine) winGetSysBitmap(p params) int {
    if p[0] != hwndDesktop {
        return m.pmFailure(pmerrInvalidHWND)
    }

    switch p[1] {
        case sbmpTreePlus, sbmpTreeMinus, sbmpComboDown, sbmpCheckBoxes:
            return m.copySystemBitmap(systemBitmapBase + p[1])
    }

    return m.pmFailure(pmerrResourceNotFound)
}

// winQueryAccelTable returns the accelerator table assigned to a window in its owner
// frame.
func (m *Machine) winQueryAccelTable(p params) int {
    return m.messageFrame(p[1]).accels[p[1]]
}

// winSetAccelTable attaches a table and records frame ownership for local resources.
func (m *Machine) winSetAccelTable(p params) int {
    if p[1] != nullHandle && m.tables[p[1]] == nil {
        return pmFalse
    }

    view := m.messageFrame(p[2])
    view.accels[p[2]] = p[1]

    if _, local := view.frameTables[p[1]]; local && p[2] == view.frameHWND {
        view.frameTables[p[1]] = true
    }

    return pmTrue
}

// winCreateAccelTable creates a guest accelerator table from packed entries.
func (m *Machine) winCreateAccelTable(p params) int {
    return m.createAccelerators(p)
}

// winDestroyAccelTable releases a valid accelerator table.
func (m *Machine) winDestroyAccelTable(p params) int {
    return m.destroyAccelerators(p)
}

// winCopyAccelTable writes accelerator entries to a caller-supplied buffer.
func (m *Machine) winCopyAccelTable(p params) int {
    return m.copyAccelerators(p)
}

// winLoadAccelTable loads an accelerator resource under caller ownership.
func (m *Machine) winLoadAccelTable(p params) int {
    source := m.dialogModule(p[1])

    if source == nil {
        return m.pmFailure(pmerrResourceNotFound)
    }

    return m.moduleAccelerator(source, p[2], false)
}

// winCreateMenu checks the packed length before reading the guest template. The
// application can free the storage as soon as this function returns.
func (m *Machine) winCreateMenu(p params) int {
    parent, address := p[0], p[1]

    if !m.messageFrame(parent).liveWindow(parent) {
        return m.pmFailure(pmerrInvalidHWND)
    }

    if !m.guestBuffer(address, dwordBytes, readAccess) {
        return nullHandle
    }

    size := m.word(address) & wordMask

    if size < menuHeaderBytes ||
        !m.guestBuffer(address, size, readAccess) {
        return nullHandle
    }

    return m.loadMenu(parent, m.read(address, size))
}

// winLoadMenu creates a WC_MENU owned by the supplied window. A subsequent
// WinSetParent can move the popup to the desktop without changing its owner.
func (m *Machine) winLoadMenu(p params) int {
    source := m.dialogModule(p[1])

    if source == nil || p[2] < 0 || p[2] > wordMask {
        return nullHandle
    }

    return m.loadMenu(p[0], source.Resource(rtMenu, p[2]))
}

// winPopupMenu opens an eligible guest popup with its requested selection and
// constraints.
func (m *Machine) winPopupMenu(p params) int {
    return m.postMenu(p)
}

// winCreateHelpInstance constructs a private Help Manager instance.
func (m *Machine) winCreateHelpInstance(p params) int {
    return m.createHelp(p[1])
}

// winAssociateHelpInstance associates an instance with a guest window.
func (m *Machine) winAssociateHelpInstance(p params) int {
    return m.associateHelp(p[0], p[1])
}

// winQueryHelpInstance finds the help association for a window.
func (m *Machine) winQueryHelpInstance(p params) int {
    return m.queryHelp(p[0])
}

// winDestroyHelpInstance releases a private Help Manager instance.
func (m *Machine) winDestroyHelpInstance(p params) int {
    return m.destroyHelp(p[0])
}

// localHelpHook accepts a nonnull help procedure in an existing guest queue without
// loading an external hook module.
func localHelpHook(p params) bool {
    return p[1] != nullHandle && p[2] == hkHelp && p[3] != nullPointer && p[4] == nullHandle
}

// winSetHook registers a queue-local help procedure or a shared desktop
// frame observer inside the requesting guest.
func (m *Machine) winSetHook(p params) int {
    if p[2] == hkSendMsg {
        return m.desktopSendHook(p, true)
    }

    if !localHelpHook(p) {
        return pmFalse
    }

    m.values[pair{p[1], helpHookProc}] = p[3]

    return pmTrue
}

// winReleaseHook removes the matching guest procedure and leaves unrelated hooks
// intact.
func (m *Machine) winReleaseHook(p params) int {
    if p[2] == hkSendMsg {
        return m.desktopSendHook(p, false)
    }

    key := pair{p[1], helpHookProc}

    if !localHelpHook(p) || m.values[key] != p[3] {
        return pmFalse
    }

    delete(m.values, key)

    return pmTrue
}
