package pm

// enumAttributes returns one-based DENA2 records by path or handle. The
// values remain private to the file. Each record exposes its name and size.
func (m *Machine) enumAttributes(p params) int {
    if p[1] == 0 || p[2] == 0 || p[3] == 0 || p[5] == 0 || p[0] > 1 {
        return rcInvalidParameter
    }

    if p[6] != 1 {
        return rcInvalidLevel
    }

    count := m.word(p[5])

    m.words(p[5], 0)

    var key string

    if p[0] == 0 {
        f := m.Drive.handles[m.word(p[1])]

        if f == nil {
            return rcInvalidHandle
        }

        key = f.key
    } else {
        name := m.pathText(p[1])

        if diskettePath(name) {
            return rcNotReady
        }

        key = m.Drive.resolve(name)

        if _, exists := m.Drive.files[key]; !exists && !m.Drive.dirs[key] {
            return rcFileNotFound
        }
    }

    list := m.Drive.ea[key]

    if len(list) <= 4 || count == 0 {
        return 0
    }

    //the guest may have supplied a malformed FEA2 list on creation
    records, n, code := attributeNames(list, p[2], count, min(p[4], 65536))

    if code != 0 {
        return code
    }

    if n > 0 {
        m.write(p[3], records)
        m.words(p[5], n)
    }

    return 0
}

// attributeNames validates a packed FEA2 list while extracting aligned
// descriptors. A partial enumeration ends with a zero next-record offset.
func attributeNames(list []byte, start, count, capacity int) ([]byte, int, int) {
    var result []byte

    written, previous := 0, 0

    for pos, i := 4, 1; written < count; i++ {
        if pos > len(list) - 9 {
            return nil, 0, rcEAListInconsistent
        }

        data := list[pos:]
        next := int(le.Uint32(data))
        length := 9 + int(data[5])
        valueSize := int(le.Uint16(data[6:]))

        if length + valueSize > len(data) || data[length - 1] != 0 ||
            next != 0 && (next & 3 != 0 || next < length + valueSize || next >= len(data)) {
            return nil, 0, rcEAListInconsistent
        }

        if i >= start {
            offset := (len(result) + 3) &^ 3

            if offset + length > capacity {
                if written == 0 {
                    return nil, 0, rcBufferOverflow
                }

                break
            }

            if written != 0 {
                le.PutUint32(result[previous:], uint32(offset - previous))
            }

            result = append(result, make([]byte, offset + length - len(result))...)
            previous = offset

            copy(result[offset + 4:], data[4:length])

            written++
        }

        if next == 0 {
            break
        }

        pos += next
    }

    return result, written, 0
}
