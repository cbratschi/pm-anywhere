package pm

import (
    "maps"
    "strconv"
    "strings"
)

// desktopFolder backs <WP_DESKTOP> on the virtual system drive.
// wpMenuIDFind identifies WPMENUID_FIND in the Toolkit's WPOBJECT.H.
const (
    desktopFolder = "C:\\DESKTOP"
    wpMenuIDFind  = 8
)

// workplaceObject is a file or folder on the virtual drive. Setup strings
// can assign a stable object ID, a display title and private icon metadata.
type workplaceObject struct {
    path       string
    properties map[string]string
}

// workplaceState indexes the guest's Workplace Shell objects by handle.
// No host shell, registered classes or external programs are invoked.
type workplaceState map[int]*workplaceObject

// queryObject resolves an OS/2 object ID or file name to a session handle.
// The virtual desktop folder is created only when explicitly requested.
func (m *Machine) queryObject(name string) int {
    name = strings.ToUpper(name)

    if name == "<WP_DESKTOP>" {
        name = desktopFolder

        if _, exists := m.Drive.files[name]; exists {
            return 0
        }

        if !m.Drive.dirs[name] {
            if len(m.Drive.dirs) >= maxDriveDirectories {
                return nullHandle
            }

            m.Drive.dirs[name] = true
            m.Drive.metadata[name] = newFileMetadata(fileDirectory)
        }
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
        if obj.path == key {
            return handle
        }
    }

    if len(m.workplace) >= 1024 {
        return 0
    }

    if m.workplace == nil {
        m.workplace = make(workplaceState)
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

    return file || m.Drive.dirs[name]
}

// setObjectData validates the entire setup string before applying properties
// or dispatching a folder command. Find also works on read-only folders.
// Unsupported commands, in particular program execution, never reach the host.
func (m *Machine) setObjectData(obj *workplaceObject, setup string) int {
    properties := maps.Clone(obj.properties)
    find := false
    changed := false

    for field := range strings.SplitSeq(setup, ";") {
        if strings.TrimSpace(field) == "" {
            continue
        }

        key, value, found := strings.Cut(field, "=")

        if !found {
            return 0
        }

        key = strings.ToUpper(strings.TrimSpace(key))

        switch key {
            case "MENUITEMSELECTED":
                if find || strings.TrimSpace(value) != strconv.Itoa(wpMenuIDFind) {
                    return pmFalse
                }

                find = true

                continue

            case "OBJECTID":
                value = strings.ToUpper(value)

                if len(value) < 3 || value[0] != '<' || !strings.HasSuffix(value, ">") ||
                    value == "<WP_DESKTOP>" {
                    return 0
                }

                for _, existing := range m.workplace {
                    if existing != obj && existing.properties[key] == value {
                        return 0
                    }
                }

            case "TITLE", "ICONFILE", "BACKGROUND", "ICONPOS", "NODELETE", "NOCOPY", "NOMOVE":
                //these properties belong exclusively to the virtual object

            default:
                return 0
        }

        properties[key] = value
        changed = true
    }

    if changed && !m.Drive.writablePath(obj.path) || !changed && !find {
        return pmFalse
    }

    if find && !m.startObjectSearch(obj.path) {
        return pmFalse
    }

    if changed {
        obj.properties = properties
    }

    return pmTrue
}

// transferObject copies or renames a virtual file into a guest folder. It
// refuses collisions, honors read-only mounts and preserves extended attributes.
func (m *Machine) transferObject(handle, folder int, move bool) int {
    source, destination := m.workplace[handle], m.workplace[folder]

    if destination == nil || !m.Drive.dirs[destination.path] ||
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

    if len(m.workplace) >= 1024 || strings.EqualFold(source.properties["NOCOPY"], "YES") {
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
    obj := m.workplace[p[0]]

    if obj == nil || !m.objectExists(obj.path) {
        return pmFalse
    }

    return m.setObjectData(obj, m.text(p[1]))
}

// winMoveObject moves a virtual object to a validated guest folder.
func (m *Machine) winMoveObject(p params) int {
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
    obj := m.workplace[p[0]]

    if obj == nil || !m.objectExists(obj.path) {
        return pmFalse
    }

    if !m.Drive.writablePath(obj.path) || strings.EqualFold(obj.properties["NODELETE"], "YES") {
        return pmFalse
    }

    if m.Drive.dirs[obj.path] {
        if obj.path == desktopFolder || m.Drive.removeDirectory(obj.path) != rcOK {
            return pmFalse
        }
    } else if m.Drive.changeFile(obj.path, "", false) != rcOK {
        return pmFalse
    }

    delete(m.workplace, p[0])

    return pmTrue
}
