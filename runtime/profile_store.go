package pm

import (
    "cmp"
    "maps"
    "slices"
)

// PM1 topics 987 and 1054 cap a transferable profile value at 64 KiB.
// Separate bounds limit one decoded profile's payload and map overhead,
// and the number of guest descriptors retained by a process.
const (
    maxProfileValue   = 64 << 10
    maxProfileStorage = 8 << 20 // Bytes of names and values in one decoded profile.
    maxProfileEntries = 4096
    maxProfileHandles = 1024
)

// The virtual OS/2 system directory owns the two permanent profiles.
const (
    userProfilePath   = `C:\OS2\OS2.INI`
    systemProfilePath = `C:\OS2\OS2SYS.INI`
)

// profileStore maps process-local HINIs to canonical guest paths. Multiple
// handles for one file observe the same committed values on the drive.
type profileStore struct {
    user    string // Explicit CONFIG.SYS paths override the boot defaults.
    system  string
    handles map[int]string
    serial  int // Keep retired handle values invalid.
}

// profileName preserves the exact guest bytes for case-sensitive lookup.
// An empty component denotes a null pointer for enumeration or deletion.
type profileName struct {
    app string
    key string
}

// profileValues associates one binary payload with each application and key.
type profileValues map[profileName][]byte

// profileNames validates ASCIIZ selectors. A null application pointer ignores
// the key when enumerating applications, even if the key pointer is invalid.
func (m *Machine) profileNames(p params) (profileName, bool) {
    var name profileName

    for i, field := range []*string{&name.app, &name.key} {
        pointer := p[i + 1]

        if pointer == nullPointer {
            break
        }

        data, terminated, ok := m.unicodeUnits(pointer, maxGuestText + singleUnit, singleUnit)

        if !ok || !terminated || len(data) <= singleUnit {
            return profileName{}, false
        }

        *field = string(data[:len(data) - singleUnit])
    }

    return name, true
}

// profilePath resolves a predefined or private HINI to its first profile.
// HINI_PROFILE also checks the system file for missing keys during reads.
func (s *profileStore) profilePath(handle int) string {
    switch handle {
        case hiniProfile, hiniUserProfile:
            return cmp.Or(s.user, userProfilePath)

        case hiniSystemProfile:
            return cmp.Or(s.system, systemProfilePath)

        default:
            return s.handles[handle]
    }
}

// queryProfile reads one value or a double-NUL list of distinct names.
// A stable byte order makes repeated size and enumeration requests agree.
func (m *Machine) queryProfile(p params) ([]byte, int) {
    path := m.process.profiles.profilePath(p[0])

    if path == "" {
        return nil, pmerrInvalidINIHandle
    }

    name, ok := m.profileNames(p)

    if !ok {
        return nil, pmerrInvalidParm
    }

    return m.profileData(path, name, p[0] == hiniProfile)
}

// profileData is the common binary profile lookup used by PM and REXX.
// A combined read checks the user profile before the system profile.
func (m *Machine) profileData(path string, name profileName, combined bool) ([]byte, int) {
    first, code := m.loadProfile(path)

    if code != rcOK {
        return nil, code
    }

    if data, found := first[name]; name.key != "" && found {
        return data, rcOK
    }

    var second profileValues

    if combined {
        second, code = m.loadProfile(m.process.profiles.profilePath(hiniSystemProfile))

        if code != rcOK {
            return nil, code
        }
    }

    if name.key != "" {
        if data, found := second[name]; found {
            return data, rcOK
        }

        return nil, pmerrNotInIndex
    }

    names := make(map[string]bool)
    size := singleUnit

    for _, values := range []profileValues{first, second} {
        for entry := range values {
            part := entry.app

            if name.app != "" {
                if entry.app != name.app || entry.key == "" {
                    continue
                }

                part = entry.key
            }

            if !names[part] {
                size += len(part) + singleUnit
                names[part] = true
            }
        }
    }

    if len(names) == 0 {
        return nil, pmerrNotInIndex
    }

    if size > maxProfileValue {
        return nil, pmerrBufferTooSmall
    }

    list := make([]byte, 0, size)

    for _, part := range slices.Sorted(maps.Keys(names)) {
        list = append(list, part...)
        list = append(list, stringTerminator)
    }

    return append(list, stringTerminator), rcOK
}

// writeProfile commits a validated guest copy or removes a key, application
// or entire profile. A rejected replacement leaves the old payload intact.
func (m *Machine) writeProfile(p params, data []byte) int {
    path := m.process.profiles.profilePath(p[0])

    if path == "" {
        return m.pmFailure(pmerrInvalidINIHandle)
    }

    name, ok := m.profileNames(p)

    if !ok || p[1] == nullPointer && p[2] != nullPointer ||
        name.key == "" && data != nil {
        return m.pmFailure(pmerrInvalidParm)
    }

    if code := m.updateProfile(path, name, data); code != rcOK {
        return m.pmFailure(code)
    }

    return pmTrue
}

// updateProfile applies a validated write or deletion and returns a status
// without changing the PM error state of non-PM callers.
func (m *Machine) updateProfile(path string, name profileName, data []byte) int {
    current, code := m.loadProfile(path)

    if code != rcOK {
        return code
    }

    values := maps.Clone(current)

    if data == nil {
        for entry := range values {
            if (name.app == "" || entry.app == name.app) && (name.key == "" || entry.key == name.key) {
                delete(values, entry)
            }
        }
    } else {
        delete(values, profileName{app: name.app}) // Replace an empty application record.

        values[name] = data
    }

    if len(values) > maxProfileEntries {
        return pmerrMemoryAlloc
    }

    remaining := maxProfileStorage

    for entry, value := range values {
        remaining -= len(entry.app) + len(entry.key) + len(value)

        if remaining < 0 {
            return pmerrMemoryAlloc
        }
    }

    return m.saveProfile(path, values)
}
