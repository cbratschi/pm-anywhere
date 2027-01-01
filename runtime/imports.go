package pm

import (
    "fmt"
    "strconv"
    "strings"
)

// importHandler is a method expression shared by all guests. Only the
// caller supplies the machine, its virtual addresses and the stack words.
type importHandler func(*Machine, params) int

// exportFlags describes binding side effects and optional audit events.
// These flags never select the implementation of an imported procedure.
type exportFlags uint16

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
    moduleHandleLookup
    procedureLookup
    exportedData    // A loader query returns a guest data address instead of an instruction stub.
    fullWordResult  // All ULONG values are data, including the wait sentinel on 32-bit hosts.
    restoresContext // A guest exception handler can replace the trap's return IP and stack.
)

// flatExport is an immutable 32-bit system entry. The key preserves the
// canonical module and ordinal when the guest requests a procedure by name.
type flatExport struct {
    key     string
    ordinal int // Published module ordinal, shared by explicit library aliases.
    name    string
    call    importHandler
    flags   exportFlags
    firstPS bool // The first argument is a presentation-space handle.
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
    firstPS bool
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

// withPS marks entries whose first parameter is an HPS. Other exports
// of the same module may take a device, bitmap, palette or anchor instead.
func (module exportModule) withPS() exportModule {
    module.firstPS = true

    return module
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
        firstPS: module.firstPS,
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

// externalFunction registers an SAA utility by name without assigning an
// invented ordinal. Dynamic lookup and the flat trap share the same key.
func (module exportModule) externalFunction(name string, call importHandler) {
    symbol := strings.ToUpper(name)

    module.installName(symbol, &flatExport{
        key:  module.prefix + symbol,
        name: name,
        call: call,
    })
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

// dataBinding retains a checked LX relocation for a system variable.
// The addend includes any displacement relative to the referencing instruction.
type dataBinding struct {
    destination int
    addend      int
    symbol      *flatExport
}

// bindImageData resolves system variables after the CPU and process heap
// exist, before any DLL initializer can read them. Dynamic lookups use the
// same guest addresses. A failed allocation aborts the load.
func (m *Machine) bindImageData(im *Image) bool {
    if im.localInfo {
        m.enableLocalInfo()
    }

    for _, binding := range im.dataBindings {
        address := binding.symbol.call(m, params{})

        if address == nullPointer {
            return false
        }

        m.words(binding.destination, address + binding.addend)
    }

    return true
}

// invoke calls the prelinked method. Auditing counts attempts before any
// handler that might suspend, enter a callback or terminate the process.
func (slot *boundImport) invoke(m *Machine, p params) int {
    if slot.firstPS && m.Presentation != nil {
        if owner := m.spaceFrame(p[0]); owner != m.Presentation {
            defer m.enterFrame(owner)()
        }
    }

    if slot.counter != nil {
        return m.audit.observe(m, slot, p)
    }

    return slot.call(m, p)
}

// flatStubBytes is the x86 INT3 and RET pair. Slot zero in the trap page
// is the guest return sentinel. Keep the original additional safety margin
// before the separate 16-bit Pascal stubs at the end of the same segment.
const (
    flatStubBytes  = 2
    maxFlatImports = 32_000
    trapPageBytes  = tileBytes // One 64 KiB tile shared by the two ABIs.
)

// trapAddress converts a zero-based binding index into a guest address.
func trapAddress(index int) int {
    return traps + flatStubBytes * (index + 1)
}

// importIndex maps a flat INT3 to its binding. The return sentinel,
// trailing RET bytes and unassigned slots are never procedure entries.
func (m *Machine) importIndex(addr int) (int, bool) {
    offset := addr - traps
    index := offset / flatStubBytes - 1

    return index, offset % flatStubBytes == 0 && uint(index) < uint(len(m.imports))
}

// importAt returns the prelinked handler for a validated trap or nil.
func (m *Machine) importAt(addr int) *boundImport {
    index, ok := m.importIndex(addr)

    if !ok {
        return nil
    }

    return &m.imports[index]
}

// bindImports links system references in LX order, retaining unknown
// keys for diagnostics and far references for DosFlatToSel. It returns
// the combined startup requirements of the bound procedures.
func (m *Machine) bindImports(keys []string) exportFlags {
    var flags exportFlags

    check(len(keys) <= maxFlatImports, "too many imports")

    m.imports = make([]boundImport, len(keys))
    m.glFast.whitelist = nil
    m.glFast.enabled = false
    m.procedures = nil
    m.defaultProc = nullPointer

    for index, key := range keys {
        spec := importSpec(key)
        m.imports[index] = boundImport{flatExport: spec}
        flags |= spec.flags

        if spec.flags & defaultWindowProc != 0 && m.defaultProc == nullPointer {
            m.defaultProc = trapAddress(index)
        }
    }

    return flags
}

// importSpec retains an unresolved LX symbol until its first actual call.
func importSpec(key string) *flatExport {
    if spec := exports.resolve(key); spec != nil {
        return spec
    }

    return &flatExport{
        key:  key,
        name: key,
        call: (*Machine).unsupportedImport,
    }
}

// unsupportedImport preserves the original LX key when a guest attempts
// to call an unresolved import through a flat trap.
func (m *Machine) unsupportedImport(_ params) int {
    panic(fmt.Errorf("unsupported OS/2 API: %s", m.LastAPI))
}

// systemExport resolves an allowlisted guest system procedure without
// allocating an interrupt stub for type-only queries.
func (m *Machine) systemExport(p params) *flatExport {
    module := systemModules[p[0]]

    if module == "" {
        return nil
    }

    if p[1] != lookupByName {
        return exports.byOrdinal[module + "." + strconv.Itoa(p[1])]
    }

    return exports.byName[module + "." + strings.ToUpper(m.text(p[2]))]
}

// farExportKey resolves a system ordinal or name in the segmented registry.
// The loader returns a flat address for conversion through DosFlatToSel.
func (m *Machine) farExportKey(p params) string {
    prefix := systemModules[p[0]] + "."

    if p[1] != lookupByName {
        key := prefix + strconv.Itoa(p[1])

        if segmented[key].call != nil {
            return key
        }

        return ""
    }

    name := m.text(p[2])

    for key, spec := range segmented {
        if strings.HasPrefix(key, prefix) && strings.EqualFold(name, spec.name) {
            return key
        }
    }

    return ""
}

// systemProcedure reuses the first static or dynamic slot for an export.
// Index existing slots only on the first dynamic query. No guest receives
// a host function address, including when the import table grows.
func (m *Machine) systemProcedure(p params) int {
    spec := m.systemExport(p)

    if spec == nil {
        key := m.farExportKey(p)

        if key == "" {
            return rcProcNotFound
        }

        for _, slot := range m.imports {
            if slot.key == key {
                return m.writeProcedure(slot.flatExport, p[3])
            }
        }

        //a segmented procedure must never interpret a flat argument frame
        spec = &flatExport{key: key, name: segmented[key].name, call: (*Machine).unsupportedImport}
    }

    if spec.flags & exportedData != 0 {
        addr := spec.call(m, params{})

        if addr == nullPointer {
            return rcNotEnoughMemory
        }

        m.words(p[3], addr)

        return rcOK
    }

    return m.writeProcedure(spec, p[3])
}

// writeProcedure writes a stable flat guest trap for a dynamically resolved
// export or callback. An exhausted trap table leaves the output untouched.
func (m *Machine) writeProcedure(spec *flatExport, output int) int {
    addr := m.procedureAddress(spec)

    if addr == nullPointer {
        return rcNotEnoughMemory
    }

    m.words(output, addr)

    return rcOK
}

// procedureAddress returns a stable guest-only address for an import or
// system callback, or NULL when the flat trap table is full.
func (m *Machine) procedureAddress(spec *flatExport) int {
    if m.procedures == nil {
        m.procedures = make(map[*flatExport]int, len(m.imports))

        for index, slot := range m.imports {
            if m.procedures[slot.flatExport] == nullPointer {
                m.procedures[slot.flatExport] = m.boundEntryAddress(index, slot.flatExport)
            }
        }
    }

    addr := m.procedures[spec]

    if addr == nullPointer {
        if len(m.imports) >= maxFlatImports {
            return nullPointer
        }

        slot := boundImport{flatExport: spec}

        if m.audit != nil {
            slot.counter = m.audit.addDynamic(spec)
        }

        index := len(m.imports)
        addr = m.boundEntryAddress(index, spec)
        m.imports = append(m.imports, slot)

        if m.Image != nil && m.handle != 0 && addr != trapAddress(index) {
            m.installAPIThunk(index)
        }

        m.procedures[spec] = addr

        if spec.flags & defaultWindowProc != 0 {
            m.defaultProc = addr
        }
    }

    return addr
}
