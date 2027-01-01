package pm

import (
    "bytes"
    "strconv"
    "strings"
)

// RexxFunctionHandler receives PCSZ, ULONG, PRXSTRING, PCSZ and PRXSTRING.
// The SAA interpreter owns the argument array and the initial result buffer.
const (
    utilityArgCount = 1
    utilityArgList  = 2
    utilityResult   = 4
    rxStringPointer = dwordBytes // RXSTRING.strptr follows its ULONG byte count.
    rxInvalidCall   = 40         // REXX incorrect call to routine.
    sysIniError     = "ERROR:"   // A valid request failed, not an interpreter exception.
)

// utilityModule identifies external REXX functions, which have no common
// ordinal table across OS/2 REXXUTIL and Regina's REGUTIL.
func utilityModule(handle int) bool {
    return handle == rexxUtilModule || handle == regUtilModule
}

// utilityInterpreter returns the interpreter that owns the current variable
// pool. A separately supplied OS/2 interpreter has priority over Regina.
func (m *Machine) utilityInterpreter() *Image {
    if interpreter := m.linkedInterpreter(rexxLibrary); interpreter != nil {
        return interpreter
    }

    return m.rexxProvider()
}

// useRexxUtilities leaves an explicit guest DLL in charge, including a DLL
// on the installed system's LIBPATH which has not yet been loaded.
func (m *Machine) useRexxUtilities(name string) bool {
    stem := guestModuleKey(fileLeaf(name))

    if m.linkedInterpreter(stem) != nil || m.utilityInterpreter() == nil {
        return false
    }

    return m.process.boot == nil || m.Drive.installedFile(stem + ".DLL", m.librarySearch()) == ""
}

// utilityArguments validates a counted array and copies its byte strings.
// A null strptr denotes an omitted argument. An empty string remains present.
func (m *Machine) utilityArguments(p params, minimum, maximum int) ([][]byte, bool) {
    count, address := p[utilityArgCount], p[utilityArgList]

    if count < minimum || count > maximum || !m.guestBuffer(address, count * rexxStringBytes, readAccess) ||
        !m.guestBuffer(p[utilityResult], rexxStringBytes, dataPermissions) {
        return nil, false
    }

    arguments := make([][]byte, count)

    for i := range arguments {
        slot := address + i * rexxStringBytes
        size, data := m.word(slot), m.word(slot + rxStringPointer)

        if size < 0 || size > maxProfileValue {
            return nil, false
        }

        if data == nullPointer && size == 0 {
            continue
        }

        if size == 0 {
            arguments[i] = []byte{}

            continue
        }

        if !m.guestBuffer(data, size, readAccess) {
            return nil, false
        }

        arguments[i] = m.read(data, size)
    }

    return arguments, true
}

// utilityReturn preserves embedded NULs. A result beyond the original
// RXSTRING capacity uses the interpreter's allocator, never a Go address.
func (m *Machine) utilityReturn(descriptor int, value []byte) int {
    if !m.guestBuffer(descriptor, rexxStringBytes, dataPermissions) {
        return rxInvalidCall
    }

    capacity, output := m.word(descriptor), m.word(descriptor + rxStringPointer)

    if len(value) > capacity || output == nullPointer && len(value) != 0 {
        interpreter := m.utilityInterpreter()
        entry := interpreter.rexxProcedure("RexxAllocateMemory")

        if entry != nullPointer {
            output = m.invoke(entry, len(value))
        } else if interpreter != nil && m.rexxProvider() == nil {
            //the OS/2 SAA interface returns long strings in DosAllocMem storage
            output = m.allocatePMBlock(len(value))
        } else {
            return rxInvalidCall
        }
    }

    if !m.guestBuffer(descriptor, rexxStringBytes, writeAccess) ||
        len(value) != 0 && !m.guestBuffer(output, len(value), writeAccess) {
        return rxInvalidCall
    }

    if len(value) != 0 {
        m.write(output, value)
    }

    m.words(descriptor, len(value), output)

    return rcOK
}

// rexxSysSearchPath resolves the optional C (current first) and N (list
// only) modes entirely through guest paths. A miss returns an empty string.
func (m *Machine) rexxSysSearchPath(p params) int {
    const (
        required = 2 // Environment variable and file name.
        withMode = required + 1
    )

    args, ok := m.utilityArguments(p, required, withMode)

    if !ok || len(args[0]) == 0 || len(args[1]) == 0 ||
        bytes.IndexByte(args[0], stringTerminator) >= 0 || bytes.IndexByte(args[1], stringTerminator) >= 0 {
        return rxInvalidCall
    }

    mode := "C"

    if len(args) == withMode {
        mode = strings.ToUpper(string(args[required]))
    }

    variable := strings.ToUpper(string(args[0]))
    name := m.fileEncoding().decode(args[1])

    var path string

    switch mode {
        case "C":
            path = m.guestFilePath(name, variable)

        case "N":
            path = m.searchGuestLists(name, variable)

        default:
            return rxInvalidCall
    }

    encoded, _ := m.fileEncoding().encode(path)

    return m.utilityReturn(p[utilityResult], encoded)
}

