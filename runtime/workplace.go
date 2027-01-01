package pm

import (
    "maps"
    "strconv"
    "strings"
)

// desktopFolder backs <WP_DESKTOP> on the virtual system drive.
// wpMenuIDFind identifies WPMENUID_FIND in the Toolkit's WPOBJECT.H.
const (
    desktopFolder       = "C:\\DESKTOP"
    desktopObjectID     = "<WP_DESKTOP>"
    wpMenuIDFind        = 8
    maxWorkplaceObjects = 1024 // Bound the number of live guest objects per shell.
)

// workplaceObject represents a file, a folder or an abstract shell object.
// Programs and shadows belong to a folder without occupying a DOS file.
type workplaceObject struct {
    path       string // Own path for files and folders, containing folder for abstract objects.
    class      string // Empty for a transient file system handle.
    properties map[string]string
}

// workplaceState indexes the guest's Workplace Shell objects by handle.
// No host shell, registered classes or external programs are invoked.
type workplaceState map[int]*workplaceObject

// desktopDirectory returns the session's boot-time Workplace directory.
// A later SET inside an application does not relocate the running shell.
func (m *Machine) desktopDirectory() string {
    if config := m.process.boot; config != nil && config.desktop != "" {
        return config.desktop
    }

    return desktopFolder
}

// queryObject resolves an OS/2 object ID or file name to a session handle.
// Create standard subfolders only when requested.
func (m *Machine) queryObject(name string) int {
    m.loadWorkplace()

    name = strings.ToUpper(name)

    if suffix, system := workplaceFolders[name]; system {
        folder := m.desktopDirectory() + suffix

        if !m.ensureSystemFolder(folder) {
            return nullHandle
        }

        name = folder
    } else if strings.HasPrefix(name, "<") {
        for handle, obj := range m.workplace {
            if obj.properties["OBJECTID"] == name && m.objectExists(obj.path) {
                return handle
            }
        }

        return 0
    }

    key := m.Drive.resolve(name)

    if !m.objectExists(key) {
        return 0
    }

    for handle, obj := range m.workplace {
        if !obj.abstract() && obj.path == key {
            return handle
        }
    }

    if len(m.workplace) >= maxWorkplaceObjects {
        return 0
    }

    handle := m.next()
    m.workplace[handle] = &workplaceObject{
        path:       key,
        properties: make(map[string]string),
    }

    return handle
}

// objectExists rejects handles whose backing file was removed by a DOS call.
func (m *Machine) objectExists(name string) bool {
    _, file := m.Drive.files[name]

    _, service := m.systemResource(name)

    return file || m.Drive.dirs[name] || service
}

// objectProperties validates a setup string without mutating the live object.
// A requested folder command is returned separately from stored properties.
func (m *Machine) objectProperties(obj *workplaceObject, setup string, replaced *workplaceObject) (map[string]string, bool) {
    properties := maps.Clone(obj.properties)
    find := false

    for field := range strings.SplitSeq(setup, ";") {
        if strings.TrimSpace(field) == "" {
            continue
        }

        key, value, found := strings.Cut(field, "=")

        if !found {
            return nil, false
        }

        key = strings.ToUpper(strings.TrimSpace(key))

        switch key {
            case "MENUITEMSELECTED":
                if find || obj.abstract() || strings.TrimSpace(value) != strconv.Itoa(wpMenuIDFind) {
                    return nil, false
                }

                find = true

                continue

            case "OBJECTID":
                value = strings.ToUpper(value)

                if !validObjectID(value) {
                    return nil, false
                }

                for _, existing := range m.workplace {
                    if existing != replaced && existing.properties[key] == value {
                        return nil, false
                    }
                }

            case "SHADOWID":
                value = strings.ToUpper(value)

                if obj.class != wpShadow || value == "" {
                    return nil, false
                }

            case "EXENAME", "PARAMETERS", "PROGTYPE", "STARTUPDIR", "ASSOCFILTER", "ASSOCTYPE":
                //WPProgram associations stay with the virtual object
                if obj.class != wpProgram {
                    return nil, false
                }

            case "TITLE", "ICONFILE", "BACKGROUND", "ICONPOS", "NODELETE", "NOCOPY", "NOMOVE",
                "NOPRINT", "HIDEBUTTON", "MINWIN", "CCVIEW", "DEFAULTVIEW":
                //these properties belong exclusively to the virtual object

            default:
                return nil, false
        }

        properties[key] = value
    }

    return properties, find
}

// setObjectData commits validated properties or dispatches a folder command.
// Find works on read-only folders and never invokes a host command.
func (m *Machine) setObjectData(handle int, obj *workplaceObject, setup string) int {
    properties, find := m.objectProperties(obj, setup, obj)

    if properties == nil || !m.validShadow(obj, properties) {
        return pmFalse
    }

    changed := !maps.Equal(properties, obj.properties)

    if !changed && !find && strings.Trim(setup, " ;") != "" {
        return pmTrue
    }

    if changed && !m.Drive.writablePath(obj.path) || !changed && !find {
        return pmFalse
    }

    if find && !m.startObjectSearch(obj.path) {
        return pmFalse
    }

    if changed {
        updated := *obj
        updated.properties = properties

        if obj.class != "" && !m.storeWorkplaceObject(handle, &updated) {
            return pmFalse
        }

        *obj = updated
    }

    return pmTrue
}

