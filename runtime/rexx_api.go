package pm

import (
    "slices"
    "strings"
)

// REXXSAA.H defines the two ULONGs of opaque system exit state, the
// registration flags, handler results and macrospace lookup status.
const (
    rexxUserBytes       = 2 * dwordBytes
    rexxStringBytes     = 2 * dwordBytes // RXSTRING has a byte length and a flat guest pointer.
    rxExitDroppable     = 0
    rxExitNondrop       = 1
    rxExitNotHandled    = 1
    rxExitRaiseError    = -1
    rxExitIsReg         = 1
    rxExitNotRegistered = 0
    rxExitBadEntry      = 1001
    rxMacroNotFound     = 2
)

// rexxExit stores a private snapshot of the caller's eight-byte user area.
// Each virtual process owns its registrations, including nondroppable DLLs.
type rexxExit struct {
    name    string
    handler rexxEntry
    user    [rexxUserBytes]byte
}

// rexxName reads a terminated guest identifier within its byte limit.
// Inaccessible and truncated strings are invalid, even if a prefix matches.
func (m *Machine) rexxName(address, limit int) string {
    raw, terminated, valid := m.unicodeUnits(address, limit + singleUnit, singleUnit)

    if !valid || !terminated {
        return ""
    }

    return decode(raw[:len(raw) - singleUnit])
}

// rexxRegistration checks an executable address or copies a DLL and export
// name. The DLL is resolved only when the interpreter calls the handler.
func (m *Machine) rexxRegistration(p params, callback bool) (rexxEntry, int) {
    if callback {
        if !m.guestBuffer(p[1], entryProbeBytes, executeAccess) {
            return rexxEntry{}, rexxBadExport
        }

        return rexxEntry{address: p[1]}, rcOK
    }

    module := m.rexxName(p[1], guestPathBytes)
    export := m.rexxName(p[2], rexxExportBytes)

    if module == "" {
        return rexxEntry{}, rexxBadModule
    }

    if export == "" {
        return rexxEntry{}, rexxBadExport
    }

    return rexxEntry{module: module, export: export}, rcOK
}

// rexxHandler resolves an entry inside this guest only. A system trap,
// a data export or a segmented gate cannot be called as an SAA function.
func (m *Machine) rexxHandler(entry rexxEntry) (int, int) {
    if entry.address != nullPointer {
        if !m.guestBuffer(entry.address, entryProbeBytes, executeAccess) {
            return nullPointer, rexxBadExport
        }

        return entry.address, rcOK
    }

    handle := m.moduleHandle(entry.module)

    if handle == nullHandle {
        var rc int

        handle, rc = m.loadInstalledModule(entry.module, nullPointer, noFailureBytes)

        if rc != rcOK {
            return nullPointer, rexxBadModule
        }
    }

    if m.Image == nil || handle < firstDLLHandle || handle - firstDLLHandle >= len(m.Image.libraries) {
        return nullPointer, rexxBadModule
    }

    library := m.Image.libraries[handle - firstDLLHandle].image
    address := library.rexxProcedure(entry.export)

    if address == nullPointer {
        address = library.rexxProcedure(strings.ToUpper(entry.export))
    }

    if !m.guestBuffer(address, entryProbeBytes, executeAccess) {
        return nullPointer, rexxBadExport
    }

    return address, rcOK
}

// rexxCallFunction adapts the OS/2 interpreter's internal REXXAPI.21 call
// to RexxFunctionHandler. The queue precedes the result in the callback.
// The handler returns a USHORT through the caller's separate status slot.
func (m *Machine) rexxCallFunction(p params) int {
    name, rc := m.registeredRexxFunction(p[0])

    if rc != rcOK {
        return rc
    }

    count, arguments, status, result, queue := p[1], p[2], p[3], p[4], p[5]

    if count < 0 || count > m.addressLimit() / rexxStringBytes ||
        count != 0 && !m.guestBuffer(arguments, count * rexxStringBytes, readAccess) ||
        !m.guestBuffer(result, rexxStringBytes, dataPermissions) ||
        !m.guestBuffer(status, wordBytes, writeAccess) {
        return rexxBadType
    }

    entry := m.services.rexx[name]

    var code int

    if handle := m.moduleHandle(entry.module); entry.address == nullPointer && utilityModule(handle) {
        //only the two utility libraries register SAA-compatible system functions
        spec := exports.byName[systemModules[handle] + "." + strings.ToUpper(entry.export)]

        if spec == nil {
            return rexxBadExport
        }

        code = spec.call(m, params{p[0], count, arguments, queue, result})
    } else {
        address, rc := m.rexxHandler(entry)

        if rc != rcOK {
            return rc
        }

        code = m.invoke(address, p[0], count, arguments, queue, result)
    }

    //a guest callback may free the caller's buffer
    if !m.guestBuffer(status, wordBytes, writeAccess) {
        return rexxBadType
    }

    m.putShort(status, code)

    return rcOK
}

