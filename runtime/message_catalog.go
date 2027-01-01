package pm

import (
    "fmt"
    "strings"

    "pmanywhere/internal/hostfile"
    "pmanywhere/internal/nls"
)

// catalogMessage reads an OS/2 MKMSGF v2 record. Each little-endian index
// points to a type byte followed by the counted text, including any CRLF.
// Both the short and long index forms store absolute file offsets.
func catalogMessage(file []byte, id int) ([]byte, int) {
    const (
        signature   = "\xffMKMSGF\x00"
        componentAt = len(signature)
        countAt     = 11 // Three component letters follow the signature.
        firstAt     = countAt + wordBytes
        widthAt     = firstAt + wordBytes
        shortIndex  = 1 // Nonzero flag selects 16-bit file offsets.
        longIndex   = 0
        versionAt   = widthAt + 1
        version     = 2
        indexAt     = versionAt + wordBytes
        headerBytes = 31 // Packed version 2 header including reserved bytes.
        typeBytes   = 1  // MKMSGF record class, not part of the text.
    )

    if len(file) < headerBytes || string(file[:len(signature)]) != signature ||
        le.Uint16(file[versionAt:]) != version {
        return nil, rcMessageFormat
    }

    width := dwordBytes

    if file[widthAt] == shortIndex {
        width = wordBytes
    } else if file[widthAt] != longIndex {
        return nil, rcMessageFormat
    }

    count := int(le.Uint16(file[countAt:]))
    index := int(le.Uint16(file[indexAt:]))
    entry := id - int(le.Uint16(file[firstAt:]))
    tableEnd := index + count * width

    if index < headerBytes || tableEnd > len(file) {
        return nil, rcMessageFormat
    }

    if entry < 0 || entry >= count {
        return nil, rcMessageNotFound
    }

    offset := func(row int) int {
        if row == count {
            return len(file)
        }

        field := file[index + row * width:]

        if width == wordBytes {
            return int(le.Uint16(field))
        }

        return int(le.Uint32(field))
    }

    start, end := offset(entry), offset(entry + 1)

    if start < tableEnd || end < start || end > len(file) {
        return nil, rcMessageFormat
    }

    if end - start > maxFile {
        return nil, rcMessageFormat
    }

    if end == start {
        return nil, rcMessageNotFound
    }

    const (
        warning = 'W' // MKMSGF warning and error messages include the seven-character ID.
        failure = 'E'
    )

    text := file[start + typeBytes : end]

    if file[start] == warning || file[start] == failure {
        header := fmt.Sprintf("%s%04d: ", file[componentAt:countAt], id)
        text = append([]byte(header), text...)
    }

    return text, rcOK
}

// systemMessage formats an OS/2 SYS error in the process code page.
// The built-in system messages are a subset of OSO001.MSG.
func (m *Machine) systemMessage(id int) ([]byte, int) {
    text := nls.Lookup(m.SystemLanguage, fmt.Sprintf("system.%04d", id))

    if text == "" {
        return nil, rcMessageNotFound
    }

    message := fmt.Sprintf("SYS%04d: %s\r\n", id, text)
    data, err := m.fileEncoding().table.NewEncoder().Bytes([]byte(message))

    if err != nil {
        return nil, rcMessageFormat
    }

    return data, rcOK
}

// lookupMessage checks the boot root, the current directory and DPATH
// for a bare message file. Explicit paths never search other directories.
// An installed catalog takes precedence over built-in system resources.
func (m *Machine) lookupMessage(name string, id int, views *hostfile.Scope) ([]byte, int) {
    const (
        systemFile = "OSO001.MSG"
        systemPath = "C:\\OS2\\SYSTEM\\" + systemFile
    )

    if !strings.ContainsAny(name, "\\/:") {
        if path := m.Drive.VolumeFile("C:\\" + name); path != "" {
            return m.driveMessage(path, id, views)
        }
    }

    if path := m.guestFilePath(name, "DPATH"); path != "" {
        return m.driveMessage(path, id, views)
    }

    if strings.EqualFold(name, systemFile) || m.Drive.resolve(name) == systemPath {
        if m.Drive.VolumeFile(systemPath) != "" {
            return m.driveMessage(systemPath, id, views)
        }

        return m.systemMessage(id)
    }

    return nil, rcMessageUnavailable
}

// driveMessage reads a single record. A catalog can be larger than the
// memory budget of one guest message. Keep its mapping until substitution.
func (m *Machine) driveMessage(path string, id int, views *hostfile.Scope) ([]byte, int) {
    data, err := m.Drive.fileView(path, views)

    if err != nil {
        return nil, rcMessageUnavailable
    }

    return catalogMessage(data, id)
}

// returnMessage writes the counted result without a trailing NUL. A failed
// lookup still returns a diagnostic in the supplied buffer and preserves
// the original OS/2 status code.
func (m *Machine) returnMessage(target, capacity, actual int, source []byte, values [][]byte, status int) int {
    if status != rcOK {
        source, _ = m.systemMessage(status)
        values = nil
    }

    out, rc := expandMessage(source, values, min(capacity, maxFile))

    if len(out) > 0 && !m.guestBuffer(target, len(out), writeAccess) {
        return rcInvalidParameter
    }

    m.write(target, out)
    m.words(actual, len(out))

    if status != rcOK {
        return status
    }

    return rc
}

// dosTrueGetMessage handles MSG.6. The OS/2 DosGetMessage entry stub
// inserts a message segment pointer before the seven caller arguments.
// Remove only that extra DWORD on return, including on a catalog error.
func (m *Machine) dosTrueGetMessage(p params) int {
    stack := m.reg(sp)
    next := stack + dwordBytes

    if !m.guestBuffer(stack, dwordBytes, readAccess) || !m.guestBuffer(next, dwordBytes, writeAccess) {
        return rcInvalidAddress
    }

    m.words(next, m.word(stack))
    m.set(sp, next)

    table, count, target, capacity := p[1], p[2], p[3], p[4]
    id, name, actual := p[5], p[6], p[7]

    if capacity < 0 || !m.guestBuffer(actual, dwordBytes, writeAccess) {
        return rcInvalidParameter
    }

    m.words(actual, 0)

    if count < 0 || count > maxMessageInserts {
        return m.returnMessage(target, capacity, actual, nil, nil, rcInvalidInsertCount)
    }

    values, ok := m.messageInsertions(table, count)

    if !ok {
        return rcInvalidParameter
    }

    var views hostfile.Scope

    defer views.Close()

    source, rc := m.lookupMessage(m.pathText(name), id, &views)

    return m.returnMessage(target, capacity, actual, source, values, rc)
}
