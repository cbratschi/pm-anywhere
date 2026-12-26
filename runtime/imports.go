package pm

// importHandler is a Go entry point selected when the guest imports a symbol.
// Guest pointers remain offsets into the current machine's address space.
type importHandler func(*Machine, string, params) int

// handlerFor resolves hot imports once. Dynamic and uncommon APIs share the
// normal dispatcher, including its unsupported API diagnostics.
func handlerFor(api string) importHandler {
    switch api {
        case "DosRequestMutExSem", "DosReleaseMutExSem", "WinRequestMutExSem":
            return (*Machine).mutexCall

        case "DosGetInfoBlocks":
            return (*Machine).infoBlocks

        case "WinQueryWindowPtr", "WinQueryWindowULong", "WinQueryWindowProcess", "WinQueryWindowPos", "WinGetNextWindow":
            return (*Machine).pmAPI

        case "GpiBox", "GpiSetColor", "GpiMove", "GpiLine", "GpiBitBlt", "GpiCharStringAt":
            return (*Machine).graphicsAPI

        default:
            return (*Machine).dispatch
    }
}

// infoBlocks writes the current thread and process block addresses to guest memory.
func (m *Machine) infoBlocks(_ string, p params) int {
    addr := tib

    if m.workerID != 0 {
        addr = m.workerTIB
    }

    m.words(p[0], addr)
    m.words(p[1], pib)

    return 0
}

// mutexCall updates a virtual mutex's recursion count and closes named handles.
// Invalid handles return ERROR_INVALID_HANDLE. Unmatched releases return 288.
func (m *Machine) mutexCall(api string, p params) int {
    n, ok := m.mutex[p[0]]

    if !ok {
        return 6
    }

    if api == "DosRequestMutExSem" || api == "WinRequestMutExSem" {
        m.mutex[p[0]]++
    } else if api == "DosCloseMutExSem" {
        if m.semRefs[p[0]] > 0 {
            m.semRefs[p[0]]--
        } else {
            delete(m.mutex, p[0])

            for name, id := range m.mutexNames {
                if id == p[0] {
                    delete(m.mutexNames, name)
                }
            }
        }
    } else if n > 0 {
        m.mutex[p[0]]--
    } else {
        return 288
    }

    return 0
}
