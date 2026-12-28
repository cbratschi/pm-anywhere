package pm

import (
    "bytes"
    "strings"

    "golang.org/x/text/encoding/charmap"
)

// filQueryEASize selects EAOP2 on write. FIL_QUERYEASFROMLIST consumes
// a GEA2LIST of names and returns their values in a separate FEA2LIST.
const (
    filQueryEASize      = 2
    filQueryEAsFromList = 3
    eaFullList          = dwordBytes              // EAOP2.fpFEA2List follows fpGEA2List.
    eaErrorOffset       = eaFullList + dwordBytes // EAOP2.oError.
    eaOpSize            = eaErrorOffset + dwordBytes
    eaListLimit         = 1 << wordBits    // OS/2 limits an EA set to 64 KiB.
    eaListHeader        = dwordBytes       // cbList includes this leading ULONG.
    eaAlignmentMask     = dwordBytes - 1   // Each next record starts on a DWORD.
    eaFlags             = dwordBytes       // FEA2.fEA follows oNextEntryOffset.
    eaNameLength        = eaFlags + 1      // FEA2.cbName excludes the terminating NUL.
    eaValueLength       = eaNameLength + 1 // FEA2.cbValue is a USHORT.
    eaNameStart         = eaValueLength + wordBytes
    geaNameLength       = dwordBytes // GEA2 omits flags and the value length.
    geaNameStart        = geaNameLength + 1
    eaTerminator        = 1 // One NUL separates a name from its binary value.
    eaNameNUL           = 0 // The name terminator precedes the binary value.
    eaLast              = 0 // oNextEntryOffset for the last GEA2 or FEA2.
    eaValid             = 0 // EAOP2.oError has no offending entry.
    eaNoPrevious        = 0 // No record exists at offset zero, which holds cbList.
)

// fileAttribute keeps the guest's name bytes and unmodified binary payload.
// An empty payload requests deletion when setting a named attribute.
type fileAttribute struct {
    name  string
    flags byte
    value []byte
}

// key folds a guest name in its own code page without interpreting value bytes.
func (a fileAttribute) key() string {
    decoded, _ := charmap.CodePage850.NewDecoder().String(a.name)

    return strings.ToUpper(decoded)
}

// unpackAttributes reads either a GEA2LIST of requests or an FEA2LIST of
// values. A nonzero offset identifies the first malformed entry for oError.
func unpackAttributes(list []byte, namesOnly bool) ([]fileAttribute, int) {
    if len(list) == 0 {
        return nil, eaValid
    }

    if len(list) < eaListHeader || len(list) > eaListLimit || int(le.Uint32(list)) != len(list) {
        return nil, eaListHeader
    }

    nameLength, nameStart := eaNameLength, eaNameStart

    if namesOnly {
        nameLength, nameStart = geaNameLength, geaNameStart
    }

    var records []fileAttribute

    for pos := eaListHeader; pos < len(list); {
        record := list[pos:]

        if len(record) <= nameStart {
            return nil, pos
        }

        next := int(le.Uint32(record))
        end := nameStart + int(record[nameLength])
        size := end + eaTerminator

        var a fileAttribute

        if !namesOnly {
            a.flags = record[eaFlags]
            size += int(le.Uint16(record[eaValueLength:]))
        }

        if end == nameStart || size > len(record) || record[end] != eaNameNUL ||
            bytes.IndexByte(record[nameStart:end], eaNameNUL) >= 0 ||
            next != eaLast && (next < size || next >= len(record) || next & eaAlignmentMask != 0) {
            return nil, pos
        }

        a.name = string(record[nameStart:end])
        a.value = record[end + eaTerminator : size]
        records = append(records, a)

        if next == eaLast {
            break
        }

        pos += next
    }

    return records, eaValid
}