// transferObject copies or renames a virtual file into a guest folder. It
// refuses collisions, honors read-only mounts and preserves extended attributes.
func (m *Machine) transferObject(handle, folder int, move bool) int {
    source, destination := m.workplace[handle], m.workplace[folder]

    if source.abstract() || destination == nil || destination.abstract() || !m.Drive.dirs[destination.path] ||
        !m.Drive.writablePath(destination.path) || m.Drive.dirs[source.path] {
        return 0
    }

    name := source.path[strings.LastIndexByte(source.path, '\\') + 1:]
    target := m.Drive.resolve(strings.TrimSuffix(destination.path, "\\") + "\\" + name)

    if target == "" || m.objectExists(target) {
        return 0
    }

    if move {
        if strings.EqualFold(source.properties["NOMOVE"], "YES") ||
            m.Drive.changeFile(source.path, target, true) != 0 {
            return 0
        }

        source.path = target

        return handle
    }

    if len(m.workplace) >= maxWorkplaceObjects || strings.EqualFold(source.properties["NOCOPY"], "YES") {
        return 0
    }

    if m.Drive.copyVirtualFile(source.path, target, 0) != 0 {
        return 0
    }

    copyHandle := m.queryObject(target)
    clone := m.workplace[copyHandle]
    clone.properties = maps.Clone(source.properties)

    delete(clone.properties, "OBJECTID")

    return copyHandle
}

// winQueryObject resolves a virtual object name or guest drive path.
func (m *Machine) winQueryObject(p params) int {
    return m.queryObject(m.text(p[0]))
}

// openDefault and openRunning are the WPObject view codes for a program.
// WinOpenObject reports WPS failures through the caller's PM error state.
const (
    openDefault         = 0      // OPEN_DEFAULT
    openRunning         = 4      // OPEN_RUNNING
    wperrObjectNotFound = 0x1714 // WPERR_OBJECT_NOT_FOUND
    wperrInvalidFlags   = 0x1719 // WPERR_INVALID_FLAGS
)

// winOpenObject surfaces the existing program view when the caller permits
// reuse. No WPFolder view or document association is registered in this
// session. A new wpOpen request cannot start a program or a host shell.
func (m *Machine) winOpenObject(p params) int {
    m.loadWorkplace()

    obj := m.workplace[p[0]]

    if obj == nil || !m.objectExists(obj.path) {
        return m.pmFailure(wperrObjectNotFound)
    }

    if p[2] != pmFalse && p[2] != pmTrue {
        return m.pmFailure(wperrInvalidFlags)
    }

    if p[2] == pmFalse || obj.path != m.Name || m.Drive.dirs[obj.path] ||
        p[1] != openDefault && p[1] != openRunning {
        return pmFalse
    }

    return m.winSetActiveWindow(params{hwndDesktop, m.frameHWND})
}

// winSetObjectData applies supported properties or folder commands to a live guest object.
func (m *Machine) winSetObjectData(p params) int {
    m.loadWorkplace()

    obj := m.workplace[p[0]]

    if obj == nil || !m.objectExists(obj.path) {
        return pmFalse
    }

    return m.setObjectData(p[0], obj, m.text(p[1]))
}

// winMoveObject moves a virtual object to a validated guest folder.
func (m *Machine) winMoveObject(p params) int {
    m.loadWorkplace()

    obj := m.workplace[p[0]]

    if obj == nil || !m.objectExists(obj.path) {
        return pmFalse
    }

    if p[2] != 0 {
        return pmFalse
    }

    return m.transferObject(p[0], p[1], true)
}

// winCopyObject copies an object inside the writable guest drive.
func (m *Machine) winCopyObject(p params) int {
    m.loadWorkplace()

    obj := m.workplace[p[0]]

    if obj == nil || !m.objectExists(obj.path) {
        return pmFalse
    }

    if p[2] != 0 {
        return pmFalse
    }

    return m.transferObject(p[0], p[1], false)
}

// winDestroyObject removes a writable and unprotected object without touching any
// host file.
func (m *Machine) winDestroyObject(p params) int {
    m.loadWorkplace()

    obj := m.workplace[p[0]]

    if obj == nil || !m.objectExists(obj.path) {
        return pmFalse
    }

    if !m.Drive.writablePath(obj.path) || strings.EqualFold(obj.properties["NODELETE"], "YES") {
        return pmFalse
    }

    if obj.abstract() {
        if !m.storeWorkplaceObject(p[0], nil) {
            return pmFalse
        }
    } else if m.Drive.dirs[obj.path] {
        if !m.destroyWorkplaceFolder(p[0], obj) {
            return pmFalse
        }
    } else if m.Drive.changeFile(obj.path, "", false) != rcOK {
        return pmFalse
    }

    delete(m.workplace, p[0])

    return pmTrue
}

// destroyWorkplaceFolder protects system folders and rejects nonempty
// containers. Restore the directory atomically if the profile is read-only.
func (m *Machine) destroyWorkplaceFolder(handle int, obj *workplaceObject) bool {
    for _, suffix := range workplaceFolders {
        if obj.path == m.desktopDirectory() + suffix {
            return false
        }
    }

    for _, other := range m.workplace {
        if other.abstract() && other.path == obj.path {
            return false
        }
    }

    drive := m.Drive
    metadata := drive.metadata[obj.path]
    ea, hasEA := drive.ea[obj.path]

    if drive.removeDirectory(obj.path) != rcOK {
        return false
    }

    if obj.class == "" || m.storeWorkplaceObject(handle, nil) {
        return true
    }

    drive.dirs[obj.path] = true
    drive.metadata[obj.path] = metadata

    if hasEA {
        drive.ea[obj.path] = ea
    }

    return false
}
