package pm

import (
    "slices"
    "strings"

    "pmanywhere/internal/hostfile"
)

// lookupByName is the ordinal sentinel for named OS/2 procedure queries.
const lookupByName = 0

// noFailureBytes accompanies a null DosLoadModule failure-name buffer.
const noFailureBytes = 0

// dosCall1Module and its peers are stable virtual handles. Keep the dynamic
// allowlist separate from the static registry. No host library is loaded.
const (
    dosCall1Module = 0xff01
    helpModule     = 0xff02
    pmctlsModule   = 0xff03
    dosModule      = 0xff04
    pmwinModule    = 0xff05
    pmshapiModule  = 0xff06
    diveModule     = 0xff07
    tcpip32Module  = 0xff08
    so32DLLModule  = 0xff09
    tcp32DLLModule = 0xff0a
    rexxModule     = 0xff0b // SAA interpreter and services require a linked provider.
    rexxAPIModule  = 0xff0c
    somModule      = 0xff0d // System Object Model runtime.
    rexxUtilModule = 0xff0e // OS/2 external utilities, when an interpreter is linked.
    regUtilModule  = 0xff0f // Regina uses this module name for the same SAA functions.
)

// systemModules restricts dynamic OS/2 module probes to supported handles.
var systemModules = map[int]string{
    dosCall1Module: "DOSCALL1",
    helpModule:     "HELPMGR",
    pmctlsModule:   "PMCTLS",
    dosModule:      "DOSCALLS",
    pmwinModule:    "PMWIN",
    pmshapiModule:  "PMSHAPI",
    diveModule:     "DIVE",
    tcpip32Module:  "TCPIP32",
    so32DLLModule:  "SO32DLL",
    tcp32DLLModule: "TCP32DLL",
    rexxModule:     "REXX",
    rexxAPIModule:  "REXXAPI",
    somModule:      "SOM",
    rexxUtilModule: "REXXUTIL",
    regUtilModule:  "REGUTIL",
}

// moduleHandle resolves a virtual system DLL or an explicitly supplied LX
// library by its guest name. It never searches a host path or loads a file.
func (m *Machine) moduleHandle(name string) int {
    name = strings.ToUpper(name)

    if !strings.HasSuffix(name, ".DLL") {
        name += ".DLL"
    }

    if m.Image != nil {
        for _, lib := range m.Image.libraries {
            if name == lib.name || name == lib.name[strings.LastIndexByte(lib.name, '\\') + 1:] {
                return lib.handle
            }
        }
    }

    for handle, module := range systemModules {
        if name == module + ".DLL" || name == systemLibraryPath(module) {
            if utilityModule(handle) && !m.useRexxUtilities(name) {
                return nullHandle
            }

            if rexxSymbols[module] != nil && !m.useREXXServices(handle) && m.rexxProvider() == nil {
                return nullHandle
            }

            return handle
        }
    }

    //a PMWP probe requires shell associations beyond the static object APIs
    return nullHandle
}

// dosLoadModule pins a system module, returns an existing guest handle
// or loads a library from the explicitly selected guest system drive.
// The optional failure buffer and its byte count precede the module name.
func (m *Machine) dosLoadModule(p params) int {
    if p[3] == nullPointer {
        return rcInvalidParameter
    }

    if !m.guestBuffer(p[3], dwordBytes, writeAccess) {
        return rcInvalidAddress
    }

    name := m.pathText(p[2])
    handle := m.moduleHandle(name)

    if handle == nullHandle && m.process.boot != nil {
        var rc int

        handle, rc = m.loadInstalledModule(name, p[0], p[1])

        if rc != rcOK {
            return rc
        }
    }

    if handle == nullHandle {
        return rcModuleNotFound
    }

    if systemModules[handle] != "" {
        if m.process.loadedModules == nil {
            m.process.loadedModules = make(map[int]bool)
        }

        m.process.loadedModules[handle] = true
    }

    m.words(p[3], handle)

    return rcOK
}

// moduleLoaded distinguishes a permitted module from one already used by
// the executable, a linked DLL or an earlier successful DosLoadModule call.
func (m *Machine) moduleLoaded(handle int) bool {
    if handle == nullHandle {
        return false
    }

    name := systemModules[handle]

    if name == "" || m.process.loadedModules[handle] || slices.Contains(m.Image.Modules, name) {
        return true
    }

    for _, lib := range m.Image.libraries {
        if lib.image != nil && slices.Contains(lib.image.Modules, name) {
            return true
        }
    }

    return false
}

// dosQueryModuleHandle returns an existing HMODULE without loading the
// requested name. A failed probe leaves the caller's output untouched.
func (m *Machine) dosQueryModuleHandle(p params) int {
    if p[1] == nullPointer {
        return rcInvalidParameter
    }

    handle := m.moduleHandle(m.pathText(p[0]))

    if !m.moduleLoaded(handle) {
        return rcInvalidName
    }

    m.words(p[1], handle)

    return rcOK
}

