package pm

import (
    "maps"
    "slices"
    "strconv"
    "strings"

    "golang.org/x/text/encoding/charmap"
)

// The standard location table contains little-endian HOBJECT values. Save
// our own class data in a separate section: native SOM object records in an
// existing user profile must never be parsed or rewritten as our format.
const (
    workplaceLocations   = "PM_Workplace:Location"
    workplaceDefinitions = "PM Anywhere:Workplace"
    firstStoredObject    = wordMask + 1 // Disjoint from the 16-bit presentation handle allocator.
    objectRadix          = 16           // Printed hexadecimal HOBJECT key.
)

// freeWorkplaceHandle reserves a stable identity across workspace restarts.
// Transient file queries still use process-local presentation handles.
func (m *Machine) freeWorkplaceHandle() int {
    if len(m.workplace) >= maxWorkplaceObjects {
        return nullHandle
    }

    for index := range maxWorkplaceObjects {
        handle := firstStoredObject + index

        if m.workplace[handle] == nil {
            return handle
        }
    }

    return nullHandle
}

// encodeWorkplaceObject serializes class, path and sorted name/value pairs
// as NUL-terminated CP850 fields, preserving punctuation in command lines.
func encodeWorkplaceObject(obj *workplaceObject) ([]byte, bool) {
    fields := []string{obj.class, obj.path}

    for _, key := range slices.Sorted(maps.Keys(obj.properties)) {
        fields = append(fields, key, obj.properties[key])
    }

    record, err := charmap.CodePage850.NewEncoder().Bytes([]byte(strings.Join(fields, "\x00") + "\x00"))

    return record, err == nil && len(record) <= maxProfileValue
}

// decodeWorkplaceObject accepts only validated guest paths in the current
// workspace. A malformed record must not turn a program into a file handle.
func (m *Machine) decodeWorkplaceObject(record []byte) *workplaceObject {
    const (
        header     = 2 // Class and directory.
        pairFields = 2 // A property name followed by its value.
    )

    if len(record) == 0 || record[len(record) - 1] != stringTerminator {
        return nil
    }

    fields := strings.Split(decode(record[:len(record) - 1]), "\x00")

    if len(fields) < header || (len(fields) - header) % pairFields != 0 {
        return nil
    }

    class, path := fields[0], fields[1]

    if class != wpFolder && class != wpProgram && class != wpShadow ||
        !strings.HasPrefix(path, "C:\\") || m.Drive.resolve(path) != path || !m.Drive.dirs[path] {
        return nil
    }

    obj := &workplaceObject{class: class, path: path, properties: make(map[string]string)}

    for i := header; i < len(fields); i += pairFields {
        key := fields[i]

        if _, found := obj.properties[key]; found || key == "" {
            return nil
        }

        obj.properties[key] = fields[i + 1]
    }

    if obj.properties["TITLE"] == "" || class == wpShadow && obj.properties["SHADOWID"] == "" {
        return nil
    }

    return obj
}

// loadWorkplace restores persisted identities before the first shell call.
// Do not resolve a record through an ID that belongs to another object.
func (m *Machine) loadWorkplace() {
    if m.workplace != nil {
        return
    }

    m.workplace = make(workplaceState)
    values, rc := m.loadProfile(m.process.profiles.profilePath(hiniUserProfile))

    if rc != rcOK {
        return
    }

    for key, record := range values {
        if key.app != workplaceDefinitions {
            continue
        }

        handle, err := strconv.ParseUint(key.key, objectRadix, dwordBits)

        if err != nil || handle < firstStoredObject || handle >= firstStoredObject + maxWorkplaceObjects ||
            strconv.FormatUint(handle, objectRadix) != key.key {
            continue
        }

        obj := m.decodeWorkplaceObject(record)

        if obj == nil {
            continue
        }

        if id := obj.properties["OBJECTID"]; id != "" {
            link := values[profileName{workplaceLocations, id}]

            if !validObjectID(id) || len(link) != dwordBytes || le.Uint32(link) != uint32(handle) {
                continue
            }
        }

        m.workplace[int(handle)] = obj
    }
}

// storeWorkplaceObject updates the location and its class properties in one
// profile write. A nil replacement removes only the matching object record.
func (m *Machine) storeWorkplaceObject(handle int, obj *workplaceObject) bool {
    values, rc := m.loadProfile(m.process.profiles.profilePath(hiniUserProfile))

    if rc != rcOK {
        return false
    }

    key := profileName{workplaceDefinitions, strconv.FormatInt(int64(handle), objectRadix)}

    if old := m.workplace[handle]; old != nil {
        id := old.properties["OBJECTID"]
        name := profileName{workplaceLocations, id}

        if link := values[name]; id != "" && len(link) == dwordBytes && le.Uint32(link) == uint32(handle) {
            delete(values, name)
        }
    } else if _, duplicate := values[key]; duplicate {
        return false
    }

    if obj == nil {
        delete(values, key)
    } else {
        record, ok := encodeWorkplaceObject(obj)

        if !ok {
            return false
        }

        values[key] = record

        if id := obj.properties["OBJECTID"]; id != "" {
            name := profileName{workplaceLocations, id}

            if _, duplicate := values[name]; duplicate {
                return false
            }

            values[name] = le.AppendUint32(nil, uint32(handle))
        }
    }

    return m.saveProfile(m.process.profiles.profilePath(hiniUserProfile), values) == rcOK
}
