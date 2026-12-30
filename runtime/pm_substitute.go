package pm

// substitutionMarker introduces both decimal substitutions and a literal
// doubled percent in PM strings. The Toolkit limits substituted child text
// to 256 characters (WinLoadDlg, PM2 topic 1382).
const (
    substitutionMarker    = '%'
    maxDialogSubstitution = 256
)

// substituteText expands the SBCS source once into at most limit bytes,
// excluding the NUL. Copy each reply immediately. A window may use the
// same temporary guest buffer for every WM_SUBSTITUTESTRING. A null
// pointer supplies no replacement, leaving the original marker intact.
func (m *Machine) substituteText(hwnd int, source []byte, limit int) ([]byte, bool) {
    result := make([]byte, 0, min(len(source), limit))

    for i := 0; i < len(source) && len(result) < limit; i++ {
        ch := source[i]

        if ch != substitutionMarker || i + 1 == len(source) {
            result = append(result, ch)

            continue
        }

        next := source[i + 1]

        if next == substitutionMarker {
            result = append(result, ch)

            i++

            continue
        }

        if next < '0' || next > '9' {
            result = append(result, ch)

            continue
        }

        address := m.sendWindowMessage(params{hwnd, wmSubstituteString, int(next - '0'), unusedParam})

        if !m.messageFrame(hwnd).liveWindow(hwnd) {
            return nil, false
        }

        if address == nullPointer {
            result = append(result, ch)

            continue
        }

        text, terminated, ok := m.unicodeUnits(address, limit - len(result), singleUnit)

        if !ok {
            return nil, false
        }

        if terminated {
            text = text[:len(text) - singleUnit]
        }

        result = append(result, text...)

        i++
    }

    return result, true
}

// winSubstituteStrings replaces %0 through %9 using synchronous window
// messages. lDestMax is a positive LONG including the terminator. Keep the
// source stable across callbacks and recheck the output before committing.
func (m *Machine) winSubstituteStrings(p params) int {
    hwnd, source, capacity, target := p[0], p[1], int(int32(p[2])), p[3]

    if !m.messageFrame(hwnd).liveWindow(hwnd) {
        return m.pmFailure(pmerrInvalidHWND)
    }

    if capacity < singleUnit || capacity > maxPMTextBytes {
        return m.pmFailure(pmerrParameterRange)
    }

    data, terminated, ok := m.unicodeUnits(source, maxPMTextBytes, singleUnit)

    if !ok || !terminated || !m.guestBuffer(target, capacity, writeAccess) ||
        target < source + len(data) && source < target + capacity {
        return m.pmFailure(pmerrInvalidStringParm)
    }

    result, valid := m.substituteText(hwnd, data[:len(data) - singleUnit], capacity - singleUnit)

    if !valid || !m.guestBuffer(target, len(result) + singleUnit, writeAccess) {
        return m.pmFailure(pmerrInvalidStringParm)
    }

    m.write(target, append(result, stringTerminator))

    return len(result)
}
