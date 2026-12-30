package pm

import "strings"

// catalogMessage reads an OS/2 MKMSGF v2 record. Each little-endian index
// points to a type byte followed by the counted text, including any CRLF.
// Both the short and long index forms store absolute file offsets.
func catalogMessage(file []byte, id int) ([]byte, int) {
    const (
        signature   = "\xffMKMSGF\x00"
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

    if end == start {
        return nil, rcMessageNotFound
    }

    return file[start + typeBytes : end], rcOK
}

// messageFile resolves an explicit virtual path or a bare catalog name
// against the guest current directory and DPATH, never the host.
func (m *Machine) messageFile(name string) ([]byte, bool) {
    file, ok := m.Drive.files[m.Drive.resolve(name)]

    if ok || strings.ContainsAny(name, "\\/:") {
        return file, ok
    }

    for dir := range strings.SplitSeq(m.text(m.environmentValue("DPATH")), ";") {
        if dir == "" {
            continue
        }

        path := m.Drive.resolve(strings.TrimRight(dir, "\\/") + "\\" + name)

        if file, ok := m.Drive.files[path]; ok {
            return file, true
        }
    }

    return nil, false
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

    if count > maxMessageInserts {
        return rcInvalidInsertCount
    }

    values, ok := m.messageInsertions(table, count)

    if !ok {
        return rcInvalidParameter
    }

    file, ok := m.messageFile(m.pathText(name))

    if !ok {
        return rcMessageUnavailable
    }

    source, rc := catalogMessage(file, id)

    if rc != rcOK {
        return rc
    }

    out, rc := expandMessage(source, values, min(capacity, maxFile))

    if len(out) > 0 && !m.guestBuffer(target, len(out), writeAccess) {
        return rcInvalidParameter
    }

    m.write(target, out)
    m.words(actual, len(out))

    return rc
}
