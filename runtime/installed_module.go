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

// loadInstalledModule returns the HMODULE and OS/2 status for a named
// guest DLL on the selected C: drive. An optional failure buffer receives
// the name of a DLL that declined initialization.
func (m *Machine) loadInstalledModule(name string, failure, capacity int) (int, int) {
    const initFailed = 0 // A DLL initialization routine returns FALSE on failure.

    if m.process.boot == nil {
        return nullHandle, rcModuleNotFound
    }

    if failure != nullPointer && capacity != noFailureBytes &&
        !m.guestBuffer(failure, min(capacity, guestPathBytes), writeAccess) {
        return nullHandle, rcInvalidAddress
    }

    name = strings.ToUpper(name)

    if !strings.HasSuffix(name, ".DLL") {
        name += ".DLL"
    }

    boot := m.process.boot
    path := m.librarySearch()
    requested := guestModuleKey(name)
    provider := m.Drive.installedInterpreter(requested, path)

    if provider != "" {
        name = provider + ".DLL"
    }

    key := m.Drive.installedFile(name, path)

    if key == "" || !guestPathFits(key) {
        return nullHandle, rcModuleNotFound
    }

    leaf := key[strings.LastIndexByte(key, '\\') + 1:]
    stem := guestModuleKey(leaf)

    if stem == "" || systemLibraryNames()[stem] && stem != provider || boot.loader.loaded[stem] != nil {
        return nullHandle, rcModuleNotFound
    }

    planned, err := m.planModule(key, leaf, path)

    if err != nil {
        if m.Trace != nil {
            fmt.Fprintf(m.Trace, "Cannot load %s: %v\n", key, err)
        }

        return nullHandle, rcBadEXEFormat
    }

    previous := boot.loader
    originalObjects := len(m.Image.objects)
    added := planned.libraries[len(m.Image.libraries):]

    if !m.mapLibraries(added) {
        return nullHandle, rcNotEnoughMemory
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
    m.installFarImports(planned.farImports)

    for _, lib := range added {
        if !m.bindImageData(lib.image) {
            return nullHandle, rcNotEnoughMemory
        }
    }

    for _, lib := range added {
        if lib.image.entry != nullPointer && m.invoke(lib.image.entry, lib.handle, nullHandle) == initFailed {
            if failure != nullPointer && capacity > 0 {
                m.writePath(failure, capacity, lib.name)
            }

            return nullHandle, rcInitRoutineFailed
        }
    }

    accepted = true

    if provider == reginaLibrary {
        return m.moduleHandle(requested), rcOK
    }

    return added[len(added) - 1].handle, rcOK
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
        //the process owns the system call selector even if this DLL requested it first
        if previous.aliases[base] == nullHandle && m.segments[base] != slot {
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
// Include selectors and far calls issued at run time. New I/O hooks
// still require process startup.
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
    next.farImports = m.liveFarImports()
    next.imports = make([]string, len(m.imports))

    if selector := m.segments[traps]; selector != nullHandle {
        next.aliases[traps] = selector
    }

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
