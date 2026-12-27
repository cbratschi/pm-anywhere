package pm

import (
    "strconv"
    "strings"
)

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

// exportFlags describes binding side effects and optional audit events.
// These flags never select the implementation of an imported procedure.
type exportFlags uint8

// startsSession retains an executable for a new guest. Guard modal entry
// even for dynamically resolved procedures. The remaining flags identify
// the default window procedure and the small set of audited argument shapes.
const (
    startsSession exportFlags = 1 << iota
    mayOpenModal
    defaultWindowProc
    messageCall
    itemMessageCall
    moduleLookup
    procedureLookup
)

// flatExport is an immutable 32-bit system entry. The key preserves the
// canonical module and ordinal when the guest requests a procedure by name.
type flatExport struct {
    key     string
    ordinal int // Published module ordinal, shared by explicit library aliases.
    name    string
    call    importHandler
    flags   exportFlags
}

// exportCatalog indexes the same entries by LX ordinal and qualified name.
// Only the registry initializer writes to the maps. Guest DLLs use the LX
// linker and have their own case-sensitive names and addresses.
type exportCatalog struct {
    byOrdinal map[string]*flatExport
    byName    map[string]*flatExport
}

// newExportCatalog allocates independent indexes for one registry.
func newExportCatalog() exportCatalog {
    return exportCatalog{
        byOrdinal: make(map[string]*flatExport),
        byName:    make(map[string]*flatExport),
    }
}

// exportModule qualifies registry entries with a single OS/2 module name.
type exportModule struct {
    catalog exportCatalog
    prefix  string
}

// module returns a writer for one module in the catalog.
func (c exportCatalog) module(name string) exportModule {
    check(
        name != "" && name == strings.ToUpper(name) && !strings.Contains(name, "."),
        "invalid system module %q",
        name,
    )

    return exportModule{catalog: c, prefix: name + "."}
}

// add registers a published ordinal and returns the descriptor so a library
// alias can share its identity, implementation and binding traits.
func (module exportModule) add(
    ordinal int,
    name string,
    call importHandler,
    flags ...exportFlags,
) *flatExport {
    spec := &flatExport{
        key:     module.prefix + strconv.Itoa(ordinal),
        ordinal: ordinal,
        name:    name,
        call:    call,
    }

    for _, flag := range flags {
        spec.flags |= flag
    }

    module.install(spec)

    return spec
}

// install shares an export across explicit module aliases. Named imports
// accept the DOS32, WIN32 and PRF32 spellings used by OS/2 toolchains.
func (module exportModule) install(spec *flatExport) {
    check(spec != nil, "missing export in %s", module.prefix)

    key := module.prefix + strconv.Itoa(spec.ordinal)

    check(
        spec.ordinal > 0 && spec.call != nil && spec.name != "",
        "incomplete export %s",
        key,
    )
    check(
        module.catalog.byOrdinal[key] == nil && segmented[key].call == nil,
        "duplicate export %s",
        key,
    )

    name := strings.ToUpper(spec.name)

    module.installName(name, spec)

    for _, prefix := range []string{"DOS", "WIN", "PRF"} {
        if suffix, ok := strings.CutPrefix(name, prefix); ok {
            module.installName(prefix + "32" + suffix, spec)

            break
        }
    }

    module.catalog.byOrdinal[key] = spec
}

// installName rejects case and alias collisions within the same module.
func (module exportModule) installName(name string, spec *flatExport) {
    key := module.prefix + name

    check(module.catalog.byName[key] == nil, "ambiguous system export %s", key)

    module.catalog.byName[key] = spec
}

// resolve looks up a qualified LX key without scanning unrelated modules.
func (c exportCatalog) resolve(key string) *flatExport {
    if spec := c.byOrdinal[key]; spec != nil {
        return spec
    }

    return c.byName[strings.ToUpper(key)]
}

// boundImport is a single process-local slot. The optional counter belongs
// to the current observation. The shared export never captures a machine.
type boundImport struct {
    *flatExport
    counter *Import
}

// flatStubBytes is the x86 INT3 and RET pair. Slot zero in the trap page
// is the guest return sentinel. Keep the original additional safety margin
// before the separate 16-bit Pascal stubs at the end of the same segment.
const (
    flatStubBytes  = 2
    maxFlatImports = 32_000
    trapPageBytes  = tileBytes // One 64 KiB tile shared by the two ABIs.
)