// packAttributes builds a bounded FEA2LIST in request order. Nil indicates
// that even the largest supported EA set cannot hold the result.
func packAttributes(records []fileAttribute) []byte {
    list := make([]byte, eaListHeader)
    previous := eaNoPrevious

    for _, a := range records {
        offset := (len(list) + eaAlignmentMask) &^ eaAlignmentMask
        value := eaNameStart + len(a.name) + eaTerminator
        end := offset + value + len(a.value)

        if end > eaListLimit {
            return nil
        }

        if previous != eaNoPrevious {
            le.PutUint32(list[previous:], uint32(offset - previous))
        }

        list = append(list, make([]byte, end - len(list))...)
        previous = offset
        entry := list[offset:]
        entry[eaFlags] = a.flags
        entry[eaNameLength] = byte(len(a.name))

        le.PutUint16(entry[eaValueLength:], uint16(len(a.value)))
        copy(entry[eaNameStart:], a.name)
        copy(entry[value:], a.value)
    }

    le.PutUint32(list, uint32(len(list)))

    return list
}

// readAttributes checks the guest list length before reading any entries.
// A malformed entry is reported by its offset in the caller's EAOP2.
func (m *Machine) readAttributes(op, addr int, namesOnly bool) ([]fileAttribute, int) {
    if addr == nullPointer {
        return nil, rcInvalidParameter
    }

    size := m.word(addr)

    if size < eaListHeader || size > eaListLimit {
        return nil, rcEAListInconsistent
    }

    records, bad := unpackAttributes(m.read(addr, size), namesOnly)

    if bad != eaValid {
        m.words(op + eaErrorOffset, bad)

        return nil, rcEAListInconsistent
    }

    return records, rcOK
}

// changeAttributes applies an FEA2 update atomically. A separate write of
// image metadata must preserve any icon already attached to the same file.
func (m *Machine) changeAttributes(key string, op, addr int) int {
    changes, rc := m.readAttributes(op, addr, false)

    if rc != rcOK {
        return rc
    }

    existing, bad := unpackAttributes(m.Drive.ea[key], false)

    if bad != eaValid {
        return rcEAListInconsistent
    }

    positions := make(map[string]int, len(existing))

    for i, entry := range existing {
        positions[entry.key()] = i
    }

    for _, change := range changes {
        name := change.key()

        if i, ok := positions[name]; ok {
            existing[i] = change
        } else {
            positions[name] = len(existing)
            existing = append(existing, change)
        }
    }

    kept := existing[:0]

    for _, entry := range existing {
        if len(entry.value) != 0 {
            kept = append(kept, entry)
        }
    }

    updated := packAttributes(kept)

    if updated == nil {
        return rcBufferOverflow
    }

    if m.Drive.ea == nil {
        m.Drive.ea = make(map[string][]byte)
    }

    m.Drive.ea[key] = updated

    return rcOK
}

// queryAttributes fills the requested FEA2LIST by path or handle. A missing
// attribute returns a zero-length value. A short output buffer receives the
// required cbList if it can hold that field, without any partial records.
func (m *Machine) queryAttributes(key string, op, length int) int {
    if op == nullPointer || length < eaOpSize {
        return rcBufferOverflow
    }

    output := m.word(op + eaFullList)

    if output == nullPointer {
        return rcInvalidParameter
    }

    requests, rc := m.readAttributes(op, m.word(op), true)

    if rc != rcOK {
        return rc
    }

    stored, bad := unpackAttributes(m.Drive.ea[key], false)

    if bad != eaValid {
        return rcEAListInconsistent
    }

    byName := make(map[string]fileAttribute, len(stored))

    for _, entry := range stored {
        byName[entry.key()] = entry
    }

    for i, request := range requests {
        if entry, ok := byName[request.key()]; ok {
            requests[i] = entry
        }
    }

    capacity := m.word(output)
    result := packAttributes(requests)

    if result == nil || len(result) > capacity {
        if result != nil && capacity >= eaListHeader {
            m.words(output, len(result))
        }

        return rcBufferOverflow
    }

    m.write(output, result)

    return rcOK
}
