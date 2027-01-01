package pm

import (
    "bytes"
    "math"
    "strconv"
    "unicode/utf8"
)

// The predefined HINI values are guest ULONGs from PMSHL.H. PM Reference I,
// topics 948 through 1068, describes the search order and WinGetLastError codes.
const (
    hiniProfile       = 0          // HINI_PROFILE reads both profiles and writes the user profile.
    hiniUserProfile   = 0xffffffff // HINI_USERPROFILE.
    hiniSystemProfile = 0xfffffffe // HINI_SYSTEMPROFILE.

    pmerrBufferTooSmall   = 0x110b // PMERR_BUFFER_TOO_SMALL
    pmerrInvalidINIHandle = 0x1115 // PMERR_INVALID_INI_FILE_HANDLE
    pmerrSystemOrUserINI  = 0x1124 // PMERR_INI_FILE_IS_SYS_OR_USER
    pmerrOpeningINIFile   = 0x1301 // PMERR_OPENING_INI_FILE
    pmerrNotInIndex       = 0x1304 // PMERR_NOT_IN_IDX
    pmerrMemoryAlloc      = 0x1309 // PMERR_MEMORY_ALLOC
    pmerrInvalidASCIIZ    = 0x130c // PMERR_INVALID_ASCIIZ
)

// prfQueryProfile reports both boot profiles and their ASCIIZ byte counts.
// A zero capacity queries a size without dereferencing that buffer. Short
// buffers receive a terminated prefix and the full required length.
func (m *Machine) prfQueryProfile(p params) int {
    const (
        //PRFPROFILE holds two x86 ULONG capacity and PSZ address pairs
        nameAddress = dwordBytes
        nameRecord  = nameAddress + dwordBytes
        systemName  = nameRecord
        packetBytes = systemName + nameRecord
        sizeOnly    = 0
    )

    packet := p[1]

    if !m.guestBuffer(packet, packetBytes, dataPermissions) {
        return m.pmFailure(pmerrInvalidParm)
    }

    user := m.word(packet)
    userBuffer := m.word(packet + nameAddress)
    system := m.word(packet + systemName)
    systemBuffer := m.word(packet + systemName + nameAddress)
    userPath := m.process.profiles.profilePath(hiniUserProfile)
    systemPath := m.process.profiles.profilePath(hiniSystemProfile)
    userBytes := utf8.RuneCountInString(userPath) + singleUnit
    systemBytes := utf8.RuneCountInString(systemPath) + singleUnit

    if user != sizeOnly && !m.guestBuffer(userBuffer, min(user, userBytes), writeAccess) ||
        system != sizeOnly && !m.guestBuffer(systemBuffer, min(system, systemBytes), writeAccess) {
        return m.pmFailure(pmerrInvalidParm)
    }

    m.putText(userBuffer, userPath, user)
    m.putText(systemBuffer, systemPath, system)
    m.words(packet, userBytes)
    m.words(packet + systemName, systemBytes)

    return pmTrue
}

// prfOpenProfile reserves a process-local HINI for a writable guest path.
// Reopening a private file returns an independent handle to the same data.
func (m *Machine) prfOpenProfile(p params) int {
    raw, terminated, ok := m.unicodeUnits(p[1], guestPathBytes, singleUnit)

    if !ok || !terminated || m.Drive == nil {
        return m.pmFailure(pmerrOpeningINIFile)
    }

    name := decode(raw[:len(raw) - singleUnit])
    path := m.Drive.resolve(name)

    if path == m.process.profiles.profilePath(hiniUserProfile) || path == m.process.profiles.profilePath(hiniSystemProfile) {
        return m.pmFailure(pmerrSystemOrUserINI)
    }

    if path == "" || path != m.Drive.SavePath(path) || m.Drive.metadata[path].attributes & fileReadOnly != 0 {
        return m.pmFailure(pmerrOpeningINIFile)
    }

    s := &m.process.profiles

    if len(s.handles) >= maxProfileHandles || s.serial >= math.MaxInt32 {
        return m.pmFailure(pmerrMemoryAlloc)
    }

    values, code := m.loadProfile(path)

    if code != rcOK {
        return m.pmFailure(code)
    }

    if _, exists := m.Drive.files[path]; !exists {
        if code := m.saveProfile(path, values); code != rcOK {
            return m.pmFailure(code)
        }
    }

    if s.handles == nil {
        s.handles = make(map[int]string)
    }

    s.serial++

    s.handles[s.serial] = path

    return s.serial
}

// prfCloseProfile retires only this private handle. PM owns both defaults.
func (m *Machine) prfCloseProfile(p params) int {
    h := p[0]

    if h == hiniProfile || h == hiniUserProfile || h == hiniSystemProfile {
        return m.pmFailure(pmerrSystemOrUserINI)
    }

    if m.process.profiles.handles[h] == "" {
        return m.pmFailure(pmerrInvalidINIHandle)
    }

    delete(m.process.profiles.handles, h)

    return pmTrue
}