// dosQueryModuleName copies a system or guest module path to the caller's buffer.
func (m *Machine) dosQueryModuleName(p params) int {
    name := m.Name

    if module := systemModules[p[0]]; module != "" {
        name = systemLibraryPath(module)
    } else if p[0] >= firstDLLHandle {
        if p[0] - firstDLLHandle >= len(m.Image.libraries) {
            return rcInvalidHandle
        }

        name = m.Image.libraries[p[0] - firstDLLHandle].name
    }

    _, rc := m.writePath(p[2], p[1], name)

    return rc
}

// dosFreeModule checks the handle and keeps prelinked modules pinned until exit.
func (m *Machine) dosFreeModule(p params) int {
    if systemModules[p[0]] != "" {
        return rcOK
    }

    // Prelinked modules are pinned until the process exits.
    if p[0] < firstDLLHandle || p[0] - firstDLLHandle >= len(m.Image.libraries) {
        return rcInvalidHandle
    }

    return rcOK
}

// dosQueryProcAddr returns a bound system trap or the exact address of a guest DLL
// export.
func (m *Machine) dosQueryProcAddr(p params) int {
    if p[3] == nullPointer {
        return rcInvalidParameter
    }

    if !m.guestBuffer(p[3], dwordBytes, writeAccess) {
        return rcInvalidAddress
    }

    if p[0] == rexxModule || p[0] == rexxAPIModule && !m.useREXXServices(p[0]) {
        address := m.rexxQuery(p)

        if address == nullPointer {
            return rcProcNotFound
        }

        if p[0] == rexxModule && m.systemExport(p) != nil {
            return m.systemProcedure(p)
        }

        m.words(p[3], address)

        return rcOK
    }

    if systemModules[p[0]] != "" {
        return m.systemProcedure(p)
    }

    if p[0] < firstDLLHandle || p[0] - firstDLLHandle >= len(m.Image.libraries) {
        return rcInvalidHandle
    }

    lib := m.Image.libraries[p[0] - firstDLLHandle].image
    ord := p[1]

    if ord == lookupByName {
        ord = lib.names[m.text(p[2])]
    }

    address := lib.export(ord)

    if address == nullPointer {
        return rcProcNotFound
    }

    m.words(p[3], address)

    return rcOK
}

// dosQueryProcType distinguishes 16-bit and 32-bit guest exports without allocating a
// new trap.
func (m *Machine) dosQueryProcType(p params) int {
    return m.queryProcType(p)
}

// dosQueryAppType inspects the requested virtual file without loading it.
// Unqualified names are searched in the current directory and guest PATH.
// Failed probes leave the caller's flags untouched.
func (m *Machine) dosQueryAppType(p params) int {
    if p[0] == nullPointer || !m.guestBuffer(p[1], dwordBytes, writeAccess) {
        return rcInvalidAddress
    }

    path, rc := m.applicationPath(m.pathText(p[0]))

    if rc != rcOK {
        return rc
    }

    if service, ok := m.systemResource(path); ok && service.flags != 0 {
        m.words(p[1], service.flags)

        return rcOK
    }

    var views hostfile.Scope

    defer views.Close()

    image, err := m.programImage(path, &views)

    if err != nil {
        return rcReadFault
    }

    flags, err := lxAppType(image)

    if err != nil {
        return rcInvalidEXESignature
    }

    m.words(p[1], flags)

    return rcOK
}

// dosGetResource writes the mapped address of a typed LX resource.
func (m *Machine) dosGetResource(p params) int {
    return m.queryLXResource(p, false)
}

// dosQueryResourceSize returns the byte length of a mapped LX resource.
func (m *Machine) dosQueryResourceSize(p params) int {
    return m.queryLXResource(p, true)
}

// queryLXResource resolves both the address and size in the specified
// module. OS/2 passes two ULONGs containing 16-bit type and name IDs.
func (m *Machine) queryLXResource(p params, sizeOnly bool) int {
    source := m.dialogModule(p[0])

    if source == nil {
        return rcInvalidHandle
    }

    if uint(p[1]) > wordMask || uint(p[2]) > wordMask ||
        !m.guestBuffer(p[3], dwordBytes, writeAccess) {
        return rcInvalidParameter
    }

    key := resourceID{p[1], p[2]}
    result, ok := source.resourceAddr[key]

    if !ok {
        return rcResourceNotFound
    }

    if sizeOnly {
        result = len(source.resources[key])
    }

    m.words(p[3], result)

    return rcOK
}

// dosFreeResource keeps mapped LX resource pages alive for the lifetime of the
// process.
func (m *Machine) dosFreeResource(_ params) int {
    // Resources are backed by mapped LX pages for the process lifetime.
    return rcOK
}

// dosSetExtLIBPATH changes a private library search setting with guest-only
// environment expansion.
func (m *Machine) dosSetExtLIBPATH(p params) int {
    return m.extLibraryPath(p, false)
}

// dosQueryExtLIBPATH returns the selected private library search setting.
func (m *Machine) dosQueryExtLIBPATH(p params) int {
    return m.extLibraryPath(p, true)
}
