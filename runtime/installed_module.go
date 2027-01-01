package pm

import (
    "fmt"
    "maps"
    "slices"
    "strings"

    "pmanywhere/internal/hostfile"
)

// librarySearch combines the process-specific extensions with the boot
// LIBPATH in the search order used by the installed guest loader.
func (m *Machine) librarySearch() string {
    return strings.Join([]string{m.process.extPath[0], m.process.boot.libpath, m.process.extPath[1]}, ";")
}

// loadInstalledModule resolves an explicit DosLoadModule request inside
// the opted-in C: drive. Never inspect, map or initialize adjacent DLLs
// unless a checked LX import or the guest names them.
func (m *Machine) loadInstalledModule(name string, output, failure, capacity int) int {
    const initFailed = 0 // A DLL initialization routine returns FALSE on failure.

    if !m.guestBuffer(output, dwordBytes, writeAccess) ||
        failure != nullPointer && capacity != 0 && !m.guestBuffer(failure, min(capacity, guestPathBytes), writeAccess) {
        return rcInvalidAddress
    }

    name = strings.ToUpper(name)

    if !strings.HasSuffix(name, ".DLL") {
        name += ".DLL"
    }

    boot := m.process.boot
    path := m.librarySearch()
    key := m.Drive.installedFile(name, path)

    if key == "" || !guestPathFits(key) {
        return rcModuleNotFound
    }

    leaf := key[strings.LastIndexByte(key, '\\') + 1:]
    stem := guestModuleKey(leaf)

    if stem == "" || systemLibraryNames()[stem] || boot.loader.loaded[stem] != nil {
        return rcModuleNotFound
    }

    planned, err := m.planModule(key, leaf, path)

    if err != nil {
        if m.Trace != nil {
            fmt.Fprintf(m.Trace, "Cannot load %s: %v\n", key, err)
        }

        return rcBadEXEFormat
    }

    previous := boot.loader
    originalObjects := len(m.Image.objects)
    added := planned.libraries[len(m.Image.libraries):]

    if !m.mapLibraries(added) {
        return rcNotEnoughMemory
    }

    //initializers may call DosLoadModule themselves, including on a dependency
    accepted := false

    defer func() {
        if !accepted {
            m.discardLibraries(previous, originalObjects)
        }
    }()

    boot.loader = planned
    m.Image.libraries = planned.libraries
    m.Image.aliases = planned.aliases

    m.installAliases(m.Image, previous.aliases)
    m.appendImports(planned.imports[len(m.imports):])

    for _, lib := range added {
        if lib.image.entry != nullPointer && m.invoke(lib.image.entry, lib.handle, nullHandle) == initFailed {
            if failure != nullPointer && capacity > 0 {
                m.writePath(failure, capacity, lib.name)
            }

            return rcInitRoutineFailed
        }
    }

    m.words(output, added[len(added) - 1].handle)

    accepted = true

    return rcOK
}

// discardLibraries rolls back a failed initialization, including modules
// loaded recursively during the attempt. System API traps are process-wide
// and must keep any addresses already returned by DosQueryProcAddr.
func (m *Machine) discardLibraries(previous linker, originalObjects int) {
    added := m.Image.objects[originalObjects:]

    for _, obj := range added {
        if obj.reserved > 0 {
            delete(m.process.pages, obj.addr + len(obj.data) - obj.reserved)
        }

        uc(memUnmap(m.handle, uint64(obj.addr), uintptr(len(obj.data))))
    }

    clear(added)

    var empty [descriptorBytes]byte

    for base, slot := range m.Image.aliases {
        if previous.aliases[base] == nullHandle {
            m.write(gdt + slot, empty[:])
        }
    }

    m.Image.aliases = previous.aliases
    m.Image.objects = m.Image.objects[:originalObjects]
    m.Image.libraries = previous.libraries
    m.process.boot.loader = previous
}

// planModule relocates a DLL and its dependencies in a private copy of
// the link state. Object selectors can be installed before initialization.
// New I/O hooks and segmented API stubs still require process startup.
func (m *Machine) planModule(key, leaf, path string) (next linker, err error) {
    defer fault(&err)

    var views hostfile.Scope

    defer views.Close()

    data, err := m.Drive.fileView(key, &views)

    if err != nil {
        return linker{}, err
    }

    libraries, locations, err := m.Drive.installedLibraries(data, path, &views)

    if err != nil {
        return linker{}, err
    }

    libraries[leaf] = data
    locations[leaf] = key
    prev := &m.process.boot.loader
    next = *prev
    next.files = make(map[string][]byte)
    next.loaded = maps.Clone(prev.loaded)
    next.aliases = maps.Clone(prev.aliases)
    next.addresses = maps.Clone(prev.addresses)
    next.libraries = slices.Clone(prev.libraries)
    next.farImports = slices.Clone(prev.farImports)
    next.imports = make([]string, len(m.imports))

    //preserve addresses obtained through DosQueryProcAddr since the last load
    for i, slot := range m.imports {
        next.imports[i] = slot.key
        next.addresses[slot.key] = m.boundEntryAddress(i, slot.flatExport)
    }

    for name, contents := range libraries {
        stem := guestModuleKey(name)

        if next.loaded[stem] == nil {
            next.files[stem] = contents
        }
    }

    check(len(next.files) + len(next.loaded) <= maxGuestLibraries, "too many guest libraries")

    next.liveSegments = m.segments

    next.loadLibrary(guestModuleKey(leaf))

    next.liveSegments = nil

    check(len(next.farImports) == len(prev.farImports), "late segmented API imports are unsupported")

    for i := len(prev.libraries); i < len(next.libraries); i++ {
        lib := &next.libraries[i]
        lib.name = locations[strings.TrimPrefix(lib.name, "C:\\")]

        check(lib.name != "" && guestPathFits(lib.name), "invalid library location")
        check(!lib.image.portIO, "late port access is unsupported")
    }

    next.files = nil

    return next, nil
}

// mapLibraries publishes new LX objects only after all guest mappings
// succeed. Roll back incomplete mappings without disturbing earlier code.
func (m *Machine) mapLibraries(libraries []library) bool {
    var mapped []object

    for _, lib := range libraries {
        for _, obj := range lib.image.objects {
            rc := memMap(m.handle, uint64(obj.addr), uintptr(len(obj.data)), uint32(obj.flags & objectAccessMask))

            if rc != ucSuccess {
                for _, old := range mapped {
                    uc(memUnmap(m.handle, uint64(old.addr), uintptr(len(old.data))))
                }

                return false
            }

            m.write(obj.addr, obj.data)

            mapped = append(mapped, obj)
        }
    }

    m.Image.objects = append(m.Image.objects, mapped...)

    return true
}

// appendImports binds new trap slots in place. Existing addresses and
// audit counters remain valid across calls to DosLoadModule.
func (m *Machine) appendImports(keys []string) {
    m.glFast.whitelist = nil
    m.glFast.enabled = false
    m.procedures = nil

    for _, key := range keys {
        spec := importSpec(key)
        slot := boundImport{flatExport: spec}
        index := len(m.imports)

        if m.audit != nil {
            slot.counter = m.audit.addDynamic(spec)
        }

        m.imports = append(m.imports, slot)
        m.canOpenModal = m.canOpenModal || spec.flags & mayOpenModal != 0

        if spec.flags & defaultWindowProc != 0 && m.defaultProc == nullPointer {
            m.defaultProc = trapAddress(index)
        }

        m.installAPIThunk(index)
    }
}
