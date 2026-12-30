package pm

import "bytes"

// maxMessageInserts is the largest digit accepted by DosInsertMessage.
// Bound each ASCIIZ insertion separately from the counted message so a
// missing terminator cannot consume the whole address space.
const (
    maxMessageInserts = 9
    maxInsertBytes    = 1 << 20 // One MiB per insertion, including the terminator.
)

// messageInsertions snapshots a guest PCHAR array before touching the
// output buffer. A zero count ignores the table address completely.
func (m *Machine) messageInsertions(table, count int) ([][]byte, bool) {
    if count == 0 {
        return nil, true
    }

    if count < 0 || count > maxMessageInserts || !m.guestBuffer(table, count * dwordBytes, readAccess) {
        return nil, false
    }

    values := make([][]byte, count)

    for i := range values {
        address := m.word(table + i * dwordBytes)
        raw, terminated, ok := m.unicodeUnits(address, maxInsertBytes, singleUnit)

        if !ok || !terminated {
            return nil, false
        }

        values[i] = raw[:len(raw) - singleUnit]
    }

    return values, true
}

// expandMessage substitutes only original %1 through %9 sequences that
// name supplied entries. It keeps unknown fields and embedded NULs. Stop
// on the first excess byte, even when a short format expands many times.
func expandMessage(source []byte, values [][]byte, limit int) ([]byte, int) {
    const (
        marker = '%' // A field consists of this marker followed by a digit.
        first  = '1' // The first field names table element zero.
        field  = 2   // Both bytes are part of the input count.
    )

    out := make([]byte, 0, min(len(source), limit))

    for len(source) != 0 {
        used := bytes.IndexByte(source, marker)

        if used < 0 {
            used = len(source)
        }

        value := source[:used]

        if used == 0 {
            value = source[:singleUnit]
            used = singleUnit

            if len(source) >= field {
                index := int(source[singleUnit]) - first

                if index >= 0 && index < len(values) {
                    value = values[index]
                    used = field
                }
            }
        }

        if len(value) > limit - len(out) {
            return append(out, value[:limit - len(out)]...), rcMessageTooLong
        }

        out = append(out, value...)
        source = source[used:]
    }

    return out, rcOK
}

// dosInsertMessage reads a counted format and up to nine null-terminated
// strings. The returned ULONG counts bytes actually copied. The result
// has no implicit terminator and never overwrites a partial guest range.
func (m *Machine) dosInsertMessage(p params) int {
    //the English SYS0320 identifies ERROR_MR_INV_IVCOUNT when the caller
    //supplies more insertions than the format can address
    const invalidCountText = "SYS0320: A programming error occurred when using the message retriever."

    table, count, source, size := p[0], p[1], p[2], p[3]
    target, capacity, actual := p[4], p[5], p[6]

    if capacity < 0 || !m.guestBuffer(actual, dwordBytes, writeAccess) ||
        capacity > 0 && target == nullPointer {
        return rcInvalidParameter
    }

    var out []byte
    var rc int

    if count > maxMessageInserts {
        out = []byte(invalidCountText[:min(capacity, len(invalidCountText))])
        rc = rcInvalidInsertCount
    } else {
        if size < 0 || size > maxFile || size > 0 && !m.guestBuffer(source, size, readAccess) {
            return rcInvalidParameter
        }

        values, ok := m.messageInsertions(table, count)

        if !ok {
            return rcInvalidParameter
        }

        out, rc = expandMessage(m.read(source, size), values, min(capacity, maxFile))
    }

    if len(out) > 0 && !m.guestBuffer(target, len(out), writeAccess) {
        return rcInvalidParameter
    }

    m.write(target, out)
    m.words(actual, len(out))

    return rc
}
