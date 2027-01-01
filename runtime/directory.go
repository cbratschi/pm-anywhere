package pm

import (
    "path"
    "sort"
    "strings"
)

// directoryEntry contains only the metadata exposed by the private drive.
type directoryEntry struct {
    name string
    size int
    fileMetadata
    eaSize int // Packed extended attributes in bytes, before the empty-list minimum.
}

// directoryEntry snapshots a file or directory for both status and search
// results. Dot entries use the metadata of the corresponding real folder.
func (d *Drive) directoryEntry(key, name string) directoryEntry {
    return directoryEntry{
        name:         name,
        size:         d.fileSize(key),
        fileMetadata: d.metadata[key],
        eaSize:       len(d.ea[key]),
    }
}

// pathInfo supports standard file status, EA values and canonical name queries.
func (m *Machine) pathInfo(p params) int {
    name := m.pathText(p[0])

    if diskettePath(name) {
        return rcNotReady
    }

    return m.fileInfo(m.Drive.resolve(name), p)
}

// fileInfo shares the OS/2 FILESTATUS layout for paths and open handles.
func (m *Machine) fileInfo(k string, p params) int {
    if k == "" {
        return rcPathNotFound
    }

    if p[1] == filQueryFullName {
        _, rc := m.writePath(p[2], p[3], k)

        return rc
    }

    _, service := m.systemResource(k)

    if _, ok := m.Drive.files[k]; !ok && !m.Drive.dirs[k] && !service {
        return rcFileNotFound
    }

    if p[1] == filQueryEAsFromList {
        return m.queryAttributes(k, p[2], p[3])
    }

    size := fileStatusSize(p[1])

    if size == 0 {
        return rcInvalidLevel
    }

    //older runtimes pass FILESTATUS with a USHORT attribute field
    const shortStatus = statusAttributes + wordBytes

    entry := m.Drive.directoryEntry(k, "")

    if service {
        entry.fileMetadata = systemStatus
    }

    if p[1] == filStandard && p[3] == shortStatus && p[2] != nullPointer {
        m.words(
            p[2],
            entry.created,
            entry.accessed,
            entry.written,
            entry.size,
            m.Drive.allocatedBytes(entry.size),
        )

        var attributes [wordBytes]byte

        le.PutUint16(attributes[:], uint16(entry.attributes))
        m.write(p[2] + statusAttributes, attributes[:])

        return rcOK
    }

    if p[3] < size || p[2] == nullPointer {
        return rcBufferOverflow
    }

    m.writeFileStatus(p[2], p[1], entry)

    return 0
}

// fileStatusSize returns the byte length of a standard or extended-attribute
// status record. Levels 11 and 12 use two 64-bit byte counts.
func fileStatusSize(level int) int {
    switch level {
        case filStandard:
            return statusBytes

        case filQueryEASize:
            return statusBytes + dwordBytes

        case filStandardL:
            return statusBytesL

        case filQueryEASizeL:
            return statusBytesL + dwordBytes
    }

    return 0
}

// writeFileStatus writes FILESTATUS and FILEFINDBUF fields in guest order.
// Large-file levels include the high ULONG of both the logical length and
// the allocated length. The original layouts have one ULONG per size.
func (m *Machine) writeFileStatus(address, level int, entry directoryEntry) {
    allocated := m.Drive.allocatedBytes(entry.size)

    m.words(address, entry.created, entry.accessed, entry.written)

    if level == filStandardL || level == filQueryEASizeL {
        m.words(
            address + statusSize,
            entry.size,
            entry.size >> dwordBits,
            allocated,
            allocated >> dwordBits,
            entry.attributes,
        )
    } else {
        m.words(address + statusSize, entry.size, allocated, entry.attributes)
    }

    if level == filQueryEASize || level == filQueryEASizeL {
        m.words(address + fileStatusSize(level) - dwordBytes, max(eaListHeader, entry.eaSize))
    }
}

