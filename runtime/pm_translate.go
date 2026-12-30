package pm

// maxPMTextBytes bounds one SBCS string scan, including its terminator.
// Use the same limit as WinUpper to bound temporary guest copies.
const maxPMTextBytes = 1 << 20

// pmTranslation returns the two explicit Toolkit tables or the PM error
// for the invalid side. An EBCDIC page is only valid for output.
func pmTranslation(source, destination int) (*pmBytePage, *pmBytePage, int) {
    from, to := pmTextPages[source], pmTextPages[destination]

    if from == nil {
        return nil, nil, pmerrInvalidSrcCodepage
    }

    if to == nil {
        to = pmOutputPages[destination]
    }

    if to == nil {
        return nil, nil, pmerrInvalidDstCodepage
    }

    return from, to, rcOK
}

// translatePMByte maps a guest byte or returns the Toolkit substitution
// byte when either the input or the corresponding output is unassigned.
func translatePMByte(from, to *pmBytePage, b byte) byte {
    const replacement = 0xff // WinCpTranslateChar and WinCpTranslateString.

    value, ok := to.encode[from.decode[b]]

    if !ok {
        return replacement
    }

    return value
}

// winCpTranslateChar converts the UCHAR argument in the low stack byte.
func (m *Machine) winCpTranslateChar(p params) int {
    from, to, rc := pmTranslation(p[1], p[3])

    if rc != rcOK {
        return m.pmFailure(rc)
    }

    return int(translatePMByte(from, to, byte(p[2])))
}

// winCpTranslateString stages a terminated SBCS string for overlapping
// buffers. Check capacity and every destination page before writing.
func (m *Machine) winCpTranslateString(p params) int {
    from, to, rc := pmTranslation(p[1], p[3])

    if rc != rcOK {
        return m.pmFailure(rc)
    }

    source, capacity, target := p[2], uint32(p[4]), p[5]
    data, terminated, ok := m.unicodeUnits(source, maxPMTextBytes, singleUnit)

    if !ok || !terminated {
        return m.pmFailure(pmerrInvalidStringParm)
    }

    if uint32(len(data)) > capacity {
        return m.pmFailure(pmerrParameterRange)
    }

    if !m.guestBuffer(target, len(data), writeAccess) {
        return m.pmFailure(pmerrInvalidStringParm)
    }

    for i, b := range data[:len(data) - singleUnit] {
        data[i] = translatePMByte(from, to, b)
    }

    m.write(target, data)

    return pmTrue
}

// winNextChar advances by one byte and stays at the terminator. All
// installed pages and the queue fallback for unknown IDs are SBCS.
func (m *Machine) winNextChar(p params) int {
    current := p[3]

    if !m.guestBuffer(current, singleUnit, readAccess) {
        return m.pmFailure(pmerrInvalidStringParm)
    }

    if m.read(current, singleUnit)[0] == stringTerminator {
        return current
    }

    next := current + singleUnit

    if !m.guestBuffer(next, singleUnit, readAccess) {
        return m.pmFailure(pmerrInvalidStringParm)
    }

    return next
}

// winPrevChar moves back one SBCS character without going before the
// start of the supplied string. The current position can be the NUL.
func (m *Machine) winPrevChar(p params) int {
    start, current := p[3], p[4]

    if current < start || !m.guestBuffer(start, singleUnit, readAccess) ||
        !m.guestBuffer(current, singleUnit, readAccess) {
        return m.pmFailure(pmerrInvalidStringParm)
    }

    if current == start {
        return start
    }

    previous := current - singleUnit

    if !m.guestBuffer(previous, singleUnit, readAccess) {
        return m.pmFailure(pmerrInvalidStringParm)
    }

    return previous
}
