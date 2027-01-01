package pm

import (
    "cmp"
    "maps"
    "slices"
    "strings"
)

// WinCreateObject flags and PMWP errors follow PMWP.H and PMERR.H.
const (
    coFailIfExists           = 0
    coReplaceIfExists        = 1
    coUpdateIfExists         = 2
    wperrAlreadyExists       = 0x1718
    wperrInvalidObjectID     = 0x1720
    wperrInvalidTargetObject = 0x1721
    wperrBufferOverflow      = 0x1713
    wperrInvalidBuffer       = 0x1717
)

// These WPS classes have different storage and activation semantics.
const (
    wpFolder  = "WPFolder"
    wpProgram = "WPProgram"
    wpShadow  = "WPShadow"
)

// workplaceClasses lists the built-in classes accepted by WinCreateObject.
// Keep the reported order stable across separate size and data queries.
var workplaceClasses = []string{wpFolder, wpProgram, wpShadow}

// winEnumObjectClasses writes the PMWP.H OBJCLASS chain and its ASCIIZ
// strings in one caller-owned buffer. A null buffer asks for the byte count.
func (m *Machine) winEnumObjectClasses(p params) int {
    const (
        module      = "PMWP"         // The virtual shell supplies the built-in classes.
        recordBytes = 3 * dwordBytes // POBJCLASS pNext, PSZ pszClassName and PSZ pszModName.
    )

    buffer, size := p[0], p[1]

    if !m.guestBuffer(size, dwordBytes, writeAccess) {
        return m.pmFailure(wperrInvalidBuffer)
    }

    records := len(workplaceClasses) * recordBytes
    moduleBytes := len(module) + singleUnit
    required := records + moduleBytes

    for _, class := range workplaceClasses {
        required += len(class) + singleUnit
    }

    if buffer == nullPointer {
        m.words(size, required)

        return pmTrue
    }

    if !m.guestBuffer(size, dwordBytes, readAccess) {
        return m.pmFailure(wperrInvalidBuffer)
    }

    if m.word(size) < required {
        m.words(size, required)

        return m.pmFailure(wperrBufferOverflow)
    }

    if !m.guestBuffer(buffer, required, writeAccess) {
        return m.pmFailure(wperrInvalidBuffer)
    }

    moduleName := buffer + records
    name := moduleName + moduleBytes

    m.putText(moduleName, module, moduleBytes)

    for i, class := range workplaceClasses {
        record := buffer + i * recordBytes
        next := record + recordBytes

        if i == len(workplaceClasses) - 1 {
            next = nullPointer
        }

        m.words(record, next, name, moduleName)
        m.putText(name, class, len(class) + singleUnit)

        name += len(class) + singleUnit
    }

    m.words(size, required)

    return pmTrue
}

// workplaceFolders holds the standard folder IDs and their suffixes
// relative to the active SET DESKTOP directory on the guest boot drive.
var workplaceFolders = map[string]string{
    desktopObjectID:   "",
    "<WP_APPSFOLDER>": "\\INSTALLED SOFTWARE",
    "<WP_OS2SYS>":     "\\OS!2 SYSTEM",
    "<WP_CONFIG>":     "\\OS!2 SYSTEM\\SYSTEM SETUP",
    "<WP_PROMPTS>":    "\\OS!2 SYSTEM\\COMMAND PROMPTS",
}

// ensureSystemFolder materializes the requested folder and missing ancestors.
// A file at any component prevents the hierarchy from being created.
func (m *Machine) ensureSystemFolder(folder string) bool {
    if m.Drive.dirs[folder] {
        return true
    }

    if _, exists := m.Drive.files[folder]; exists || len(folder) <= len("C:\\") {
        return false
    }

    return m.ensureSystemFolder(parentDir(folder)) && m.createDirectory(folder, nullPointer) == rcOK
}

// abstract identifies objects which have no corresponding DOS directory entry.
func (obj *workplaceObject) abstract() bool {
    return obj.class == wpProgram || obj.class == wpShadow
}

// validObjectID reserves the built-in folder aliases and rejects empty IDs.
func validObjectID(id string) bool {
    const delimiters = len("<>")

    _, reserved := workplaceFolders[id]

    return !reserved && len(id) > delimiters && strings.HasPrefix(id, "<") && strings.HasSuffix(id, ">") &&
        !strings.ContainsAny(id[1:len(id) - 1], "<>;\x00")
}

// validShadow requires a live target. Follow existing shadows to reject a
// cycle before replacing a definition used by another program.
func (m *Machine) validShadow(obj *workplaceObject, properties map[string]string) bool {
    if obj.class != wpShadow {
        return true
    }

    target := properties["SHADOWID"]

    for range maxWorkplaceObjects {
        other := m.workplaceForName(target)

        if other == nil || other == obj {
            return false
        }

        if other.class != wpShadow {
            return true
        }

        target = other.properties["SHADOWID"]
    }

    return false
}

// folderPath converts a single display title to a virtual directory leaf.
// Keep the original title in the shell even when it contains a slash.
func (m *Machine) folderPath(parent, title string) string {
    leaf := strings.Map(func(ch rune) rune {
        if strings.ContainsRune("\\/:*?\"<>|", ch) || ch < ' ' {
            return '!'
        }

        return ch
    }, title)

    if !validTreePath(leaf) || strings.Trim(leaf, " .") == "" {
        return ""
    }

    path := m.Drive.resolve(strings.TrimSuffix(parent, "\\") + "\\" + leaf)

    if path == "" || parentDir(path) != parent || !guestPathFits(path) || len(path) >= guestPathBytes {
        return ""
    }

    return path
}

