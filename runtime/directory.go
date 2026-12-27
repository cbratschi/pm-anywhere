package pm

import (
    "path"
    "sort"
    "strings"

    "golang.org/x/text/encoding/charmap"
)

// directoryEntry contains only the metadata exposed by the private drive.
type directoryEntry struct {
    name       string
    size       int
    attributes int
    eaSize     int // Packed extended attributes in bytes, before the empty-list minimum.
}

// pathInfo supports standard file status, EA size and canonical name queries.
func (m *Machine) pathInfo(p params) int {
    return m.fileInfo(m.Drive.resolve(m.text(p[0])), p)
}

// fileInfo shares the OS/2 FILESTATUS layout for paths and open handles.
func (m *Machine) fileInfo(k string, p params) int {
    buf, ok := m.Drive.files[k]
    attr := 32

    if k != "" && k[0] != 'C' {
        attr |= 1
    }

    if m.Drive.dirs[k] {
        attr = 16
        ok = true
    }

    if k == "" {
        return rcPathNotFound
    }

    if p[1] == 5 {
        if p[3] <= len(k) {
            return rcBufferOverflow
        }

        m.putText(p[2], k, p[3])

        return 0
    }

    if !ok {
        return rcFileNotFound
    }

    size := fileStatusSize(p[1])

    if size == 0 {
        return rcInvalidLevel
    }

    if p[3] < size {
        return rcBufferOverflow
    }

    m.writeFileStatus(p[2], p[1], len(buf), attr, len(m.Drive.ea[k]))

    return 0
}

// fileStatusSize returns the byte length of a standard or extended-attribute
// status record. Levels 11 and 12 use two 64-bit byte counts.
func fileStatusSize(level int) int {
    switch level {
        case 1:
            return 24

        case 2:
            return 28

        case 11:
            return 32

        case 12:
            return 36
    }

    return 0
}

// writeFileStatus writes the shared part of FILESTATUS and FILEFINDBUF
// records. Virtual file sizes fit in the low word even in large-file mode.
func (m *Machine) writeFileStatus(address, level, size, attributes, eaSize int) {
    if level >= 11 {
        m.words(address, 0, 0, 0, size, 0, size, 0, attributes)
    } else {
        m.words(address, 0, 0, 0, size, size, attributes)
    }

    if level == 2 || level == 12 {
        m.words(address + fileStatusSize(level) - 4, max(4, eaSize))
    }
}

// setFileInfo stores a bounded FEA2 list on a writable file or directory.
// Both DosSetFileInfo and DosSetPathInfo pass an EAOP2 for level two.
func (m *Machine) setFileInfo(key string, p params) int {
    if _, exists := m.Drive.files[key]; !exists && !m.Drive.dirs[key] {
        return rcFileNotFound
    }

    if key[0] != 'C' {
        return rcAccessDenied
    }

    if p[1] != 2 {
        return rcInvalidLevel
    }

    if p[3] < 12 || p[2] == 0 {
        return rcBufferOverflow
    }

    address := m.word(p[2] + 4)

    if address == 0 {
        return 0
    }

    size := m.word(address)

    if size < 4 || size > 65536 {
        return rcEAListInconsistent
    }

    if m.Drive.ea == nil {
        m.Drive.ea = make(map[string][]byte)
    }

    m.Drive.ea[key] = m.read(address, size)

    return 0
}

