package pm

import "strings"

// lookupByName is the ordinal sentinel for named OS/2 procedure queries.
const lookupByName = 0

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
}

// dosLoadModule resolves a virtual system module or explicitly supplied LX library
// without a host search.
func (m *Machine) dosLoadModule(p params) int {
    name := strings.ToUpper(m.text(p[2]))

    if !strings.HasSuffix(name, ".DLL") {
        name += ".DLL"
    }

    if p[3] == nullPointer {
        return rcInvalidParameter
    }

    for handle, module := range systemModules {
        if name == module + ".DLL" || name == "C:\\OS2\\DLL\\" + module + ".DLL" {
            m.words(p[3], handle)

            return rcOK
        }
    }

    for _, lib := range m.Image.libraries {
        if name == lib.name || name == lib.name[strings.LastIndexByte(lib.name, '\\') + 1:] {
            m.words(p[3], lib.handle)

            return rcOK
        }
    }

    //a PMWP probe requires shell associations beyond the static object APIs
    return rcModuleNotFound
}

// dosQueryModuleName copies a system or guest module path to the caller's buffer.
func (m *Machine) dosQueryModuleName(p params) int {
    name := m.Name

    if module := systemModules[p[0]]; module != "" {
        name = "C:\\OS2\\DLL\\" + module + ".DLL"
    } else if p[0] >= firstDLLHandle {
        if p[0] - firstDLLHandle >= len(m.Image.libraries) {
            return rcInvalidHandle
        }

        name = m.Image.libraries[p[0] - firstDLLHandle].name
    }

    m.putText(p[2], name, p[1])

    return rcOK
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

// dosQueryAppType writes the executable type from the loaded image.
func (m *Machine) dosQueryAppType(p params) int {
    m.words(p[1], m.Image.kind)

    return rcOK
}

// dosGetResource writes the mapped address of a typed LX resource.
func (m *Machine) dosGetResource(p params) int {
    key := resourceID{p[1], p[2]}
    addr, ok := m.Image.resourceAddr[key]

    if !ok {
        return rcResourceNotFound
    }

    m.words(p[3], addr)

    return rcOK
}

// dosQueryResourceSize returns the byte length of a mapped LX resource.
func (m *Machine) dosQueryResourceSize(p params) int {
    key := resourceID{p[1], p[2]}
    _, ok := m.Image.resourceAddr[key]

    if !ok {
        return rcResourceNotFound
    }

    m.words(p[3], len(m.Image.resources[key]))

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