// workplaceMatch finds a previously created object by its location and title.
// A folder title may differ from its resolved DOS directory name.
func (m *Machine) workplaceMatch(parent, title string) (int, *workplaceObject) {
    for handle, obj := range m.workplace {
        if obj.class == "" || !strings.EqualFold(obj.properties["TITLE"], title) {
            continue
        }

        location := obj.path

        if obj.class == wpFolder {
            location = parentDir(location)
        }

        if location == parent && m.objectExists(obj.path) {
            return handle, obj
        }
    }

    return nullHandle, nil
}

// winCreateObject creates a WPS folder or an abstract object in a writable
// guest folder. Validate a complete definition before modifying either file.
func (m *Machine) winCreateObject(p params) int {
    class, title := m.text(p[0]), m.text(p[1])
    setup, location, flags := m.text(p[2]), m.text(p[3]), p[4]

    return m.createWorkplaceObject(class, title, setup, location, flags)
}

// createWorkplaceObject shares validation, IDs and durable profile updates
// between WinCreateObject and an explicit registration by the user.
func (m *Machine) createWorkplaceObject(class, title, setup, location string, flags int) int {
    if flags < coFailIfExists || flags > coUpdateIfExists {
        return m.pmFailure(wperrInvalidFlags)
    }

    if !slices.Contains(workplaceClasses, class) || strings.TrimSpace(title) == "" {
        return m.pmFailure(wperrInvalidTargetObject)
    }

    folder := m.workplaceForName(location)

    if folder == nil || folder.abstract() || !m.Drive.dirs[folder.path] ||
        !strings.HasPrefix(folder.path, "C:\\") || !m.Drive.writablePath(folder.path) {
        return m.pmFailure(wperrInvalidTargetObject)
    }

    handle, old := m.workplaceMatch(folder.path, title)
    obj := &workplaceObject{class: class, path: folder.path, properties: make(map[string]string)}

    if old != nil {
        if flags == coFailIfExists || old.class != class ||
            flags == coReplaceIfExists && strings.EqualFold(old.properties["NODELETE"], "YES") {
            return m.pmFailure(wperrAlreadyExists)
        }

        if flags == coUpdateIfExists {
            obj.properties = maps.Clone(old.properties)
        }
    } else {
        handle = m.freeWorkplaceHandle()

        if handle == nullHandle {
            return m.pmFailure(pmerrMemoryAlloc)
        }
    }

    if class == wpFolder {
        obj.path = m.folderPath(folder.path, title)

        if obj.path == "" || old == nil && m.objectExists(obj.path) {
            return m.pmFailure(wperrAlreadyExists)
        }
    }

    obj.properties["TITLE"] = title
    properties, find := m.objectProperties(obj, setup, old)

    if properties == nil || find || !m.validShadow(cmp.Or(old, obj), properties) {
        return m.pmFailure(wperrInvalidObjectID)
    }

    obj.properties = properties
    createFolder := class == wpFolder && old == nil

    if createFolder && m.createDirectory(obj.path, nullPointer) != rcOK {
        return m.pmFailure(wperrInvalidTargetObject)
    }

    if !m.storeWorkplaceObject(handle, obj) {
        if createFolder {
            m.Drive.removeDirectory(obj.path)
        }

        return m.pmFailure(pmerrOpeningINIFile)
    }

    m.workplace[handle] = obj

    return handle
}

// workplaceForName resolves aliases before consulting the lazily loaded table.
func (m *Machine) workplaceForName(name string) *workplaceObject {
    handle := m.queryObject(name)

    return m.workplace[handle]
}

// winSaveObject recognizes both synchronous and asynchronous saves. The
// in-memory profile has already been committed before an update returns.
func (m *Machine) winSaveObject(p params) int {
    m.loadWorkplace()

    obj := m.workplace[p[0]]

    if obj == nil || !m.objectExists(obj.path) {
        return m.pmFailure(wperrObjectNotFound)
    }

    if p[1] != pmTrue && p[1] != pmFalse {
        return m.pmFailure(wperrInvalidFlags)
    }

    if obj.class != "" && !m.storeWorkplaceObject(p[0], obj) {
        return m.pmFailure(pmerrOpeningINIFile)
    }

    return pmTrue
}

// winQueryObjectPath returns a concrete file system path. Abstract objects
// cannot expose their containing directory as a file of their own.
func (m *Machine) winQueryObjectPath(p params) int {
    m.loadWorkplace()

    obj := m.workplace[p[0]]

    if obj == nil || obj.abstract() || !m.objectExists(obj.path) {
        return m.pmFailure(wperrObjectNotFound)
    }

    if p[1] == nullPointer || !m.guestBuffer(p[1], p[2], writeAccess) {
        return m.pmFailure(wperrInvalidBuffer)
    }

    if _, code := m.writePath(p[1], p[2], obj.path); code != rcOK {
        return m.pmFailure(wperrBufferOverflow)
    }

    return pmTrue
}