// findFirst snapshots names so guest writes cannot reorder an active search.
func (m *Machine) findFirst(p params) int {
    level := p[6]

    if fileStatusSize(level) == 0 {
        return rcInvalidLevel
    }

    if len(m.searches) >= 64 {
        return rcTooManyOpenFiles
    }

    mask := m.Drive.resolve(m.text(p[0]))

    if mask == "" {
        return rcPathNotFound
    }

    mask = strings.ReplaceAll(mask, "\\", "/")

    if strings.HasSuffix(mask, "/*.*") {
        mask = strings.TrimSuffix(mask, "*.*") + "*"
    }

    dirMask, pattern := path.Split(mask)
    pattern = strings.ReplaceAll(pattern, "[", "[[]")
    matches := func(name string) bool {
        dir, base := path.Split(name)

        if dir != dirMask {
            return false
        }

        ok, _ := path.Match(pattern, base)

        return ok
    }

    var entries []directoryEntry

    if p[2] & (16 | 16 << 8) != 0 {
        // Dot entries describe the virtual directory only. Never resolve a
        // guest traversal against the host or expose a parent above a root.
        if len(dirMask) > 3 &&
            m.Drive.dirs[strings.ReplaceAll(strings.TrimSuffix(dirMask, "/"), "/", "\\")] {
            for _, name := range []string{".", ".."} {
                if ok, _ := path.Match(pattern, name); ok {
                    entries = append(entries, directoryEntry{name: name, attributes: 16})
                }
            }
        }

        for dir := range m.Drive.dirs {
            unix := strings.ReplaceAll(dir, "\\", "/")

            if len(dir) > 3 && matches(unix) {
                entries = append(entries, directoryEntry{name: path.Base(unix), attributes: 16})
            }
        }

        sort.Slice(entries, func(i, j int) bool { return entries[i].name < entries[j].name })
    }

    for _, name := range m.Drive.Names() {
        unix := strings.ReplaceAll(name, "\\", "/")

        if p[2] & (16 << 8) == 0 && matches(unix) {
            attr := 32

            if name[0] != 'C' {
                attr |= 1
            }

            entries = append(entries, directoryEntry{
                name:       path.Base(unix),
                size:       len(m.Drive.files[name]),
                attributes: attr,
                eaSize:     len(m.Drive.ea[name]),
            })
        }
    }

    if len(entries) == 0 {
        m.words(p[5], 0)

        return rcNoMoreFiles
    }

    if m.searches == nil {
        m.searches = make(map[int]*search)
    }

    handle := m.next()
    m.searches[handle] = &search{entries, level}

    m.words(p[1], handle)

    rc := m.findNext(handle, p[3], p[4], p[5])

    if rc != 0 {
        delete(m.searches, handle)
    }

    return rc
}

// search tracks the remaining FILEFINDBUF3 or FILEFINDBUF4 results.
type search struct {
    remaining []directoryEntry
    level     int
}

// findNext writes one complete record. A zero oNextEntryOffset marks the end
// of this buffer, and a later DosFindNext retrieves the next matching name.
func (m *Machine) findNext(handle, out, capacity, count int) int {
    s := m.searches[handle]

    if s == nil {
        return rcInvalidHandle
    }

    m.words(count, 0)

    if len(s.remaining) == 0 {
        return rcNoMoreFiles
    }

    e := s.remaining[0]
    name, err := charmap.CodePage850.NewEncoder().Bytes([]byte(e.name))
    if err != nil {
        return rcInvalidName
    }

    offset := 4 + fileStatusSize(s.level)

    if capacity < offset + len(name) + 2 {
        return rcBufferOverflow
    }

    m.words(out, 0)
    m.writeFileStatus(out + 4, s.level, e.size, e.attributes, e.eaSize)
    m.write(out + offset, append(append([]byte{byte(len(name))}, name...), 0))
    m.words(count, 1)

    s.remaining = s.remaining[1:]

    return 0
}

// searchPath implements DosSearchPath against the guest drive and the
// PATH supplied in the process environment. Never consult the host PATH.
func (m *Machine) searchPath(p params) int {
    flags, dirs, name := p[0], m.text(p[1]), m.text(p[2])

    if flags &^ 7 != 0 || name == "" {
        return rcInvalidParameter
    }

    if flags & 2 != 0 {
        if !strings.EqualFold(dirs, "PATH") {
            return rcEnvVarNotFound
        }

        dirs = m.text(env + len("PATH="))
    }

    if flags & 1 != 0 {
        dirs = ".;" + dirs
    }

    for dir := range strings.SplitSeq(dirs, ";") {
        if dir == "" {
            continue
        }

        k := m.Drive.resolve(strings.TrimRight(dir, "\\/") + "\\" + name)

        if _, ok := m.Drive.files[k]; ok {
            if len(k) >= p[4] {
                return rcBufferOverflow
            }

            m.putText(p[3], k, p[4])

            return 0
        }
    }

    return rcFileNotFound
}
