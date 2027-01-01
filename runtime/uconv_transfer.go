package pm

// unicodeUnits copies at most count single-byte or UCS-2 units, including a
// terminator when present. The flags report termination and a valid read.
// Read one mapped page at a time so the scan never
// touches a page beyond the final NUL, even for an unaligned UniChar.
func (m *Machine) unicodeUnits(address, count, width int) ([]byte, bool, bool) {
    var data []byte

    for count > 0 {
        units := min(count, max(1, (page - address % page) / width))
        size := units * width

        if !m.guestBuffer(address, size, readAccess) {
            return nil, false, false
        }

        part := m.read(address, size)

        for pos := 0; pos < size; pos += width {
            if part[pos] == stringTerminator && (width == singleUnit || part[pos + 1] == stringTerminator) {
                return append(data, part[:pos + width]...), true, true
            }
        }

        data = append(data, part...)
        address += size
        count -= units
    }

    return data, false, true
}

// uniStrncpy copies exactly n UCS-2 units, padding a short input with NULs.
// Truncation leaves no room for a terminator. Overlap is unspecified by ULS.
func (m *Machine) uniStrncpy(p params) int {
    target, source, count := p[0], p[1], p[2]

    if count == 0 {
        return target
    }

    if count < 0 || count > maxWideUnits || !m.guestBuffer(target, count * wordBytes, writeAccess) {
        return nullPointer
    }

    value, _, ok := m.unicodeUnits(source, count, wordBytes)

    if !ok {
        return nullPointer
    }

    if padding := count * wordBytes - len(value); padding > 0 {
        value = append(value, make([]byte, padding)...)
    }

    m.write(target, value)

    return target
}

// uniStrToUcs expands a terminated SBCS string into a buffer measured in
// UniChars. UCONV.H declares four arguments, unlike the streaming routine.
func (m *Machine) uniStrToUcs(p params) int {
    return m.convertTerminated(p, false)
}

// uniStrFromUcs converts a terminated UCS-2 string into a byte buffer.
func (m *Machine) uniStrFromUcs(p params) int {
    return m.convertTerminated(p, true)
}

// convertTerminated includes the NUL in the output capacity. A full buffer
// receives the converted prefix, with no out-of-bounds terminator.
func (m *Machine) convertTerminated(p params, fromUCS bool) int {
    object := m.nls.converters[p[0]]

    if object == nil {
        return ulsBadObject
    }

    target, source, room := p[1], p[2], int(int32(p[3]))

    if room < 0 {
        return ulsInvalid
    }

    width := singleUnit
    effective := *object

    if fromUCS {
        width = wordBytes

        //UniStrFromUcs always enables substitution according to the Toolkit manual
        effective.options |= substituteFromUCS
    }

    if object.scheme == esidUTF8 {
        result := m.convertUTF8(&effective, source, maxWideUnits, room, fromUCS, true)

        if len(result.data) != 0 && !m.guestBuffer(target, len(result.data), writeAccess) {
            return ulsInvalid
        }

        m.write(target, result.data)

        return result.status
    }

    data, ended, ok := m.unicodeUnits(source, min(room, maxWideUnits), width)

    if !ok {
        return ulsInvalid
    }

    output, _, rc := effective.convert(data, fromUCS)

    if len(output) > 0 && !m.guestBuffer(target, len(output), writeAccess) {
        return ulsInvalid
    }

    m.write(target, output)

    if rc == rcOK && !ended {
        return ulsBufferFull
    }

    return rc
}

// uniUconvToUcs expands a counted byte range, including embedded NULs.
func (m *Machine) uniUconvToUcs(p params) int {
    return m.convertStream(p, false)
}

// uniUconvFromUcs converts a counted range of UCS-2 elements to bytes.
func (m *Machine) uniUconvFromUcs(p params) int {
    return m.convertStream(p, true)
}

// convertStream updates the four caller-owned cursors and optional
// substitution count only for the prefix successfully transferred.
func (m *Machine) convertStream(p params, fromUCS bool) int {
    object := m.nls.converters[p[0]]

    if object == nil {
        return ulsBadObject
    }

    const (
        input = 1 + iota // The first argument holds the conversion handle.
        inputLeft
        output
        outputLeft
        substitutions
    )

    for _, slot := range p[input:substitutions] {
        if !m.guestBuffer(slot, dwordBytes, dataPermissions) {
            return ulsInvalid
        }
    }

    if p[substitutions] != nullPointer && !m.guestBuffer(p[substitutions], dwordBytes, writeAccess) {
        return ulsInvalid
    }

    src, left := m.word(p[input]), m.word(p[inputLeft])
    dst, room := m.word(p[output]), m.word(p[outputLeft])
    read, write := singleUnit, wordBytes

    if fromUCS {
        read, write = write, read
    }

    if left < 0 || room < 0 {
        return ulsInvalid
    }

    var transfer conversionResult

    if object.scheme == esidUTF8 {
        transfer = m.convertUTF8(object, src, left, room, fromUCS, false)
    } else {
        count := min(left, room, maxWideUnits)

        if count > 0 && !m.guestBuffer(src, count * read, readAccess) {
            return ulsInvalid
        }

        transfer.data, transfer.replaced, transfer.status = object.convert(m.read(src, count * read), fromUCS)
        transfer.consumed = len(transfer.data) / write
    }

    converted := transfer.data
    done := len(converted) / write

    if done > 0 && !m.guestBuffer(dst, len(converted), writeAccess) {
        return ulsInvalid
    }

    m.write(dst, converted)
    m.words(p[input], src + transfer.consumed * read)
    m.words(p[inputLeft], left - transfer.consumed)
    m.words(p[output], dst + len(converted))
    m.words(p[outputLeft], room - done)

    if p[substitutions] != nullPointer {
        m.words(p[substitutions], transfer.replaced)
    }

    if transfer.status == rcOK && transfer.consumed < left {
        return ulsBufferFull
    }

    return transfer.status
}

// convert shares character mapping, byte order and substitution policy
// between string and streaming calls. A strict failure excludes its input
// unit from the result, allowing a caller to adjust the object and resume.
func (c *uconvObject) convert(input []byte, fromUCS bool) ([]byte, int, int) {
    replaced := 0

    if fromUCS {
        order := uconvOrder(c.source)
        output := make([]byte, len(input) / wordBytes)

        for i := range output {
            ch := rune(order.Uint16(input[i * wordBytes:]))
            code, ok := c.encode(ch)

            if !ok {
                if c.options & substituteFromUCS == 0 {
                    return output[:i], replaced, ulsIllegalSequence
                }

                code = c.sub

                replaced++
            }

            output[i] = code
        }

        return output, replaced, rcOK
    }

    order := uconvOrder(c.target)
    output := make([]byte, len(input) * wordBytes)

    for i, code := range input {
        ch, ok := c.decode(code)

        if !ok {
            if c.options & substituteToUCS == 0 {
                return output[:i * wordBytes], replaced, ulsIllegalSequence
            }

            ch = rune(c.wide)

            replaced++
        }

        order.PutUint16(output[i * wordBytes:], uint16(ch))
    }

    return output, replaced, rcOK
}
