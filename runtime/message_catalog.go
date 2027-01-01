package pm

import (
    "fmt"
    "strings"
    "sync"

    "pmanywhere/internal/hostfile"
    "pmanywhere/internal/nls"
    "pmanywhere/internal/os2text"
)

// msgSignature and the header offsets follow the packed MKMSGF v2 disk format.
const (
    msgSignature   = "\xffMKMSGF\x00"
    msgComponentAt = len(msgSignature)
    msgCountAt     = 11 // Three component letters follow the signature.
    msgFirstAt     = msgCountAt + wordBytes
    msgWidthAt     = msgFirstAt + wordBytes
    msgShortIndex  = 1 // Nonzero flag selects 16-bit file offsets.
    msgLongIndex   = 0
    msgVersionAt   = msgWidthAt + 1
    msgVersion     = 2
    msgIndexAt     = msgVersionAt + wordBytes
    msgHeaderBytes = 31 // Packed version 2 header including reserved bytes.
    msgTypeBytes   = 1  // MKMSGF record class, not part of the text.
)

// messageImages contains at most one immutable byte image per embedded language.
var messageImages sync.Map

// bootMessages shares one immutable message file among guests using the
// same language. Locale variants and unknown inputs cannot grow the cache.
func bootMessages(language string) ([]byte, error) {
    tag := nls.Language(language)

    if image, ok := messageImages.Load(tag); ok {
        return image.([]byte), nil
    }

    data, err := encodeMessages(tag)

    if err != nil {
        return nil, err
    }

    image, _ := messageImages.LoadOrStore(tag, data)

    return image.([]byte), nil
}

// encodeMessages produces the read-only OSO001.MSG for raw file readers.
// It contains only PM Anywhere resources. Adjacent equal offsets denote
// missing IDs. A process may later change its own DosGetMessage encoding.
func encodeMessages(language string) ([]byte, error) {
    const (
        component      = "SYS"
        errorClass     = 'E'                    // MKMSGF prefixes this class with the component and number.
        firstID        = 1                      // SYS0001 starts the built-in subset.
        countryAt      = msgIndexAt + wordBytes // USHORT offset to FILECOUNTRYINFO.
        sbcs           = 1                      // Single byte per character.
        pageCount      = 1                      // One installed catalog code page.
        languageFields = 3                      // Country, language family and variant, left unspecified.
        widthBytes     = 1                      // Width of the bytes-per-character field.
        pageCountAt    = widthBytes + languageFields * wordBytes
        pagesAt        = pageCountAt + wordBytes
        pageSlots      = 16 // FILECOUNTRYINFO.codepages contains 16 USHORTs.
        nameAt         = pagesAt + pageSlots * wordBytes
        filler         = 1 // Packed FILECOUNTRYINFO ends with an unused byte.
        countryBytes   = nameAt + guestPathBytes + filler
    )

    messages := nls.SystemMessages(language)
    lastID := firstID

    for id := range messages {
        lastID = max(id, lastID)
    }

    count := lastID - firstID + 1
    country := msgHeaderBytes + count * dwordBytes

    if country > wordMask {
        return nil, fmt.Errorf("OSO001.MSG index exceeds the MKMSGF country offset")
    }

    file := make([]byte, country + countryBytes)

    copy(file, msgSignature + component)
    le.PutUint16(file[msgCountAt:], uint16(count))
    le.PutUint16(file[msgFirstAt:], firstID)

    file[msgWidthAt] = msgLongIndex

    le.PutUint16(file[msgVersionAt:], msgVersion)
    le.PutUint16(file[msgIndexAt:], msgHeaderBytes)
    le.PutUint16(file[countryAt:], uint16(country))

    info := file[country:]
    info[0] = sbcs

    le.PutUint16(info[pageCountAt:], pageCount)
    le.PutUint16(info[pagesAt:], guestCodePage)
    copy(info[nameAt:], systemFile)

    encoder := os2text.Page850.NewEncoder()

    for id := firstID; id <= lastID; id++ {
        offset := msgHeaderBytes + (id - firstID) * dwordBytes

        le.PutUint32(file[offset:], uint32(len(file)))

        if text := messages[id]; text != "" {
            record, err := encoder.String(text + "\r\n")

            if err != nil {
                return nil, fmt.Errorf("encoding SYS%04d: %w", id, err)
            }

            file = append(file, errorClass)
            file = append(file, record...)
        }
    }

    return file, nil
}

// catalogMessage reads an OS/2 MKMSGF v2 record. Each little-endian index
// points to a type byte followed by the counted text, including any CRLF.
// Both the short and long index forms store absolute file offsets.
func catalogMessage(file []byte, id int) ([]byte, int) {
    if len(file) < msgHeaderBytes || string(file[:len(msgSignature)]) != msgSignature ||
        le.Uint16(file[msgVersionAt:]) != msgVersion {
        return nil, rcMessageFormat
    }

    width := dwordBytes

    if file[msgWidthAt] == msgShortIndex {
        width = wordBytes
    } else if file[msgWidthAt] != msgLongIndex {
        return nil, rcMessageFormat
    }

    count := int(le.Uint16(file[msgCountAt:]))
    index := int(le.Uint16(file[msgIndexAt:]))
    entry := id - int(le.Uint16(file[msgFirstAt:]))
    tableEnd := index + count * width

    if index < msgHeaderBytes || tableEnd > len(file) {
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

    text := file[start + msgTypeBytes : end]

    if file[start] == warning || file[start] == failure {
        header := fmt.Sprintf("%s%04d: ", file[msgComponentAt:msgCountAt], id)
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
    if !strings.ContainsAny(name, "\\/:") {
        if path := m.Drive.VolumeFile("C:\\" + name); path != "" {
            return m.driveMessage(path, id, views)
        }
    }

    if path := m.guestFilePath(name, "DPATH"); path != "" {
        if _, service := m.systemResource(path); service {
            if path != systemPath {
                return nil, rcMessageUnavailable
            }

            return m.systemMessage(id)
        }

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