// setFileInfo updates timestamps or attributes on a writable file or directory.
// Both DosSetFileInfo and DosSetPathInfo pass an EAOP2 for level two.
func (m *Machine) setFileInfo(key string, p params) int {
    if key == "" {
        return rcPathNotFound
    }

    if systemReserved(key) {
        return rcAccessDenied
    }

    if _, exists := m.Drive.files[key]; !exists && !m.Drive.dirs[key] {
        return rcFileNotFound
    }

    if !m.Drive.writablePath(key) {
        return rcAccessDenied
    }

    if p[1] == filStandard || p[1] == filStandardL {
        return m.setFileStatus(key, p)
    }

    if p[1] != filQueryEASize {
        return rcInvalidLevel
    }

    if p[3] < eaOpSize || p[2] == nullPointer {
        return rcBufferOverflow
    }

    address := m.word(p[2] + eaFullList)

    if address == nullPointer {
        return rcOK
    }

    return m.changeAttributes(key, p[2], address)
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

    name := m.pathText(p[0])

    if diskettePath(name) {
        return rcNotReady
    }

    mask := m.Drive.resolve(name)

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

    if p[2] & fileDirectory != 0 {
        // Dot entries describe the virtual directory only. Never resolve a
        // guest traversal against the host or expose a parent above a root.
        dir := strings.ReplaceAll(strings.TrimSuffix(dirMask, "/"), "/", "\\")

        if m.Drive.dirs[dir] {
            for _, name := range []string{".", ".."} {
                key := dir

                if name == ".." {
                    key = parentDir(dir)
                }

                if ok, _ := path.Match(pattern, name); ok && m.Drive.metadata[key].matchesAttributes(p[2]) {
                    entries = append(entries, m.Drive.directoryEntry(key, name))
                }
            }
        }

        for dir := range m.Drive.dirs {
            unix := strings.ReplaceAll(dir, "\\", "/")

            if dir != parentDir(dir) && matches(unix) && m.Drive.metadata[dir].matchesAttributes(p[2]) {
                entries = append(entries, m.Drive.directoryEntry(dir, path.Base(unix)))
            }
        }

        sort.Slice(entries, func(i, j int) bool { return entries[i].name < entries[j].name })
    }

    firstFile := len(entries)

    for _, name := range m.Drive.Names() {
        unix := strings.ReplaceAll(name, "\\", "/")

        if matches(unix) && m.Drive.metadata[name].matchesAttributes(p[2]) {
            entries = append(entries, m.Drive.directoryEntry(name, path.Base(unix)))
        }
    }

    if systemStatus.matchesAttributes(p[2]) {
        physical := len(entries)

        for name := range systemCatalog {
            unix := strings.ReplaceAll(name, "\\", "/")

            if _, visible := m.systemResource(name); visible && matches(unix) {
                entry := m.Drive.directoryEntry(name, path.Base(unix))
                entry.fileMetadata = systemStatus
                entries = append(entries, entry)
            }
        }

        if len(entries) != physical {
            files := entries[firstFile:]

            sort.Slice(files, func(i, j int) bool { return files[i].name < files[j].name })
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

    //a process may change its code page between DosFindFirst and DosFindNext
    codec := m.fileEncoding()

    for len(s.remaining) != 0 {
        entry := s.remaining[0]
        name, available := codec.encode(entry.name)

        if available {
            return m.writeFindEntry(s, entry, name, out, capacity, count)
        }

        s.remaining = s.remaining[1:]
    }

    return rcNoMoreFiles
}

// writeFindEntry consumes one matching entry only after the full record
// fits in the caller's buffer. The length prefix excludes the ASCIIZ NUL.
func (m *Machine) writeFindEntry(s *search, e directoryEntry, name []byte, out, capacity, count int) int {
    const (
        nameOverhead = 2 // UCHAR cchName and the trailing NUL.
        oneEntry     = 1 // Each result terminates the chain in this buffer.
        lastEntry    = 0 // No following oNextEntryOffset.
    )

    offset := findStatus + fileStatusSize(s.level)

    if capacity < offset + len(name) + nameOverhead {
        return rcBufferOverflow
    }

    m.words(out, lastEntry)
    m.writeFileStatus(out + findStatus, s.level, e)
    m.write(out + offset, append(append([]byte{byte(len(name))}, name...), stringTerminator))
    m.words(count, oneEntry)

    s.remaining = s.remaining[1:]

    return rcOK
}

// searchPath implements DosSearchPath against virtual files and path lists
// from the guest environment. No host directory or variable is consulted.
func (m *Machine) searchPath(p params) int {
    const (
        searchCurDirectory  = 0x01 // SEARCH_CUR_DIRECTORY prepends the working directory.
        searchEnvironment   = 0x02 // SEARCH_ENVIRONMENT names a guest path variable.
        searchIgnoreNetErrs = 0x04 // SEARCH_IGNORENETERRS is inert on local drives.
        searchFlags         = searchCurDirectory | searchEnvironment | searchIgnoreNetErrs
    )

    flags, dirs, name := p[0], m.pathText(p[1]), m.pathText(p[2])

    if flags &^ searchFlags != 0 || name == "" {
        return rcInvalidParameter
    }

    if flags & searchEnvironment != 0 {
        value := m.environmentValue(dirs)

        if value == nullPointer {
            return rcEnvVarNotFound
        }

        dirs = m.pathText(value)
    }

    if flags & searchCurDirectory != 0 {
        dirs = ".;" + dirs
    }

    for dir := range strings.SplitSeq(dirs, ";") {
        if dir == "" {
            continue
        }

        k := m.Drive.resolve(strings.TrimRight(dir, "\\/") + "\\" + name)

        if m.searchableFile(k) {
            _, rc := m.writePath(p[3], p[4], k)

            return rc
        }
    }

    //clear a stale path on a miss because OS/2 leaves the output unspecified
    if p[4] > 0 && m.guestBuffer(p[3], singleUnit, writeAccess) {
        m.write(p[3], []byte{stringTerminator})
    }

    return rcFileNotFound
}
