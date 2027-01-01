package pm

import "fmt"

// somProcedure reserves one system-call stub in the guest's executable
// trap table. Only its address, never the host callback, enters guest memory.
func (m *Machine) somProcedure(name string, call importHandler) int {
    address := m.procedureAddress(&flatExport{
        key:  "SOM." + name,
        name: name,
        call: call,
    })

    check(address != nullPointer, "cannot allocate SOM callback %s", name)

    return address
}

// somHook returns a writable guest variable holding the current callback.
// Libraries may save it, install a replacement and delegate to the original.
func (m *Machine) somHook(name string, call importHandler) int {
    hooks := m.somState().hooks

    if cell := hooks[name]; cell != nullPointer {
        return cell
    }

    cell := m.somStorage(dwordBytes)
    procedure := m.somProcedure(name, call)
    hooks[name] = cell

    m.words(cell, procedure)

    return cell
}

// somClassInitFuncName returns the class initialization name hook.
func (m *Machine) somClassInitFuncName(_ params) int {
    return m.somHook("SOMClassInitFuncName", (*Machine).somDefaultInitName)
}

// somDefaultInitName returns the conventional DLL initialization export.
func (m *Machine) somDefaultInitName(_ params) int {
    state := m.somState()

    if state.initializer == nullPointer {
        state.initializer = m.somString([]byte("SOMInitModule"))
    }

    return state.initializer
}

// somDeleteModule returns the replaceable DLL release hook.
func (m *Machine) somDeleteModule(_ params) int {
    return m.somHook("SOMDeleteModule", (*Machine).dosFreeModule)
}

// somError returns the replaceable SOM error handler.
func (m *Machine) somError(_ params) int {
    return m.somHook("SOMError", (*Machine).somDefaultError)
}

// somDefaultError reports the guest's SOM source location at the process
// fault boundary when no guest error handler has replaced the default.
func (m *Machine) somDefaultError(p params) int {
    panic(fmt.Errorf("SOM error %d at %s line %d", p[0], m.text(p[1]), p[2]))
}

// somFree returns the guest memory release hook.
func (m *Machine) somFree(_ params) int {
    return m.somHook("SOMFree", (*Machine).somRelease)
}

// somRelease recycles a caller-owned ID cell. The interned record and
// all other references to the same name remain valid.
func (m *Machine) somRelease(p params) int {
    state := m.somState()
    id := p[0]

    if state.handles[id] {
        delete(state.handles, id)

        state.unused = append(state.unused, id)

        m.words(id, nullPointer)
    }

    return rcOK
}

// somLoadModule returns the replaceable class library loader hook.
func (m *Machine) somLoadModule(_ params) int {
    return m.somHook("SOMLoadModule", (*Machine).somLoadClassLibrary)
}

// somLoadClassLibrary loads an OS/2 DLL through the guest's module search
// path and calls its requested class initializer. No host library is opened.
func (m *Machine) somLoadClassLibrary(p params) int {
    const (
        className = iota
        filename
        procedure
        major
        minor
        handle
    )

    if !m.guestBuffer(p[handle], dwordBytes, writeAccess) {
        return rcInvalidAddress
    }

    if rc := m.dosLoadModule(params{nullPointer, noFailureBytes, p[filename], p[handle]}); rc != rcOK {
        return rc
    }

    h := m.word(p[handle])
    name := p[procedure]

    if name == nullPointer {
        name = m.invoke(m.word(m.somClassInitFuncName(params{})))
    }

    slot := m.reg(sp) - dwordBytes

    if !m.guestBuffer(slot, dwordBytes, writeAccess) {
        return rcInvalidAddress
    }

    if rc := m.dosQueryProcAddr(params{h, lookupByName, name, slot}); rc != rcOK {
        return rc
    }

    m.invoke(m.word(slot), p[major], p[minor], p[className])

    return rcOK
}