// prfQueryProfileData copies binary values intact. An undersized scalar
// buffer keeps its previous data. PM1 topic 987 requires a partial copy
// and FALSE for an undersized enumeration buffer.
func (m *Machine) prfQueryProfileData(p params) int {
    if !m.guestBuffer(p[4], dwordBytes, dataPermissions) {
        return m.pmFailure(pmerrInvalidParm)
    }

    data, code := m.queryProfile(p)

    if code != rcOK {
        return m.pmFailure(code)
    }

    capacity := m.word(p[4])
    count := min(capacity, len(data))
    list := p[1] == nullPointer || p[2] == nullPointer

    if !list && count < len(data) {
        return m.pmFailure(pmerrBufferTooSmall)
    }

    if p[3] == nullPointer || count > 0 && !m.guestBuffer(p[3], count, writeAccess) {
        return m.pmFailure(pmerrInvalidParm)
    }

    m.write(p[3], data[:count])

    if count < len(data) {
        m.words(p[4], count)

        return m.pmFailure(pmerrBufferTooSmall)
    }

    if list {
        count -= singleUnit
    }

    m.words(p[4], count)

    return pmTrue
}

// prfQueryProfileSize reports the storage needed for the complete result,
// including the extra NUL that terminates an enumeration.
func (m *Machine) prfQueryProfileSize(p params) int {
    if !m.guestBuffer(p[3], dwordBytes, writeAccess) {
        return m.pmFailure(pmerrInvalidParm)
    }

    data, code := m.queryProfile(p)

    m.words(p[3], len(data))

    if code != rcOK {
        return m.pmFailure(code)
    }

    return pmTrue
}

// prfWriteProfileData stores exactly ulDataLen bytes, including embedded NULs.
// PM1 topic 1054 reserves a null data pointer and zero length for deletion.
func (m *Machine) prfWriteProfileData(p params) int {
    address, size := p[3], p[4]

    if size < 0 || size > maxProfileValue || size > 0 && !m.guestBuffer(address, size, readAccess) {
        return m.pmFailure(pmerrInvalidParm)
    }

    if address == nullPointer {
        return m.writeProfile(p, nil)
    }

    return m.writeProfile(p, m.read(address, size))
}

// prfWriteProfileString retains the terminator. An empty string is a value,
// while a null pointer deletes the requested key or application.
func (m *Machine) prfWriteProfileString(p params) int {
    if p[3] == nullPointer {
        return m.writeProfile(p, nil)
    }

    data, terminated, ok := m.unicodeUnits(p[3], maxProfileValue, singleUnit)

    if !ok || !terminated {
        return m.pmFailure(pmerrInvalidASCIIZ)
    }

    return m.writeProfile(p, data)
}

// prfQueryProfileInt reads the signed decimal prefix of an existing key.
// PM1 topic 998 distinguishes nonnumeric data (zero) from a missing value.
func (m *Machine) prfQueryProfileInt(p params) int {
    if p[1] == nullPointer || p[2] == nullPointer {
        return m.pmFailure(pmerrInvalidParm)
    }

    data, code := m.queryProfile(p)

    if code == pmerrNotInIndex {
        return p[3]
    }

    if code != rcOK {
        return m.pmFailure(code)
    }

    end := 0

    if len(data) > 0 && (data[0] == '-' || data[0] == '+') {
        end++
    }

    for end < len(data) && data[end] >= '0' && data[end] <= '9' {
        end++
    }

    //decimal conversion supplies zero for a missing digit and saturates a signed LONG
    const decimal = 10 // Integer profile keys use base ten.

    value, _ := strconv.ParseInt(string(data[:end]), decimal, dwordBits)

    return int(uint32(value))
}

// prfQueryProfileString copies a terminated value or its default. A complete
// list excludes only the final extra NUL from its count (PM1 topic 1028).
func (m *Machine) prfQueryProfileString(p params) int {
    if p[4] == nullPointer || p[5] <= 0 {
        return m.pmFailure(pmerrInvalidParm)
    }

    list := p[1] == nullPointer || p[2] == nullPointer
    data, code := m.queryProfile(p)

    if code == pmerrNotInIndex && !list && p[3] != nullPointer {
        fallback, terminated, ok := m.unicodeUnits(p[3], maxProfileValue, singleUnit)

        if !ok || !terminated {
            return m.pmFailure(pmerrInvalidASCIIZ)
        }

        data = fallback
    } else if code != rcOK {
        return m.pmFailure(code)
    }

    if !list {
        end := bytes.IndexByte(data, stringTerminator)

        if end < 0 {
            return m.pmFailure(pmerrInvalidASCIIZ)
        }

        data = data[:end + singleUnit]
    }

    count := min(len(data), p[5])

    if !m.guestBuffer(p[4], count, writeAccess) {
        return m.pmFailure(pmerrInvalidParm)
    }

    if count < len(data) {
        m.pmFailure(pmerrBufferTooSmall)

        if !list {
            m.write(p[4], data[:count - singleUnit])
            m.write(p[4] + count - singleUnit, []byte{stringTerminator})

            return count
        }
    }

    m.write(p[4], data[:count])

    if list && count == len(data) {
        count -= singleUnit
    }

    return count
}