// rexxRegisterExitExe registers an exit in the executable handler list.
func (m *Machine) rexxRegisterExitExe(p params) int {
    return m.registerREXXExit(p, true, p[2])
}

// rexxRegisterExitDll accepts both OS/2 drop authorities. Only the owning
// process can see the record and it may deregister either kind of handler.
func (m *Machine) rexxRegisterExitDll(p params) int {
    if p[4] != rxExitDroppable && p[4] != rxExitNondrop {
        return rxExitBadEntry
    }

    return m.registerREXXExit(p, false, p[3])
}

// registerREXXExit keeps one entry per name and module. A same-name
// handler in another list is registered with the RXEXIT_DUP warning.
func (m *Machine) registerREXXExit(p params, callback bool, user int) int {
    name := strings.ToUpper(m.rexxName(p[0], rexxNameBytes))
    handler, rc := m.rexxRegistration(p, callback)

    if name == "" || rc != rcOK {
        return rxExitBadEntry
    }

    exit := rexxExit{name: name, handler: handler}

    if user != nullPointer {
        if !m.guestBuffer(user, len(exit.user), readAccess) {
            return rxExitBadEntry
        }

        copy(exit.user[:], m.read(user, len(exit.user)))
    }

    for _, other := range m.services.rexxExits {
        if other.name == name {
            if strings.EqualFold(other.handler.module, handler.module) {
                return rexxDuplicate
            }

            rc = rexxDuplicate
        }
    }

    if len(m.services.rexxExits) >= rexxSlots {
        return rexxFull
    }

    m.services.rexxExits = append(m.services.rexxExits, exit)

    return rc
}

// findREXXExit prefers an executable handler in an unqualified query.
// Explicit module names select only a matching DLL registration.
func (m *Machine) findREXXExit(p params) (int, int) {
    const absent = -1 // No matching DLL registration.

    name := strings.ToUpper(m.rexxName(p[0], rexxNameBytes))
    module := m.rexxName(p[1], guestPathBytes)

    if name == "" || p[1] != nullPointer && module == "" {
        return absent, rxExitBadEntry
    }

    fallback := absent

    for index, exit := range m.services.rexxExits {
        if exit.name != name {
            continue
        }

        if strings.EqualFold(module, exit.handler.module) {
            return index, rcOK
        }

        if module == "" && fallback == absent {
            fallback = index
        }
    }

    if fallback == absent {
        return absent, rexxMissing
    }

    return fallback, rcOK
}

// rexxDeregisterExit removes the selected handler from this process.
func (m *Machine) rexxDeregisterExit(p params) int {
    index, rc := m.findREXXExit(p)

    if rc == rcOK {
        m.services.rexxExits = slices.Delete(m.services.rexxExits, index, index + 1)
    }

    return rc
}

// rexxQueryExit writes the USHORT registration flag and optional saved
// user bytes. Validate both output ranges before modifying either one.
func (m *Machine) rexxQueryExit(p params) int {
    if !m.guestBuffer(p[2], wordBytes, writeAccess) ||
        p[3] != nullPointer && !m.guestBuffer(p[3], rexxUserBytes, writeAccess) {
        return rxExitBadEntry
    }

    index, rc := m.findREXXExit(p)

    if rc == rexxMissing {
        m.putShort(p[2], rxExitNotRegistered)
    }

    if rc != rcOK {
        return rc
    }

    m.putShort(p[2], rxExitIsReg)

    if p[3] != nullPointer {
        //keep Go references in the registration table out of the CPU transfer
        user := m.services.rexxExits[index].user

        m.write(p[3], user[:])
    }

    return rcOK
}

// rexxCallExit passes the exit number, subfunction and original parameter
// block unchanged. Handler return values are signed LONGs.
func (m *Machine) rexxCallExit(p params) int {
    index, rc := m.findREXXExit(p)

    if rc == rexxMissing {
        return rxExitNotHandled
    }

    if rc != rcOK {
        return rxExitRaiseError
    }

    address, rc := m.rexxHandler(m.services.rexxExits[index].handler)

    if rc != rcOK {
        return rxExitRaiseError
    }

    return int(int32(m.invoke(address, p[2], p[3], p[4])))
}

// rexxQueryMacro reports the empty process-local macrospace. Leave the
// search position untouched on a miss. Interpreter DLLs providing their
// own macrospace bypass this entry point.
func (m *Machine) rexxQueryMacro(p params) int {
    return rxMacroNotFound
}