// rexxSysIni implements the six OS/2 SysIni forms. Selectors are text,
// but a key's data is a counted byte string, including any embedded NULs.
func (m *Machine) rexxSysIni(p params) int {
    const (
        deleteApp = 2 // File specification and application.
        lookup    = 3 // Key, DELETE: or stem for ALL:.
        update    = 4 // Data, DELETE: or key enumeration stem.
        all       = "ALL:"
        remove    = "DELETE:"
    )

    args, ok := m.utilityArguments(p, deleteApp, update)

    if !ok || len(args[0]) >= guestPathBytes || len(args[1]) == 0 || len(args[1]) > maxGuestText ||
        len(args) != lookup && bytes.EqualFold(args[1], []byte(all)) ||
        bytes.IndexByte(args[0], stringTerminator) >= 0 || bytes.IndexByte(args[1], stringTerminator) >= 0 {
        return rxInvalidCall
    }

    file := m.fileEncoding().decode(args[0])
    store := &m.process.profiles

    var path string
    var combined bool

    switch strings.ToUpper(file) {
        case "", "USER":
            path = store.profilePath(hiniUserProfile)

        case "BOTH":
            path = store.profilePath(hiniProfile)
            combined = true

        case "SYSTEM":
            path = store.profilePath(hiniSystemProfile)

        default:
            path = m.Drive.resolve(file)
    }

    result := p[utilityResult]
    failure := []byte(sysIniError)

    if path == "" || m.Drive.dirs[path] || systemReserved(path) {
        return m.utilityReturn(result, failure)
    }

    name := profileName{app: string(args[1])}

    var stem string
    var value []byte

    writing := len(args) == deleteApp

    if len(args) >= lookup {
        if len(args[2]) == 0 || len(args[2]) > maxGuestText || bytes.IndexByte(args[2], stringTerminator) >= 0 {
            return rxInvalidCall
        }

        switch {
            case len(args) == lookup && strings.EqualFold(name.app, all):
                name.app = ""
                stem = string(args[2])

            case len(args) == update && strings.EqualFold(string(args[2]), all):
                stem = string(args[3])

                if stem == "" || strings.IndexByte(stem, stringTerminator) >= 0 {
                    return rxInvalidCall
                }

            case len(args) == lookup && strings.EqualFold(string(args[2]), remove):
                writing = true

            default:
                name.key = string(args[2])

                if len(args) == update {
                    writing = true

                    if !bytes.EqualFold(args[3], []byte(remove)) {
                        if args[3] == nil {
                            return rxInvalidCall
                        }

                        value = args[3]
                    }
                }
        }
    }

    if writing {
        if value == nil {
            if _, rc := m.profileData(path, name, false); rc != rcOK {
                return m.utilityReturn(result, failure)
            }
        }

        if m.updateProfile(path, name, value) != rcOK {
            return m.utilityReturn(result, failure)
        }

        return m.utilityReturn(result, nil)
    }

    data, rc := m.profileData(path, name, combined)

    if rc != rcOK {
        return m.utilityReturn(result, failure)
    }

    if stem == "" {
        return m.utilityReturn(result, data)
    }

    if !m.setRexxStem(stem, data) {
        return m.utilityReturn(result, failure)
    }

    return m.utilityReturn(result, nil)
}

// setRexxStem sends one linked SHVBLOCK chain to the interpreter. The
// stem count and all name values belong to its current invocation scope.
func (m *Machine) setRexxStem(stem string, list []byte) bool {
    const (
        nameAt        = dwordBytes // SHVBLOCK.shvnext precedes the two RXSTRINGs.
        valueAt       = nameAt + rexxStringBytes
        nameLengthAt  = valueAt + rexxStringBytes
        valueLengthAt = nameLengthAt + dwordBytes
        requestAt     = valueLengthAt + dwordBytes
        blockSize     = requestAt + dwordBytes // Request, return flag and alignment.
        rxshvSet      = 0                      // RXSHV_SET uses a literal variable name.
        rxshvNewv     = 1                      // RXSHV_NEWV is success when assigning a new name.
        maxSymbol     = 250                    // Maximum length in bytes of an OS/2 REXX symbol.
        countEntry    = 1                      // Stem.0 contains the count.
    )

    entry := m.utilityInterpreter().rexxProcedure("RexxVariablePool")
    prefix := strings.ToUpper(strings.TrimSuffix(stem, ".")) + "."

    if entry == nullPointer || len(prefix) <= len(".") || len(prefix) >= maxSymbol ||
        strings.IndexByte(prefix, stringTerminator) >= 0 {
        return false
    }

    parts := bytes.Split(bytes.TrimRight(list, "\x00"), []byte{stringTerminator})
    values := make([][]byte, len(parts) + countEntry)
    values[0] = []byte(strconv.Itoa(len(parts)))

    copy(values[countEntry:], parts)

    suffixSize := len(values[0])

    if len(prefix) + suffixSize > maxSymbol {
        return false
    }

    size := len(values) * (blockSize + len(prefix) + suffixSize) + len(list) + suffixSize
    base := m.allocatePMBlock(size)

    if base == nullPointer {
        return false
    }

    defer m.dosFreeMem(params{base})

    storage := make([]byte, len(values) * blockSize, size)

    for i, value := range values {
        block := storage[i * blockSize:]
        name := prefix + strconv.Itoa(i)

        if i + 1 < len(values) {
            le.PutUint32(block, uint32(base + (i + 1) * blockSize))
        }

        le.PutUint32(block[nameAt:], uint32(len(name)))
        le.PutUint32(block[nameAt + rxStringPointer:], uint32(base + len(storage)))
        le.PutUint32(block[valueAt:], uint32(len(value)))
        le.PutUint32(block[valueAt + rxStringPointer:], uint32(base + len(storage) + len(name)))
        le.PutUint32(block[nameLengthAt:], uint32(len(name)))
        le.PutUint32(block[valueLengthAt:], uint32(len(value)))

        block[requestAt] = rxshvSet
        storage = append(storage, name...)
        storage = append(storage, value...)
    }

    m.write(base, storage)

    return m.invoke(entry, base) &^ rxshvNewv == rcOK
}
