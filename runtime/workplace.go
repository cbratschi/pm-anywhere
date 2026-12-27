package pm

import (
    "maps"
    "strings"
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
        name = "C:\\DESKTOP"

        if _, exists := m.Drive.files[name]; exists {
            return 0
        }

        m.Drive.dirs[name] = true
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

// setObjectData validates setup changes before replacing the previous values.
// Unsupported commands, in particular program execution, never reach the host.
func (m *Machine) setObjectData(obj *workplaceObject, setup string) int {
    if obj.path[0] != 'C' || setup == "" {
        return 0
    }

    properties := maps.Clone(obj.properties)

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
    }

    obj.properties = properties

    return 1
}

// transferObject copies or renames a virtual file into a guest folder. It
// refuses collisions, honors read-only mounts and preserves extended attributes.
func (m *Machine) transferObject(handle, folder int, move bool) int {
    source, destination := m.workplace[handle], m.workplace[folder]

    if destination == nil || !m.Drive.dirs[destination.path] ||
        destination.path[0] != 'C' || m.Drive.dirs[source.path] {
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

// workplaceAPI provides session-scoped file object operations. Empty virtual
// folders can be removed but a drive root or active desktop cannot.
func (m *Machine) workplaceAPI(api string, p params) int {
    if api == "WinQueryObject" {
        return m.queryObject(m.text(p[0]))
    }

    obj := m.workplace[p[0]]

    if obj == nil || !m.objectExists(obj.path) {
        return 0
    }

    switch api {
        case "WinOpenObject":
            if p[1] != 0 && p[1] != 1 && p[1] != 101 {
                return 0
            }

            if obj.path == m.Name {
                m.activeWindow = m.frameHWND

                return 1
            }

            //files require an association. Resubmitting one to its caller loops
            //through WinOpenObject when the caller delegates the file to WPS
            if !m.InBrowser() || !m.Drive.dirs[obj.path] {
                return 0
            }

            //queue navigation on the existing virtual browser, never a host shell
            m.queueAddress(obj.path)

            return 1

        case "WinSetObjectData":
            return m.setObjectData(obj, m.text(p[1]))

        case "WinMoveObject", "WinCopyObject":
            if p[2] != 0 {
                return 0
            }

            return m.transferObject(p[0], p[1], api == "WinMoveObject")

        case "WinDestroyObject":
            if obj.path[0] != 'C' || strings.EqualFold(obj.properties["NODELETE"], "YES") {
                return 0
            }

            if m.Drive.dirs[obj.path] {
                if obj.path == "C:\\DESKTOP" || m.Drive.removeDirectory(obj.path) != 0 {
                    return 0
                }
            } else if m.Drive.changeFile(obj.path, "", false) != 0 {
                return 0
            }

            delete(m.workplace, p[0])

            return 1
    }

    return 0
}

// winQueryObject resolves a virtual object name or guest drive path.
func (m *Machine) winQueryObject(p params) int {
    return m.queryObject(m.text(p[0]))
}

// winOpenObject activates the current guest or navigates an existing virtual browser
// to a directory.
func (m *Machine) winOpenObject(p params) int {
    const (
        defaultView = 0   // Use the object's default view.
        openView    = 1   // Request the standard view.
        folderView  = 101 // Request a folder contents view.
    )

    obj := m.workplace[p[0]]

    if obj == nil || !m.objectExists(obj.path) {
        return pmFalse
    }

    if p[1] != defaultView && p[1] != openView && p[1] != folderView {
        return pmFalse
    }

    if obj.path == m.Name {
        m.activeWindow = m.frameHWND

        return pmTrue
    }

    //files require an association. Resubmitting one to its caller loops
    //through WinOpenObject when the caller delegates the file to WPS
    if !m.InBrowser() || !m.Drive.dirs[obj.path] {
        return pmFalse
    }

    //queue navigation on the existing virtual browser, never a host shell
    m.queueAddress(obj.path)

    return pmTrue
}

// winSetObjectData applies supported setup properties to a live guest object.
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

    if obj.path[0] != 'C' || strings.EqualFold(obj.properties["NODELETE"], "YES") {
        return pmFalse
    }

    if m.Drive.dirs[obj.path] {
        if obj.path == "C:\\DESKTOP" || m.Drive.removeDirectory(obj.path) != rcOK {
            return pmFalse
        }
    } else if m.Drive.changeFile(obj.path, "", false) != rcOK {
        return pmFalse
    }

    delete(m.workplace, p[0])

    return pmTrue
}
